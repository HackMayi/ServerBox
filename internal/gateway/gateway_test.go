package gateway

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestGatewayActivateProxyAndDisable(t *testing.T) {
	targetLn, targetFP, targetUser := startTargetSSH(t)
	defer targetLn.Close()

	srv, err := New(Config{DataDir: t.TempDir(), HTTPSAddr: "127.0.0.1:0", SSHAddr: "127.0.0.1:0", AdminToken: "admin-token-1", Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: insecureTLS()}}
	var enrolled struct {
		PublicKey string `json:"publicKey"`
		Server    Target `json:"server"`
	}
	adminJSON(t, client, srv, "POST", "/v1/admin/servers", map[string]any{
		"id": "web", "name": "web", "host": "127.0.0.1", "user": targetUser, "port": targetLn.Addr().(*net.TCPAddr).Port, "fingerprint": targetFP,
	}, &enrolled)
	if enrolled.PublicKey == "" {
		t.Fatal("missing public key")
	}
	authorizeTarget(t, enrolled.PublicKey)

	var member Member
	adminJSON(t, client, srv, "POST", "/v1/admin/members", map[string]any{"name": "zhang", "servers": []string{"web"}}, &member)
	var invite Invite
	adminJSON(t, client, srv, "POST", "/v1/admin/invites", map[string]any{"memberId": member.ID, "hours": 1}, &invite)

	_, deviceKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(deviceKey)
	if err != nil {
		t.Fatal(err)
	}
	var activated struct {
		Token string `json:"token"`
	}
	postJSON(t, client, "https://"+srv.HTTPSAddr()+"/v1/activate", "", map[string]any{
		"invite": invite.Token, "publicKey": string(ssh.MarshalAuthorizedKey(signer.PublicKey())), "device": "pc",
	}, &activated)
	if activated.Token == "" {
		t.Fatal("activate failed")
	}

	time.Sleep(50 * time.Millisecond)
	sshClient := dialGateway(t, srv, signer, "sbx:web")
	session, err := sshClient.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	out, err := session.Output("ping")
	if err != nil || string(out) != "pong" {
		t.Fatalf("proxy exec: %q %v", out, err)
	}
	session.Close()
	sshClient.Close()

	var disabled map[string]any
	adminJSON(t, client, srv, "POST", "/v1/admin/members/"+member.ID+"/disable", map[string]any{}, &disabled)
	if _, err := ssh.Dial("tcp", srv.SSHAddr(), &ssh.ClientConfig{User: "sbx:web", Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 3 * time.Second}); err == nil {
		t.Fatal("disabled member still authenticated")
	}
}

func TestGatewayDeleteKicksSessions(t *testing.T) {
	targetLn, targetFP, targetUser := startTargetSSH(t)
	defer targetLn.Close()

	srv, err := New(Config{DataDir: t.TempDir(), HTTPSAddr: "127.0.0.1:0", SSHAddr: "127.0.0.1:0", AdminToken: "admin-token-1", Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: insecureTLS()}}
	var enrolled struct {
		PublicKey string `json:"publicKey"`
		Server    Target `json:"server"`
	}
	adminJSON(t, client, srv, "POST", "/v1/admin/servers", map[string]any{
		"id": "web", "name": "web", "host": "127.0.0.1", "user": targetUser, "port": targetLn.Addr().(*net.TCPAddr).Port, "fingerprint": targetFP,
	}, &enrolled)
	authorizeTarget(t, enrolled.PublicKey)

	var member Member
	adminJSON(t, client, srv, "POST", "/v1/admin/members", map[string]any{"name": "li", "servers": []string{"web"}}, &member)
	var invite Invite
	adminJSON(t, client, srv, "POST", "/v1/admin/invites", map[string]any{"memberId": member.ID, "hours": 1}, &invite)

	_, deviceKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(deviceKey)
	if err != nil {
		t.Fatal(err)
	}
	var activated struct {
		Token string `json:"token"`
	}
	postJSON(t, client, "https://"+srv.HTTPSAddr()+"/v1/activate", "", map[string]any{
		"invite": invite.Token, "publicKey": string(ssh.MarshalAuthorizedKey(signer.PublicKey())), "device": "pc",
	}, &activated)

	time.Sleep(50 * time.Millisecond)
	sshClient := dialGateway(t, srv, signer, "sbx:web")
	defer sshClient.Close()
	session, err := sshClient.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Output("ping"); err != nil {
		t.Fatal(err)
	}

	var deleted map[string]any
	adminJSON(t, client, srv, "POST", "/v1/admin/members/"+member.ID+"/delete", map[string]any{}, &deleted)
	if deleted["deleted"] != true {
		t.Fatalf("delete response: %#v", deleted)
	}
	if kicked, _ := deleted["kicked"].(float64); kicked < 1 {
		t.Fatalf("expected kicked sessions, got %#v", deleted["kicked"])
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(srv.Sessions()) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := len(srv.Sessions()); n != 0 {
		t.Fatalf("sessions still live: %d", n)
	}
	if _, err := ssh.Dial("tcp", srv.SSHAddr(), &ssh.ClientConfig{User: "sbx:web", Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 3 * time.Second}); err == nil {
		t.Fatal("deleted member still authenticated")
	}

	var members []Member
	adminJSON(t, client, srv, "GET", "/v1/admin/members", nil, &members)
	if len(members) != 0 {
		t.Fatalf("member still listed: %#v", members)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://"+srv.HTTPSAddr()+"/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+activated.Token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Fatal("deleted device token still valid")
	}
}

func adminJSON(t *testing.T, client *http.Client, srv *Server, method, path string, body any, dest any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := http.NewRequest(method, "https://"+srv.HTTPSAddr()+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+srv.AdminToken())
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s %s: %s", method, path, raw)
	}
	if dest != nil && json.Unmarshal(raw, dest) != nil {
		t.Fatalf("decode %s", raw)
	}
}

func postJSON(t *testing.T, client *http.Client, url, token string, body any, dest any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %s", url, raw)
	}
	if dest != nil && json.Unmarshal(raw, dest) != nil {
		t.Fatal(string(raw))
	}
}

func dialGateway(t *testing.T, srv *Server, signer ssh.Signer, user string) *ssh.Client {
	t.Helper()
	client, err := ssh.Dial("tcp", srv.SSHAddr(), &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("dial gateway %s: %v", srv.SSHAddr(), err)
	}
	return client
}

var targetAuthorized string

func authorizeTarget(t *testing.T, key string) {
	t.Helper()
	targetAuthorized = key
}

func startTargetSSH(t *testing.T) (net.Listener, string, string) {
	t.Helper()
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if targetAuthorized != "" && strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))) == strings.TrimSpace(targetAuthorized) {
			return nil, nil
		}
		return nil, io.EOF
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				scc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					if ch.ChannelType() != "session" {
						ch.Reject(ssh.UnknownChannelType, "")
						continue
					}
					channel, reqs, err := ch.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer channel.Close()
						for req := range reqs {
							if req.Type == "exec" {
								req.Reply(true, nil)
								channel.Write([]byte("pong"))
								channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
								return
							}
							req.Reply(false, nil)
						}
					}()
				}
				scc.Close()
			}()
		}
	}()
	return ln, ssh.FingerprintSHA256(signer.PublicKey()), "ec2-user"
}
