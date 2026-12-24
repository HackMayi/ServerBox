package application

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"path/filepath"
	"serverbox/internal/auth"
	"testing"
)

func TestAuthenticationSentinels(t *testing.T) {
	if needSecret != auth.ErrNeedSecret || keyLocked != auth.ErrKeyLocked {
		t.Fatal("authentication sentinel identity changed")
	}
	if method, err := authentication(Server{}, ""); method != nil || err != auth.ErrNeedSecret {
		t.Fatalf("missing secret: %v, %v", method, err)
	}
	if method, err := authentication(Server{}, "temporary"); method == nil || err != nil {
		t.Fatalf("secret strategy: %v, %v", method, err)
	}
	if method, err := authentication(Server{Key: "relative.pem"}, ""); method != nil || err == nil || err.Error() != "请选择本机私钥文件" {
		t.Fatalf("relative key path: %v, %v", method, err)
	}
}

func TestSession(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s := Server{ID: "local", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "tester", Name: "本地测试"}
	if err = a.Save([]Server{s}); err != nil {
		t.Fatal(err)
	}
	rows, err := a.Servers()
	if err != nil || len(rows) != 1 || rows[0] != s {
		t.Fatal(rows, err)
	}
	addr := ln.Addr().String()
	if err = a.save("hosts.json", map[string]string{addr: "changed"}); err != nil {
		t.Fatal(err)
	}
	if a.verify(addr, signer.PublicKey()) == nil {
		t.Fatal("accepted changed fingerprint")
	}
	if err = a.save("hosts.json", map[string]string{addr: ssh.FingerprintSHA256(signer.PublicKey())}); err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if string(p) != "temporary" || m.User() != "tester" {
			return nil, io.EOF
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, channels, req, e := ssh.NewServerConn(c, cfg)
				if e != nil {
					return
				}
				go ssh.DiscardRequests(req)
				for ch := range channels {
					stream, requests, e := ch.Accept()
					if e != nil {
						return
					}
					go func() {
						for r := range requests {
							r.Reply(true, nil)
							if r.Type == "shell" || r.Type == "exec" {
								go io.Copy(stream, stream)
							}
						}
					}()
				}
			}()
		}
	}()
	for _, id := range []string{"one", "two"} {
		if err = a.Connect(id, s, "temporary", 80, 24); err != nil {
			t.Fatal(err)
		}
		defer a.Close(id)
		if err = a.Resize(id, 90, 30); err != nil {
			t.Fatal(err)
		}
		if err = a.Input(id, id+"中文"); err != nil {
			t.Fatal(err)
		}
	}
	if err = a.ContainerShell("one", "exec-invalid", "x; exit", 80, 24); err == nil {
		t.Fatal("invalid ID accepted")
	}
	if err = a.ContainerShell("one", "exec-test", "123456abcdef", 80, 24); err != nil {
		t.Fatal(err)
	}
	if err = a.Input("exec-test", "child"); err != nil {
		t.Fatal(err)
	}
	if data, e := a.Read("exec-test"); e != nil || data != base64.StdEncoding.EncodeToString([]byte("child")) {
		t.Fatal(data, e)
	}
	a.Close("exec-test")
	if err = a.Resize("one", 100, 36); err != nil {
		t.Fatal("parent lost after container close", err)
	}
	for _, id := range []string{"two", "one"} {
		b, e := a.Read(id)
		if e != nil || b != base64.StdEncoding.EncodeToString([]byte(id+"中文")) {
			t.Fatal(b, e)
		}
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "test", []byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	s.Key = filepath.Join(a.dir, "test.pem")
	if err = os.WriteFile(s.Key, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = authentication(s, ""); err == nil || err.Error() != "KEY_LOCKED" {
		t.Fatal(err)
	}
	if _, err = authentication(s, "test"); err != nil {
		t.Fatal(err)
	}
}
