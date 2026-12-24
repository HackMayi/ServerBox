package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const tunnelFile = "tunnels.json"

type TunnelConfig struct {
	LocalPort  int    `json:"localPort"`
	Host       string `json:"host"`
	RemotePort int    `json:"remotePort"`
	Restore    bool   `json:"restore"`
}

type TunnelStatus struct {
	Config      TunnelConfig `json:"config"`
	Running     bool         `json:"running"`
	Connections int          `json:"connections"`
	Error       string       `json:"error"`
	Elsewhere   bool         `json:"elsewhere"`
}

type TunnelList struct {
	Online bool           `json:"online"`
	Items  []TunnelStatus `json:"items"`
}

type tunnelSet struct {
	app    *Application
	server string
	runs   map[int]*localTunnel
}

type localTunnel struct {
	net.Listener
	registry  *tunnelRegistry
	ctx       context.Context
	cancel    context.CancelFunc
	clients   map[net.Conn]bool
	lastError string
}

// One watcher per SSH transport, even across repeated stop/start cycles.
type tunnelRegistry struct {
	sync.Mutex
	sets map[*session]*tunnelSet
}

func (c TunnelConfig) validate() error {
	if c.LocalPort < 1 || c.LocalPort > 65535 || c.RemotePort < 1 || c.RemotePort > 65535 {
		return errors.New("端口范围为 1–65535")
	}
	if c.Host == "" || len(c.Host) > 255 || strings.ContainsAny(c.Host, "/\\[]@?#") || strings.IndexFunc(c.Host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 || (strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil) {
		return errors.New("请填写主机名或 IP 地址，不含协议、方括号和端口")
	}
	return nil
}

type tunnelConfigs map[string][]TunnelConfig

func (a *Application) tunnelConfigs(server string) (tunnelConfigs, error) {
	if strings.TrimSpace(server) == "" {
		return nil, errors.New("缺少服务器 ID")
	}
	var all tunnelConfigs
	if err := a.load(tunnelFile, &all); err != nil {
		return nil, err
	}
	if all == nil {
		all = make(tunnelConfigs)
	}
	seen := map[int]bool{}
	for _, c := range all[server] {
		if err := c.validate(); err != nil {
			return nil, err
		}
		if seen[c.LocalPort] {
			return nil, errors.New("隧道配置包含重复端口")
		}
		seen[c.LocalPort] = true
	}
	return all, nil
}

func (a *Application) tunnelSession(id string) *session {
	v, _ := a.sessions.Load(id)
	s, _ := v.(*session)
	if s == nil || s.client == nil || s.ended.Load() {
		return nil
	}
	return s
}

func (a *Application) otherTunnel(s *session, server string, port int) bool {
	for owner, set := range a.tunnels.sets {
		if owner != s && set.app == a && set.server == server && set.runs[port] != nil && set.runs[port].ctx.Err() == nil {
			return true
		}
	}
	return false
}

func (a *Application) ListTunnels(id, server string) (TunnelList, error) {
	a.initialize()
	a.tunnels.Lock()
	defer a.tunnels.Unlock()
	s := a.tunnelSession(id)
	result := TunnelList{Online: s != nil, Items: []TunnelStatus{}}
	all, err := a.tunnelConfigs(server)
	if err != nil {
		return result, err
	}
	for _, c := range all[server] {
		item := TunnelStatus{Config: c, Elsewhere: a.otherTunnel(s, server, c.LocalPort)}
		if set := a.tunnels.sets[s]; set != nil && set.server == server {
			if r := set.runs[c.LocalPort]; r != nil {
				item.Running = r.ctx.Err() == nil
				item.Error = r.lastError
				for _, connected := range r.clients {
					if connected {
						item.Connections++
					}
				}
			}
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (a *Application) AddTunnel(server string, c TunnelConfig) error {
	c.Host = strings.TrimSpace(c.Host)
	if err := c.validate(); err != nil {
		return err
	}
	a.initialize()
	a.tunnels.Lock()
	defer a.tunnels.Unlock()
	all, err := a.tunnelConfigs(server)
	if err != nil {
		return err
	}
	for _, old := range all[server] {
		if old.LocalPort == c.LocalPort {
			return errors.New("该服务器已有相同本地端口")
		}
	}
	all[server] = append(all[server], c)
	return a.save(tunnelFile, all)
}

func (a *Application) DeleteTunnel(server string, port int) error {
	a.initialize()
	a.tunnels.Lock()
	defer a.tunnels.Unlock()
	if a.otherTunnel(nil, server, port) {
		return errors.New("请先在所属会话停止隧道")
	}
	all, err := a.tunnelConfigs(server)
	if err != nil {
		return err
	}
	for i, c := range all[server] {
		if c.LocalPort == port {
			all[server] = append(all[server][:i], all[server][i+1:]...)
			if err = a.save(tunnelFile, all); err != nil {
				return err
			}
			for _, set := range a.tunnels.sets {
				if set.app == a && set.server == server {
					delete(set.runs, port)
				}
			}
			return nil
		}
	}
	return nil
}

// Match the full saved route so stale panels cannot start a replacement target.
func (a *Application) StartTunnel(id, server string, c TunnelConfig) error {
	a.initialize()
	a.tunnels.Lock()
	defer a.tunnels.Unlock()
	s := a.tunnelSession(id)
	if s == nil {
		return errors.New("SSH 会话未连接")
	}
	all, err := a.tunnelConfigs(server)
	if err != nil {
		return err
	}
	found := false
	for _, saved := range all[server] {
		if saved == c {
			found = true
			break
		}
	}
	if !found {
		return errors.New("隧道配置已变更，请刷新")
	}
	set := a.tunnels.sets[s]
	if set != nil {
		if set.server != server {
			return errors.New("会话与服务器不匹配")
		}
		if r := set.runs[c.LocalPort]; r != nil && r.ctx.Err() == nil {
			return nil
		}
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(c.LocalPort)))
	if err != nil {
		return fmt.Errorf("本地端口 %d 无法监听，请检查占用和权限", c.LocalPort)
	}
	if set == nil {
		set = &tunnelSet{app: a, server: server, runs: make(map[int]*localTunnel)}
		a.tunnels.sets[s] = set
		go func() {
			_ = s.client.Wait()
			a.initialize()
			a.tunnels.Lock()
			defer a.tunnels.Unlock()
			for _, r := range set.runs {
				r.stop()
			}
			delete(a.tunnels.sets, s)
		}()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &localTunnel{Listener: ln, registry: &a.tunnels, ctx: ctx, cancel: cancel, clients: make(map[net.Conn]bool)}
	set.runs[c.LocalPort] = r
	go r.accept(s, net.JoinHostPort(c.Host, strconv.Itoa(c.RemotePort)))
	return nil
}

func (a *Application) StopTunnel(id string, port int) error {
	a.initialize()
	a.tunnels.Lock()
	defer a.tunnels.Unlock()
	if set := a.tunnels.sets[a.tunnelSession(id)]; set != nil {
		if r := set.runs[port]; r != nil {
			r.stop()
			delete(set.runs, port)
		}
	}
	return nil
}

func (r *localTunnel) stop() {
	r.cancel()
	r.Close()
	for conn := range r.clients {
		conn.Close()
		delete(r.clients, conn)
	}
}

func (r *localTunnel) accept(s *session, target string) {
	for {
		conn, err := r.Accept()
		r.registry.Lock()
		if r.ctx.Err() != nil {
			r.registry.Unlock()
			if conn != nil {
				conn.Close()
			}
			return
		}
		if err != nil {
			r.lastError = "本地监听异常，请重新启动"
			r.stop()
			r.registry.Unlock()
			return
		}
		r.clients[conn] = false
		r.registry.Unlock()
		go r.forward(s, conn, target)
	}
}

func (r *localTunnel) forward(s *session, local net.Conn, target string) {
	defer func() { local.Close(); r.registry.Lock(); delete(r.clients, local); r.registry.Unlock() }()
	ctx, cancel := context.WithTimeout(r.ctx, 15*time.Second)
	remote, err := s.client.DialContext(ctx, "tcp", target)
	cancel()
	r.registry.Lock()
	if err != nil {
		if r.ctx.Err() == nil {
			r.lastError = "目标连接失败，请检查地址、端口和 SSH 转发权限"
		}
		r.registry.Unlock()
		return
	}
	if r.ctx.Err() != nil {
		r.registry.Unlock()
		remote.Close()
		return
	}
	r.clients[local] = true
	r.lastError = ""
	r.registry.Unlock()
	defer remote.Close()
	cleanup := context.AfterFunc(r.ctx, func() { remote.Close() })
	defer cleanup()
	// Preserve TCP half-close for protocols that reply only after request EOF.
	done := make(chan error, 2)
	pump := func(dst, src net.Conn) {
		_, err := io.Copy(dst, src)
		if w, ok := dst.(interface{ CloseWrite() error }); ok && err == nil {
			err = w.CloseWrite()
		} else {
			dst.Close()
		}
		done <- err
	}
	go pump(remote, local)
	go pump(local, remote)
	for range 2 {
		select {
		case err := <-done:
			if err != nil {
				return
			}
		case <-r.ctx.Done():
			return
		}
	}
}
