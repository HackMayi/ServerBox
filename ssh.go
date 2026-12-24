package main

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
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type session struct {
	client  *ssh.Client
	shell   *ssh.Session
	in      io.WriteCloser
	out     *io.PipeReader
	ended   atomic.Bool
	shared  bool
	latency atomic.Int64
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
	s.out.Close()
	if s.shared {
		s.shell.Close()
		return
	}
	s.client.Close()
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
	}
}

func (a *App) verify(addr string, key ssh.PublicKey) error {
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

var needSecret = errors.New("NEED_SECRET")
var keyLocked = errors.New("KEY_LOCKED")

func authentication(s Server, secret string) (ssh.AuthMethod, error) {
	if s.Key == "" {
		if secret == "" {
			return nil, needSecret
		}
		return ssh.Password(secret), nil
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
	signer, err := ssh.ParsePrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		if secret == "" {
			return nil, keyLocked
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(secret))
		if err != nil {
			return nil, errors.New("私钥口令错误或文件损坏")
		}
	}
	if err != nil {
		return nil, err
	}
	return ssh.PublicKeys(signer), nil
}
func (a *App) Connect(id string, s Server, secret string, cols, rows int) error {
	return a.connect(id, s, secret, cols, rows, false, false)
}

func (a *App) Open(id string, s Server, secret string, remember bool) error {
	return a.connect(id, s, secret, 80, 24, true, remember)
}

func (a *App) connect(id string, s Server, secret string, cols, rows int, useSaved, remember bool) error {
	if s.Host == "" || strings.ContainsAny(s.Host, " \r\n\t/\\") || s.User == "" || s.Port < 1 || s.Port > 65535 {
		return errors.New("请检查地址、端口和用户名")
	}
	auth, prompt := authentication(s, "")
	stored := false
	if prompt != nil {
		if prompt != needSecret && prompt != keyLocked {
			return prompt
		}
		if secret == "" && useSaved {
			var err error
			secret, err = a.savedCredential(s)
			if err != nil {
				return prompt
			}
			stored = secret != ""
		}
		if secret == "" {
			return prompt
		}
		var err error
		auth, err = authentication(s, secret)
		if err != nil {
			if stored {
				return prompt
			}
			return err
		}
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return errNetwork
	}
	ok := false
	defer func() {
		if !ok {
			conn.Close()
		}
	}()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	type trustError struct{ error }
	used := prompt == keyLocked
	if prompt == needSecret {
		auth = ssh.PasswordCallback(func() (string, error) { used = true; return secret, nil })
	}
	config := &ssh.ClientConfig{User: s.User, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		err := a.verify(addr, key)
		conn.SetDeadline(time.Now().Add(20 * time.Second))
		if err != nil {
			return trustError{err}
		}
		return nil
	}}
	cc, ch, req, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		var trust trustError
		if errors.As(err, &trust) {
			return trust.error
		}
		if strings.Contains(err.Error(), "ssh: unable to authenticate") || strings.Contains(err.Error(), "Too many authentication failures") || strings.Contains(err.Error(), "ssh: disconnect, reason 14:") {
			if stored {
				return prompt
			}
			return errors.New("SSH 认证失败，请检查用户名和凭据")
		}
		return sshError(err)
	}
	client := ssh.NewClient(cc, ch, req)
	if remember && used && !stored {
		if err := a.saveCredential(s, secret); err != nil {
			return err
		}
	}
	secret = ""
	if id == "" {
		return sshError(client.Close())
	}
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
	sh.Stdout = w
	sh.Stderr = w
	if err = sh.Shell(); err != nil {
		r.Close()
		return sshError(err)
	}
	conn.SetDeadline(time.Time{})
	current := &session{client: client, shell: sh, in: in, out: r}
	if old, loaded := a.sessions.Swap(id, current); loaded {
		old.(*session).close()
	}
	ok = true
	done := make(chan struct{})
	go current.wait(w, done)
	go current.heartbeat(done, 15*time.Second, 10*time.Second)
	return nil
}
func (a *App) Close(id string) {
	if v, ok := a.sessions.LoadAndDelete(id); ok {
		v.(*session).close()
	}
}
func (a *App) Read(id string) (string, error) {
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
		if !s.ended.Load() {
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
func (a *App) Input(id, data string) error {
	if v, ok := a.sessions.Load(id); ok {
		s := v.(*session)
		_, err := io.WriteString(s.in, data)
		return s.requestError(err)
	}
	return errors.New("连接已关闭")
}
func (a *App) Resize(id string, cols, rows int) error {
	if v, ok := a.sessions.Load(id); ok {
		s := v.(*session)
		return s.requestError(s.shell.WindowChange(rows, cols))
	}
	return nil
}
