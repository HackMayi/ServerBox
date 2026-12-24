package application

import (
	"crypto/ed25519"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestJumpIndependentTrustAndCredentials(t *testing.T) {
	a, target := localSSH(t, nil, nil)
	_, key, _ := ed25519.GenerateKey(nil)
	signer, _ := ssh.NewSignerFromKey(key)
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if string(p) != "jump-secret" {
			return nil, errors.New("denied")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var active atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			active.Add(1)
			go func() {
				defer conn.Close()
				defer active.Add(-1)
				_, channels, requests, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for c := range channels {
					if c.ChannelType() != "direct-tcpip" {
						c.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					var dest struct {
						Host       string
						Port       uint32
						Origin     string
						OriginPort uint32
					}
					ssh.Unmarshal(c.ExtraData(), &dest)
					if dest.Host != target.Host || int(dest.Port) != target.Port {
						c.Reject(ssh.Prohibited, "unexpected target")
						continue
					}
					remote, err := net.DialTimeout("tcp", net.JoinHostPort(dest.Host, strconv.Itoa(int(dest.Port))), time.Second)
					if err != nil {
						c.Reject(ssh.ConnectionFailed, "failed")
						continue
					}
					ch, req, err := c.Accept()
					if err != nil {
						remote.Close()
						continue
					}
					go ssh.DiscardRequests(req)
					go func() {
						defer remote.Close()
						defer ch.Close()
						go func() { io.Copy(ch, remote); ch.Close() }()
						io.Copy(remote, ch)
					}()
				}
			}()
		}
	}()
	jump := Server{ID: "jump", Name: "测试跳板", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "jump"}
	target.JumpID = jump.ID
	if err := a.Save([]Server{jump, target}); err != nil {
		t.Fatal(err)
	}
	pins := map[string]string{}
	a.load("hosts.json", &pins)
	pins[ln.Addr().String()] = ssh.FingerprintSHA256(signer.PublicKey())
	a.save("hosts.json", pins)
	if err := a.saveCredential(jump, "jump-secret"); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", target, fakePassword, false); err != nil {
		t.Fatal(err)
	}
	// The target pin must still be checked through the authenticated jump transport.
	targetAddr := net.JoinHostPort(target.Host, strconv.Itoa(target.Port))
	old := pins[targetAddr]
	pins[targetAddr] = ssh.FingerprintSHA256(signer.PublicKey())
	a.save("hosts.json", pins)
	if err := a.Open("", target, fakePassword, false); err == nil || !strings.Contains(err.Error(), "指纹发生变化") {
		t.Fatal(err)
	}
	pins[targetAddr] = old
	pins[ln.Addr().String()] = old
	a.save("hosts.json", pins)
	if err := a.Open("", target, fakePassword, false); err == nil || !strings.Contains(err.Error(), "JUMP_AUTH:") || !strings.Contains(err.Error(), "指纹发生变化") {
		t.Fatal(err)
	}
	a.Forget(jump)
	if err := a.Open("", target, fakePassword, false); err == nil || !strings.Contains(err.Error(), "已保存密码") || strings.Contains(err.Error(), "NEED_SECRET") {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for active.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if active.Load() != 0 {
		t.Fatal("jump transport leaked")
	}
}
