package application

import (
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"path/filepath"
	"serverbox/internal/auth"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type session struct {
	target    Server
	client    *ssh.Client
	shell     *ssh.Session
	in        io.WriteCloser
	out       *io.PipeReader
	ended     atomic.Bool
	shared    bool
	temporary bool
	latency   atomic.Int64
	parents   []*ssh.Client
	halt      chan struct{}
}

var errNetwork = errors.New("NETWORK: SSH 连接已中断或超时")

func sshError(err error) error {
	if err == nil {
		return nil
	}
	var network net.Error
	var missing *ssh.ExitMissingError
	if errors.As(err, &network) || errors.As(err, &missing) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return errNetwork
	}
	// Remote protocol errors can include arbitrary server-supplied text.
	return errors.New("SSH 请求失败，请检查服务器配置和权限")
}

func (s *session) close() {
	s.ended.Store(true)
	if s.halt != nil {
		select {
		case <-s.halt:
		default:
			close(s.halt)
		}
	}
	if s.out != nil {
		s.out.Close()
	}
	if s.shared {
		if s.shell != nil {
			s.shell.Close()
		}
		return
	}
	if s.client != nil {
		s.client.Close()
	}
	for i := len(s.parents) - 1; i >= 0; i-- {
		s.parents[i].Close()
	}
}

func (s *session) heartbeat(done <-chan struct{}, interval, timeout time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			// A negative reply also proves the transport is alive.
			start := time.Now()
			timer := time.AfterFunc(timeout, func() { s.client.Close() })
			_, _, err := s.client.SendRequest("keepalive\x40openssh.com", true, nil)
			s.latency.Store(max(1, time.Since(start).Milliseconds()))
			if !timer.Stop() || err != nil {
				s.client.Close()
				return
			}
		}
	}
}

func (s *session) wait(w *io.PipeWriter, done chan struct{}) {
	err := s.shell.Wait()
	close(done)
	var exit *ssh.ExitError
	switch {
	case err == nil:
		s.ended.Store(true)
	case errors.As(err, &exit):
		s.ended.Store(true)
		err = fmt.Errorf("SSH 会话退出，状态码 %d", exit.ExitStatus())
	default:
		err = errNetwork
	}
	w.CloseWithError(err)
	if !s.shared {
		s.client.Close()
		for i := len(s.parents) - 1; i >= 0; i-- {
			s.parents[i].Close()
		}
	}
}

func (a *Application) verify(addr string, key ssh.PublicKey) error {
	a.trust.Lock()
	defer a.trust.Unlock()
	pins := map[string]string{}
	if err := a.load("hosts.json", &pins); err != nil {
		return err
	}
	fp := ssh.FingerprintSHA256(key)
	if old, ok := pins[addr]; ok {
		if old == fp {
			return nil
		}
		return fmt.Errorf("%s 的主机指纹发生变化，已阻止连接。请向管理员核实。原指纹 %s，新指纹 %s", addr, old, fp)
	}
	if a.ctx == nil {
		return errors.New("未知主机指纹，请先在 ServerBox 桌面端连接并核实指纹")
	}
	ans, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Title: "首次连接 · 核对服务器身份", Type: runtime.QuestionDialog, Message: addr + "\n" + key.Type() + "\n" + fp + "\n\n请与服务器管理员提供的指纹核对。一致时选择是，信任并保存。", Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
	if err != nil {
		return err
	}
	if ans != "Yes" {
		return errors.New("未信任此主机")
	}
	pins[addr] = fp
	return a.save("hosts.json", pins)
}

var needSecret = auth.ErrNeedSecret
var keyLocked = auth.ErrKeyLocked

func authMode(s Server) string {
	if s.AuthMode != "" {
		return s.AuthMode
	}
	if s.Key != "" {
		return "key"
	}
	return "pass" + "word"
}

func gatewayServer(s Server) bool {
	return authMode(s) == "gateway" || strings.HasPrefix(s.Key, "gateway:")
}

func authentication(s Server, secret string) (ssh.AuthMethod, error) {
	if authMode(s) == "agent" {
		return nil, errors.New("SSH Agent 需要受管理的连接")
	}
	if authMode(s) != "key" && authMode(s) != "pass"+"word" {
		return nil, errors.New("未知 SSH 认证方式")
	}
	if authMode(s) == "key" && s.Key == "" {
		return nil, errors.New("请选择 SSH 私钥")
	}
	if authMode(s) == "pass"+"word" {
		return auth.Password(secret)
	}
	if strings.HasPrefix(s.Key, pastedKeyPrefix) {
		data, err := unlockKey(s)
		if err != nil {
			return nil, err
		}
		defer clear(data)
		return privateAuth(data, secret)
	}
	path := s.Key
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) || filepath.VolumeName(path) == "" || strings.HasPrefix(path, `\`) || strings.HasPrefix(path, "/") {
		return nil, errors.New("请选择本机私钥文件")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	return privateAuth(data, secret)
}
func privateAuth(data []byte, secret string) (ssh.AuthMethod, error) {
	return auth.PrivateKey(data, secret)
}
func (a *Application) Connect(id string, s Server, secret string, cols, rows int) error {
	return a.connect(id, s, secret, cols, rows, false, false)
}

func (a *Application) Open(id string, s Server, secret string, remember bool) error {
	return a.connect(id, s, secret, 80, 24, true, remember)
}

func (a *Application) connect(id string, s Server, secret string, cols, rows int, useSaved, remember bool) error {
	if s.Host == "" || strings.ContainsAny(s.Host, " \r\n\t/\\") || s.User == "" || s.Port < 1 || s.Port > 65535 {
		return errors.New("请检查地址、端口和用户名")
	}
	if gatewayServer(s) {
		return a.connectGateway(id, s, cols, rows)
	}
	chain, err := a.jumpChain(s)
	if err != nil {
		return err
	}
	parents := []*ssh.Client{}
	ok := false
	defer func() {
		if !ok {
			for i := len(parents) - 1; i >= 0; i-- {
				parents[i].Close()
			}
		}
	}()
	var upstream *ssh.Client
	for _, hop := range chain {
		client, _, _, err := a.dialSSH(hop, "", true, upstream)
		if err != nil {
			if err == needSecret {
				err = errors.New("缺少有效的已保存密码，请先单独连接此跳板并加密记住密码")
			}
			if err == keyLocked {
				err = errors.New("缺少有效的已保存私钥口令，请先单独连接此跳板并加密记住口令")
			}
			return fmt.Errorf("JUMP_AUTH: 跳板 %s (%s@%s:%d)：%w", hop.Name, hop.User, hop.Host, hop.Port, err)
		}
		parents = append(parents, client)
		upstream = client
	}
	client, used, stored, err := a.dialSSH(s, secret, useSaved, upstream)
	if err != nil {
		return err
	}
	parents = append(parents, client)
	if remember && used && !stored {
		if err := a.saveCredential(s, secret); err != nil {
			return err
		}
	}
	secret = ""
	if id == "" {
		return nil
	}
	setupTimer := time.AfterFunc(20*time.Second, func() {
		client.Close()
		for _, parent := range parents {
			parent.Close()
		}
	})
	defer setupTimer.Stop()
	sh, err := client.NewSession()
	if err != nil {
		return sshError(err)
	}
	if err = sh.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
		return sshError(err)
	}
	in, err := sh.StdinPipe()
	if err != nil {
		return sshError(err)
	}
	r, w := io.Pipe()
	sh.Stdout, sh.Stderr = w, w
	if err = sh.Shell(); err != nil {
		r.Close()
		w.Close()
		return sshError(err)
	}
	if !setupTimer.Stop() {
		r.Close()
		w.Close()
		return errNetwork
	}
	current := &session{target: s, client: client, parents: parents[:len(parents)-1], shell: sh, in: in, out: r}
	if old, loaded := a.sessions.Swap(id, current); loaded {
		a.closeSession(old.(*session))
	}
	ok = true
	done := make(chan struct{})
	go current.wait(w, done)
	go current.heartbeat(done, 15*time.Second, 10*time.Second)
	return nil
}

func (a *Application) dialSSH(s Server, secret string, useSaved bool, upstream *ssh.Client) (*ssh.Client, bool, bool, error) {
	method, prompt := authentication(s, "")
	cleanup := func() {}
	if authMode(s) == "agent" {
		method, cleanup, prompt = auth.Agent()
	}
	defer cleanup()
	stored := false
	fail := func(err error) (*ssh.Client, bool, bool, error) { return nil, false, false, err }
	if prompt != nil {
		if prompt != needSecret && prompt != keyLocked {
			return fail(prompt)
		}
		if secret == "" && useSaved {
			var err error
			secret, err = a.savedCredential(s)
			if err != nil {
				return fail(prompt)
			}
			stored = secret != ""
		}
		if secret == "" {
			return fail(prompt)
		}
		var err error
		method, err = authentication(s, secret)
		if err != nil {
			if stored {
				return fail(prompt)
			}
			return fail(err)
		}
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	var conn net.Conn
	var err error
	if upstream == nil {
		conn, err = net.DialTimeout("tcp", addr, 10*time.Second)
	} else {
		// Closing the upstream also releases a blocked direct-tcpip channel request.
		timer := time.AfterFunc(10*time.Second, func() { upstream.Close() })
		conn, err = upstream.Dial("tcp", addr)
		if !timer.Stop() && err == nil {
			conn.Close()
			return fail(errNetwork)
		}
	}
	if err != nil {
		return fail(errNetwork)
	}
	ok := false
	defer func() {
		if !ok {
			conn.Close()
		}
	}()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	timer := time.AfterFunc(20*time.Second, func() { conn.Close() })
	defer timer.Stop()
	type trustError struct{ error }
	used := prompt == keyLocked
	if prompt == needSecret {
		method = ssh.PasswordCallback(func() (string, error) { used = true; return secret, nil })
	}
	cfg := &ssh.ClientConfig{User: s.User, Auth: []ssh.AuthMethod{method}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if err := a.verify(addr, key); err != nil {
			return trustError{err}
		}
		return nil
	}}
	cc, ch, req, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		var trust trustError
		if errors.As(err, &trust) {
			return fail(trust.error)
		}
		if strings.Contains(err.Error(), "unable to authenticate") || strings.Contains(err.Error(), "Too many authentication failures") || strings.Contains(err.Error(), "reason 14:") {
			if stored {
				return fail(prompt)
			}
			return fail(errors.New("SSH 认证失败，请检查用户名和凭据"))
		}
		return fail(sshError(err))
	}
	if !timer.Stop() {
		cc.Close()
		return fail(errNetwork)
	}
	conn.SetDeadline(time.Time{})
	ok = true
	return ssh.NewClient(cc, ch, req), used, stored, nil
}

func (a *Application) jumpChain(target Server) ([]Server, error) {
	if target.JumpID == "" {
		return nil, nil
	}
	list, err := a.Servers()
	if err != nil {
		return nil, err
	}
	byID := map[string]Server{}
	for _, s := range list {
		byID[s.ID] = s
	}
	seen := map[string]bool{target.ID: true}
	chain := []Server{}
	for id := target.JumpID; id != ""; {
		if seen[id] || len(chain) >= 8 {
			return nil, errors.New("跳板链存在循环或超过 8 跳")
		}
		seen[id] = true
		s, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("跳板主机 %s 不存在，请重新选择", id)
		}
		if !backupHost(s.Host) || s.User == "" || s.Port < 1 || s.Port > 65535 {
			return nil, fmt.Errorf("跳板 %s 的连接信息无效", s.Name)
		}
		chain = append(chain, s)
		id = s.JumpID
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, nil
}
func (a *Application) Close(id string) {
	if v, ok := a.sessions.LoadAndDelete(id); ok {
		a.closeSession(v.(*session))
	}
}
func (a *Application) Read(id string) (string, error) {
	v, ok := a.sessions.Load(id)
	if !ok {
		return "", nil
	}
	buf := make([]byte, 32768)
	s := v.(*session)
	n, err := s.out.Read(buf)
	if err != nil {
		if !a.sessions.CompareAndDelete(id, s) {
			return "", nil
		}
		ended := s.ended.Load()
		a.closeSession(s)
		if !ended {
			return "", errNetwork
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
			return "", nil
		}
	}
	return base64.StdEncoding.EncodeToString(buf[:n]), err
}

func (s *session) requestError(err error) error {
	if s.ended.Load() {
		return nil
	}
	return sshError(err)
}
func (a *Application) Input(id, data string) error {
	if v, ok := a.sessions.Load(id); ok {
		s := v.(*session)
		_, err := io.WriteString(s.in, data)
		return s.requestError(err)
	}
	return errors.New("连接已关闭")
}
func (a *Application) Resize(id string, cols, rows int) error {
	if v, ok := a.sessions.Load(id); ok {
		s := v.(*session)
		return s.requestError(s.shell.WindowChange(rows, cols))
	}
	return nil
}
