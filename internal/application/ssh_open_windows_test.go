package application

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

const fakePassword = "dummy-only-测试-123"

func localSSH(t *testing.T, shell func(ssh.Channel), global func(*ssh.Request)) (*Application, Server) {
	t.Helper()
	a := &Application{dir: t.TempDir()}
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, candidate []byte) (*ssh.Permissions, error) {
		if string(candidate) != fakePassword {
			return nil, errors.New("denied")
		}
		return nil, nil
	}, PublicKeyCallback: func(_ ssh.ConnMetadata, _ ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil }}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close("term"); ln.Close() })
	if err := a.save("hosts.json", map[string]string{ln.Addr().String(): ssh.FingerprintSHA256(signer.PublicKey())}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, channels, requests, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				go func() {
					for req := range requests {
						if global != nil {
							global(req)
						} else {
							req.Reply(false, nil)
						}
					}
				}()
				for c := range channels {
					ch, reqs, err := c.Accept()
					if err != nil {
						return
					}
					for r := range reqs {
						r.Reply(true, nil)
						if r.Type == "shell" && shell != nil {
							shell(ch)
						}
					}
				}
			}()
		}
	}()
	return a, Server{ID: "test", User: "tester", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}
}

func TestOpenCredentials(t *testing.T) {
	a, s := localSSH(t, nil, nil)
	if err := a.Open("", s, "", true); err != needSecret {
		t.Fatal(err)
	}
	if err := a.Open("", s, "wrong-secret", true); err == nil || strings.Contains(err.Error(), "wrong-secret") || strings.HasPrefix(err.Error(), "NETWORK:") {
		t.Fatal("unsafe authentication error")
	}
	if err := a.Open("", s, fakePassword, false); err != nil {
		t.Fatal(err)
	}
	if saved, err := a.savedCredential(s); err != nil || saved != "" {
		t.Fatal("unexpected stored credential")
	}
	if err := a.saveCredential(s, "obsolete"); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", false); err != needSecret {
		t.Fatal(err)
	}
	if err := a.Open("", s, fakePassword, true); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", false); err != nil {
		t.Fatal(err)
	}
	name, _ := credentialBinding(s)
	data, err := os.ReadFile(filepath.Join(a.dir, name))
	if err != nil || bytes.Contains(data, []byte(fakePassword)) || bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString([]byte(fakePassword)))) {
		t.Fatal("credential storage failure")
	}
	for _, change := range []func(*Server){func(v *Server) { v.ID += "x" }, func(v *Server) { v.Host += "x" }, func(v *Server) { v.User += "x" }, func(v *Server) { v.Port++ }, func(v *Server) { v.Key = "key" }} {
		other := s
		change(&other)
		if saved, err := a.savedCredential(other); err != nil || saved != "" {
			t.Fatal("binding collision")
		}
		otherName, _ := credentialBinding(other)
		if err := os.WriteFile(filepath.Join(a.dir, otherName), data, 0600); err != nil {
			t.Fatal(err)
		}
		if saved, err := a.savedCredential(other); err == nil || saved != "" {
			t.Fatal("accepted transplanted credential")
		}
	}
	if err := a.Open("", s, "invalid", true); err == nil {
		t.Fatal("accepted invalid candidate")
	}
	if err := a.Open("", s, "", false); err != nil {
		t.Fatal(err)
	}
	if err := a.save(name, []byte("corrupt")); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", false); err != needSecret {
		t.Fatal(err)
	}
	for range 2 {
		if err := a.Forget(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(a.dir, name)); !os.IsNotExist(err) {
		t.Fatal("credential not removed")
	}
}

func TestRememberLogin(t *testing.T) {
	a, s := localSSH(t, nil, nil)
	s.Name, s.Group = "本地", "测试"
	if err := a.Save([]Server{s}); err != nil {
		t.Fatal(err)
	}
	if err := a.RememberLogin(s, fakePassword); err != nil {
		t.Fatal(err)
	}
	restarted := &Application{dir: a.dir}
	if err := restarted.Open("", s, "", false); err != nil {
		t.Fatal(err)
	}
	if err := restarted.RememberLogin(s, ""); err == nil {
		t.Fatal("empty secret accepted")
	}
	export, err := backupEncode(BackupResult{Servers: []Server{s}})
	if err != nil || bytes.Contains(export, []byte(fakePassword)) {
		t.Fatal("backup", err)
	}
	if err := restarted.Forget(s); err != nil {
		t.Fatal(err)
	}
	if err := restarted.Open("", s, "", false); err != needSecret {
		t.Fatal(err)
	}
	s.Key = "file"
	if err := a.RememberLogin(s, fakePassword); err == nil {
		t.Fatal("unexpected key mode")
	}
}

func TestOpenPrivateKey(t *testing.T) {
	a, s := localSSH(t, nil, nil)
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "test", []byte(fakePassword))
	if err != nil {
		t.Fatal(err)
	}
	s.Key = filepath.Join(a.dir, "temp.pem")
	if err := os.WriteFile(s.Key, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", true); err != keyLocked {
		t.Fatal(err)
	}
	if err := a.saveCredential(s, "expired"); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", false); err != keyLocked {
		t.Fatal(err)
	}
	if err := a.Open("", s, fakePassword, true); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", false); err != nil {
		t.Fatal(err)
	}
	if err := a.Forget(s); err != nil {
		t.Fatal(err)
	}
	if err := a.Open("", s, "", false); err != keyLocked {
		t.Fatal(err)
	}
}

func TestShellEnd(t *testing.T) {
	for _, mode := range []string{"exit", "status", "lost", "close", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			seen := make(chan string, 2)
			a, s := localSSH(t, func(ch ssh.Channel) {
				switch mode {
				case "exit", "status":
					status := uint32(0)
					if mode == "status" {
						status = 1
					}
					ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
					ch.Close()
				case "lost":
					ch.Close()
				}
			}, func(r *ssh.Request) {
				seen <- r.Type
				if len(seen) == 1 {
					r.Reply(false, nil)
				}
			})
			if err := a.Open("term", s, fakePassword, false); err != nil {
				t.Fatal(err)
			}
			if mode == "timeout" {
				v, _ := a.sessions.Load("term")
				done := make(chan struct{})
				defer close(done)
				go v.(*session).heartbeat(done, 10*time.Millisecond, 300*time.Millisecond)
			}
			result := make(chan error, 1)
			go func() { _, err := a.Read("term"); result <- err }()
			if mode == "close" {
				a.Close("term")
			}
			select {
			case err := <-result:
				switch mode {
				case "timeout", "lost":
					if err == nil || !strings.HasPrefix(err.Error(), "NETWORK:") {
						t.Fatal(err)
					}
				case "status":
					if err == nil || strings.HasPrefix(err.Error(), "NETWORK:") {
						t.Fatal(err)
					}
				default:
					if err != nil {
						t.Fatal(err)
					}
				}
			case <-time.After(3 * time.Second):
				t.Fatal("read blocked")
			}
			if mode == "timeout" && (len(seen) != 2 || <-seen != "keepalive"+"@"+"openssh.com") {
				t.Fatal("heartbeat reply handling")
			}
		})
	}
}

func TestUnexpectedEOF(t *testing.T) {
	a := &Application{}
	r, w := io.Pipe()
	a.sessions.Store("term", &session{out: r})
	w.Close()
	if _, err := a.Read("term"); err != errNetwork {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := a.Open("", Server{Host: "127.0.0.1", Port: port, User: "tester"}, fakePassword, false); err != errNetwork {
		t.Fatal(err)
	}
}
