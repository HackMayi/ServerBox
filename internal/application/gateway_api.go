package application

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/ssh"
)

func (a *Application) GatewayStatus() (GatewayStatus, error) {
	p, err := a.loadGateway()
	if err != nil {
		return GatewayStatus{}, err
	}
	out := GatewayStatus{Profile: publicProfile(p), Members: []gatewayMember{}, Servers: []gatewayTarget{}, Sessions: []gatewaySession{}, AppChannel: gatewayEditionForApp().Channel}
	if p.URL == "" {
		return out, nil
	}
	out.Configured = true
	var health struct {
		OK             bool   `json:"ok"`
		Name           string `json:"name"`
		Fingerprint    string `json:"fingerprint"`
		SSHFingerprint string `json:"sshFingerprint"`
		Channel        string `json:"channel"`
	}
	if err := gatewayDo(p, "", "GET", "/v1/health", nil, &health); err != nil {
		out.Error = err.Error()
		return out, nil
	}
	if err := gatewayChannelMismatch(health.Channel); err != nil {
		out.Error = err.Error()
		return out, nil
	}
	if health.Channel != "" {
		out.Profile.Channel = reportedGatewayChannel(health.Channel)
	}
	out.Online = true
	if p.Role == "admin" {
		token, err := unlockLocal(p.AdminToken)
		if err != nil {
			out.Error = err.Error()
			return out, nil
		}
		_ = gatewayDo(p, token, "GET", "/v1/admin/members", nil, &out.Members)
		_ = gatewayDo(p, token, "GET", "/v1/admin/servers", nil, &out.Servers)
		_ = gatewayDo(p, token, "GET", "/v1/admin/sessions", nil, &out.Sessions)
	} else if p.Role == "member" {
		token, err := unlockLocal(p.DeviceToken)
		if err != nil {
			out.Error = err.Error()
			return out, nil
		}
		var me struct {
			Member  gatewayMember   `json:"member"`
			Servers []gatewayTarget `json:"servers"`
		}
		if err := gatewayDo(p, token, "GET", "/v1/me", nil, &me); err != nil {
			out.Error = err.Error()
			return out, nil
		}
		out.Members = []gatewayMember{me.Member}
		out.Servers = me.Servers
	}
	return out, nil
}

func (a *Application) GatewayConnect(rawURL, adminToken, fingerprint, sshHost string, sshPort int) (GatewayProfile, error) {
	if !strings.HasPrefix(rawURL, "https://") || adminToken == "" {
		return GatewayProfile{}, errors.New("请填写网关地址和管理员令牌")
	}
	p := GatewayProfile{Role: "admin", URL: strings.TrimRight(rawURL, "/"), TLSFingerprint: fingerprint, SSHHost: sshHost, SSHPort: sshPort}
	var health struct {
		OK             bool   `json:"ok"`
		Name           string `json:"name"`
		Fingerprint    string `json:"fingerprint"`
		SSHFingerprint string `json:"sshFingerprint"`
		Channel        string `json:"channel"`
	}
	if err := gatewayDo(p, "", "GET", "/v1/health", nil, &health); err != nil {
		return GatewayProfile{}, err
	}
	if err := gatewayChannelMismatch(health.Channel); err != nil {
		return GatewayProfile{}, err
	}
	if fingerprint != "" && !strings.EqualFold(fingerprint, health.Fingerprint) {
		return GatewayProfile{}, errors.New("网关证书指纹不匹配")
	}
	p.Name, p.TLSFingerprint, p.SSHFingerprint = health.Name, health.Fingerprint, health.SSHFingerprint
	p.Channel = reportedGatewayChannel(health.Channel)
	if err := gatewayDo(p, adminToken, "GET", "/v1/admin/status", nil, &map[string]any{}); err != nil {
		return GatewayProfile{}, err
	}
	enc, err := protectLocal(adminToken)
	if err != nil {
		return GatewayProfile{}, err
	}
	p.AdminToken = enc
	if p.SSHHost == "" {
		p.SSHHost = strings.TrimPrefix(strings.TrimPrefix(p.URL, "https://"), "http://")
		if host, _, ok := strings.Cut(p.SSHHost, ":"); ok {
			p.SSHHost = host
		}
	}
	if p.SSHPort == 0 {
		p.SSHPort = 2222
	}
	if err := a.saveGateway(p); err != nil {
		return GatewayProfile{}, err
	}
	return publicProfile(p), nil
}

func (a *Application) GatewayEnroll(serverIDs []string) ([]string, error) {
	p, token, err := a.adminGateway()
	if err != nil {
		return nil, err
	}
	list, err := a.Servers()
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range serverIDs {
		want[id] = true
	}
	steps := []string{}
	for _, s := range list {
		if gatewayServer(s) || (len(want) > 0 && !want[s.ID]) {
			continue
		}
		var enrolled struct {
			PublicKey string `json:"publicKey"`
		}
		body := map[string]any{"id": s.ID, "name": s.Name, "group": s.Group, "host": s.Host, "user": s.User, "port": s.Port, "fingerprint": a.knownFingerprint(s)}
		if err := gatewayDo(p, token, "POST", "/v1/admin/servers", body, &enrolled); err != nil {
			return steps, fmt.Errorf("%s：%w", s.Name, err)
		}
		sess, sid, temp, err := a.openOperationSession(s)
		if err != nil {
			return steps, fmt.Errorf("%s：%w", s.Name, err)
		}
		key := strings.TrimSpace(enrolled.PublicKey)
		cmd := "umask 077; mkdir -p ~/.ssh; touch ~/.ssh/authorized_keys; grep -qxF " + shellQuote(key) + " ~/.ssh/authorized_keys || printf '%s\\n' " + shellQuote(key) + " >> ~/.ssh/authorized_keys"
		_, err = a.sessionExec(sess, cmd)
		if temp {
			a.Close(sid)
		}
		if err != nil {
			return steps, fmt.Errorf("%s 写入网关公钥失败：%w", s.Name, err)
		}
		steps = append(steps, s.Name+" 已接入")
	}
	return steps, nil
}

func (a *Application) GatewayCreateMember(name string, serverIDs []string) (gatewayMember, error) {
	p, token, err := a.adminGateway()
	if err != nil {
		return gatewayMember{}, err
	}
	var member gatewayMember
	err = gatewayDo(p, token, "POST", "/v1/admin/members", map[string]any{"name": name, "servers": serverIDs}, &member)
	return member, err
}

func (a *Application) GatewayGrant(memberID string, serverIDs []string) error {
	p, token, err := a.adminGateway()
	if err != nil {
		return err
	}
	return gatewayDo(p, token, "POST", "/v1/admin/members/"+memberID+"/grant", map[string]any{"servers": serverIDs}, nil)
}

func (a *Application) GatewayExportAccess(memberID string) (bool, error) {
	p, token, err := a.adminGateway()
	if err != nil {
		return false, err
	}
	var invite struct {
		Token string `json:"token"`
	}
	if err := gatewayDo(p, token, "POST", "/v1/admin/invites", map[string]any{"memberId": memberID, "hours": 72}, &invite); err != nil {
		return false, err
	}
	var members []gatewayMember
	_ = gatewayDo(p, token, "GET", "/v1/admin/members", nil, &members)
	name := memberID
	for _, m := range members {
		if m.ID == memberID {
			name = m.Name
		}
	}
	pack, err := encodeAccess(AccessPackage{Name: p.Name, URL: p.URL, SSHHost: p.SSHHost, SSHPort: p.SSHPort, TLSFingerprint: p.TLSFingerprint, SSHFingerprint: p.SSHFingerprint, Invite: invite.Token, MemberName: name, Channel: p.Channel})
	if err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出团队授权包", DefaultFilename: name + ".sbaccess", Filters: []runtime.FileFilter{{DisplayName: "ServerBox 授权包 (*.sbaccess)", Pattern: "*.sbaccess"}}})
	if err != nil || path == "" {
		return false, err
	}
	if err := os.WriteFile(path, pack, 0600); err != nil {
		return false, err
	}
	return true, nil
}

func (a *Application) GatewayImportAccess() ([]Server, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "导入团队授权包", Filters: []runtime.FileFilter{{DisplayName: "ServerBox 授权包 (*.sbaccess)", Pattern: "*.sbaccess"}}})
	if err != nil || path == "" {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pack AccessPackage
	if json.Unmarshal(data, &pack) != nil || pack.Format != "ServerBoxAccess" || pack.Invite == "" || pack.URL == "" {
		return nil, errors.New("授权包无效")
	}
	priv, pub, err := newDeviceKey()
	if err != nil {
		return nil, err
	}
	p := GatewayProfile{Role: "member", Name: pack.Name, URL: pack.URL, SSHHost: pack.SSHHost, SSHPort: pack.SSHPort, TLSFingerprint: pack.TLSFingerprint, SSHFingerprint: pack.SSHFingerprint, MemberName: pack.MemberName, Channel: pack.Channel}
	var health struct {
		Channel string `json:"channel"`
	}
	if err := gatewayDo(p, "", "GET", "/v1/health", nil, &health); err != nil {
		return nil, err
	}
	if err := gatewayChannelMismatch(health.Channel); err != nil {
		return nil, err
	}
	if health.Channel != "" {
		p.Channel = reportedGatewayChannel(health.Channel)
	}
	var activated struct {
		Token   string          `json:"token"`
		Member  gatewayMember   `json:"member"`
		Servers []gatewayTarget `json:"servers"`
	}
	if err := gatewayDo(p, "", "POST", "/v1/activate", map[string]any{"invite": pack.Invite, "publicKey": pub, "device": hostname()}, &activated); err != nil {
		return nil, err
	}
	encToken, err := protectLocal(activated.Token)
	if err != nil {
		return nil, err
	}
	encKey, err := protectLocal(priv)
	if err != nil {
		return nil, err
	}
	p.DeviceToken, p.DeviceKey, p.MemberID, p.MemberName = encToken, encKey, activated.Member.ID, activated.Member.Name
	if err := a.saveGateway(p); err != nil {
		return nil, err
	}
	return a.GatewaySyncServers()
}

func (a *Application) GatewaySyncServers() ([]Server, error) {
	p, err := a.loadGateway()
	if err != nil {
		return nil, err
	}
	if p.Role != "member" {
		return a.Servers()
	}
	token, err := unlockLocal(p.DeviceToken)
	if err != nil {
		return nil, err
	}
	var me struct {
		Member  gatewayMember   `json:"member"`
		Servers []gatewayTarget `json:"servers"`
	}
	if err := gatewayDo(p, token, "GET", "/v1/me", nil, &me); err != nil {
		return nil, err
	}
	current, err := a.Servers()
	if err != nil {
		return nil, err
	}
	kept := []Server{}
	for _, s := range current {
		if !gatewayServer(s) {
			kept = append(kept, s)
		}
	}
	for _, t := range me.Servers {
		kept = append(kept, Server{ID: t.ID, Name: t.Name, Group: t.Group, Host: t.Host, User: t.User, Port: t.Port, AuthMode: "gateway", Key: "gateway:" + t.ID})
	}
	if err := a.Save(kept); err != nil {
		return nil, err
	}
	return kept, nil
}

func (a *Application) GatewayDisable(memberID string) (map[string]any, error) {
	p, token, err := a.adminGateway()
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = gatewayDo(p, token, "POST", "/v1/admin/members/"+memberID+"/disable", map[string]any{}, &out)
	return out, err
}

func (a *Application) GatewayDelete(memberID string) (map[string]any, error) {
	p, token, err := a.adminGateway()
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = gatewayDo(p, token, "POST", "/v1/admin/members/"+memberID+"/delete", map[string]any{}, &out)
	return out, err
}

func (a *Application) GatewayEnable(memberID string) error {
	p, token, err := a.adminGateway()
	if err != nil {
		return err
	}
	return gatewayDo(p, token, "POST", "/v1/admin/members/"+memberID+"/enable", map[string]any{}, nil)
}

func (a *Application) adminGateway() (GatewayProfile, string, error) {
	p, err := a.loadGateway()
	if err != nil {
		return GatewayProfile{}, "", err
	}
	if p.Role != "admin" || p.URL == "" {
		return GatewayProfile{}, "", errors.New("请先部署或连接团队网关")
	}
	token, err := unlockLocal(p.AdminToken)
	return p, token, err
}

func (a *Application) knownFingerprint(s Server) string {
	pins := map[string]string{}
	if a.load("hosts.json", &pins) != nil {
		return ""
	}
	return pins[fmt.Sprintf("%s:%d", s.Host, s.Port)]
}

func hostname() string {
	name, _ := os.Hostname()
	if name == "" {
		return "device"
	}
	return name
}

func (a *Application) gatewayAuth() (ssh.AuthMethod, GatewayProfile, error) {
	p, err := a.loadGateway()
	if err != nil {
		return nil, p, err
	}
	if p.Role != "member" {
		return nil, p, errors.New("当前不是团队成员模式")
	}
	token, err := unlockLocal(p.DeviceToken)
	if err != nil {
		return nil, p, err
	}
	var me map[string]any
	if err := gatewayDo(p, token, "GET", "/v1/me", nil, &me); err != nil {
		return nil, p, err
	}
	priv, err := unlockLocal(p.DeviceKey)
	if err != nil {
		return nil, p, err
	}
	method, err := privateAuth([]byte(priv), "")
	return method, p, err
}

func (a *Application) dialGatewaySSH(s Server) (*ssh.Client, []*ssh.Client, error) {
	method, p, err := a.gatewayAuth()
	if err != nil {
		return nil, nil, err
	}
	if p.SSHHost == "" || p.SSHPort < 1 {
		return nil, nil, errors.New("网关 SSH 地址无效")
	}
	addr := net.JoinHostPort(p.SSHHost, strconv.Itoa(p.SSHPort))
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return nil, nil, errNetwork
	}
	cfg := &ssh.ClientConfig{
		User: "sbx:" + s.ID,
		Auth: []ssh.AuthMethod{method},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fp := ssh.FingerprintSHA256(key)
			if p.SSHFingerprint != "" && fp != p.SSHFingerprint {
				return errors.New("网关主机指纹不匹配")
			}
			return nil
		},
		Timeout: 15 * time.Second,
	}
	cc, ch, req, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		return nil, nil, errors.New("无法通过网关连接，授权可能已被禁用或网关不可用")
	}
	return ssh.NewClient(cc, ch, req), nil, nil
}

func (a *Application) connectGateway(id string, s Server, cols, rows int) error {
	client, parents, err := a.dialGatewaySSH(s)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			client.Close()
		}
	}()
	if id == "" {
		ok = true
		client.Close()
		return nil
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
	sh.Stdout, sh.Stderr = w, w
	if err = sh.Shell(); err != nil {
		r.Close()
		w.Close()
		return sshError(err)
	}
	current := &session{target: s, client: client, parents: parents, shell: sh, in: in, out: r}
	if old, loaded := a.sessions.Swap(id, current); loaded {
		a.closeSession(old.(*session))
	}
	ok = true
	done := make(chan struct{})
	go current.wait(w, done)
	go current.heartbeat(done, 15*time.Second, 10*time.Second)
	return nil
}
