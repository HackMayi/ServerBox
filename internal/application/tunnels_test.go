package application

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func tunnelCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func tunnelEventually(t *testing.T, check func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for !check() {
		if time.Now().After(until) {
			t.Fatal("隧道状态未按期更新")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The peer handles direct-tcpip in memory. It never dials the requested address.
func tunnelPeer(t *testing.T, a *Application, id string) *atomic.Int32 {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	tunnelCheck(t, err)
	signer, err := ssh.NewSignerFromKey(key)
	tunnelCheck(t, err)
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	tunnelCheck(t, err)
	defer ln.Close()
	requests := new(atomic.Int32)
	go func() {
		raw, err := ln.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		peer, channels, reqs, err := ssh.NewServerConn(raw, cfg)
		if err != nil {
			return
		}
		defer peer.Close()
		go ssh.DiscardRequests(reqs)
		for ch := range channels {
			requests.Add(1)
			var msg struct {
				Host       string
				Port       uint32
				Origin     string
				OriginPort uint32
			}
			if ch.ChannelType() != "direct-tcpip" || ssh.Unmarshal(ch.ExtraData(), &msg) != nil || msg.Host != "127.0.0.1" || msg.Port != 5432 {
				ch.Reject(ssh.Prohibited, "denied")
				continue
			}
			stream, req, err := ch.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(req)
			go func() { defer stream.Close(); io.Copy(stream, stream); stream.Write([]byte("!")) }()
		}
	}()
	client, err := ssh.Dial("tcp4", ln.Addr().String(), &ssh.ClientConfig{User: "test", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: 3 * time.Second})
	tunnelCheck(t, err)
	out, w := io.Pipe()
	t.Cleanup(func() { w.Close() })
	a.sessions.Store(id, &session{client: client, out: out})
	t.Cleanup(func() { a.Close(id) })
	return requests
}

func TestTunnelLifecycle(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	calls := tunnelPeer(t, a, "one")
	tunnelPeer(t, a, "two")
	reserved, err := net.Listen("tcp4", "127.0.0.1:0")
	tunnelCheck(t, err)
	defer reserved.Close()
	port := reserved.Addr().(*net.TCPAddr).Port
	c := TunnelConfig{LocalPort: port, Host: "127.0.0.1", RemotePort: 5432, Restore: true}
	tunnelCheck(t, a.AddTunnel("srv", c))
	if a.AddTunnel("srv", c) == nil || a.StartTunnel("one", "srv", c) == nil {
		t.Fatal("重复配置或端口冲突未拒绝")
	}
	reserved.Close()
	tunnelCheck(t, a.StartTunnel("one", "srv", c))
	tunnelCheck(t, a.StartTunnel("one", "srv", c))
	status := func(id string) TunnelStatus {
		list, err := a.ListTunnels(id, "srv")
		tunnelCheck(t, err)
		if len(list.Items) != 1 {
			t.Fatal(list)
		}
		return list.Items[0]
	}
	tunnelCheck(t, a.StopTunnel("two", port))
	if !status("one").Running || !status("two").Elsewhere || calls.Load() != 0 || a.DeleteTunnel("srv", port) == nil {
		t.Fatal("会话隔离或按需连接异常")
	}
	dial := func() net.Conn {
		conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(port), time.Second)
		tunnelCheck(t, err)
		t.Cleanup(func() { conn.Close() })
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		return conn
	}
	first, second := dial(), dial()
	_, err = first.Write([]byte("ping"))
	tunnelCheck(t, err)
	buf := make([]byte, 4)
	_, err = io.ReadFull(first, buf)
	tunnelCheck(t, err)
	if string(buf) != "ping" {
		t.Fatal(string(buf))
	}
	tunnelEventually(t, func() bool { return status("one").Connections == 2 })
	tunnelCheck(t, first.(*net.TCPConn).CloseWrite())
	data, err := io.ReadAll(first)
	tunnelCheck(t, err)
	if string(data) != "!" {
		t.Fatal("半关闭丢失响应")
	}
	tunnelEventually(t, func() bool { return status("one").Connections == 1 })
	tunnelCheck(t, a.StopTunnel("one", port))
	if _, err = second.Read(buf); err == nil || isTunnelTimeout(err) {
		t.Fatal("停止后本地连接未关闭")
	}
	tunnelCheck(t, a.StartTunnel("one", "srv", c))
	third := dial()
	tunnelEventually(t, func() bool { return status("one").Connections == 1 })
	a.tunnelSession("one").client.Close()
	tunnelEventually(t, func() bool { return !status("two").Elsewhere })
	if _, err = third.Read(buf); err == nil || isTunnelTimeout(err) {
		t.Fatal("断线后连接未关闭")
	}
	tunnelCheck(t, a.StartTunnel("two", "srv", c))
	tunnelCheck(t, a.StopTunnel("two", port))
	tunnelCheck(t, a.DeleteTunnel("srv", port))
	c.RemotePort = 5433
	tunnelCheck(t, a.AddTunnel("srv", c))
	tunnelCheck(t, a.StartTunnel("two", "srv", c))
	dial()
	tunnelEventually(t, func() bool { return status("two").Error != "" })
	if !status("two").Running || status("two").Connections != 0 {
		t.Fatal("拒绝转发后状态错误")
	}
}
func isTunnelTimeout(err error) bool { v, ok := err.(net.Error); return ok && v.Timeout() }

func TestTunnelConfig(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	for _, bad := range []TunnelConfig{{0, "localhost", 1, false}, {1, "localhost", 65536, false}, {1, "", 22, false}, {1, "a:23", 22, false}, {1, "bad\nhost", 22, false}} {
		if a.AddTunnel("a", bad) == nil {
			t.Fatal(bad)
		}
	}
	c := TunnelConfig{12345, "::1", 80, true}
	tunnelCheck(t, a.AddTunnel("a", c))
	b := &Application{dir: a.dir}
	list, err := b.ListTunnels("offline", "a")
	tunnelCheck(t, err)
	if list.Online || len(list.Items) != 1 || list.Items[0].Config != c || list.Items[0].Running {
		t.Fatal(list)
	}
	other, err := b.ListTunnels("offline", "b")
	tunnelCheck(t, err)
	if len(other.Items) != 0 || b.StartTunnel("offline", "a", c) == nil {
		t.Fatal("服务器隔离或离线检查失败")
	}
	tunnelCheck(t, b.DeleteTunnel("a", c.LocalPort))
	list, err = a.ListTunnels("offline", "a")
	tunnelCheck(t, err)
	if len(list.Items) != 0 {
		t.Fatal(list)
	}
}
