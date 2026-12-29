package application

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

const fixtureShow = serviceCtl + "show --property=Id,Names,ActiveState -- web.service"
const fixtureRestart = serviceCtl + "restart -- web.service"

type mcpSSHFixture struct {
	a           *Application
	server      Server
	address     string
	fingerprint string
	connections atomic.Int32
	commands    chan string
}

func newMCPSSHFixture(t *testing.T) *mcpSSHFixture {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	s := Server{ID: "fixture", Group: "test", Name: "web", Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, User: "fixture"}
	f := &mcpSSHFixture{a: New(t.TempDir()), server: s, address: listener.Addr().String(), fingerprint: ssh.FingerprintSHA256(signer.PublicKey()), commands: make(chan string, 16)}
	password := rand.Text()
	cfg := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, presented []byte) (*ssh.Permissions, error) {
		if meta.User() != s.User || string(presented) != password {
			return nil, errors.New("invalid fixture credential")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	other := s
	other.ID, other.Name = "other", "ungranted"
	if err := f.a.Save([]Server{s, other}); err != nil {
		t.Fatal(err)
	}
	if err := f.a.saveCredential(s, password); err != nil {
		t.Fatal(err)
	}
	if err := f.a.save("hosts.json", map[string]string{f.address: f.fingerprint}); err != nil {
		t.Fatal(err)
	}
	f.policy(t, true, false)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			f.connections.Add(1)
			f.serve(conn, cfg)
		}
	}()
	t.Cleanup(func() { listener.Close(); <-done })
	return f
}

func (f *mcpSSHFixture) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, channels, requests, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for channel := range channels {
		if channel.ChannelType() != "session" {
			channel.Reject(ssh.UnknownChannelType, "session required")
			continue
		}
		stream, requests, err := channel.Accept()
		if err != nil {
			return
		}
		for r := range requests {
			var exec struct{ Command string }
			if r.Type != "exec" || ssh.Unmarshal(r.Payload, &exec) != nil {
				r.Reply(false, nil)
				continue
			}
			f.commands <- exec.Command
			r.Reply(true, nil)
			status := uint32(0)
			switch exec.Command {
			case fixtureShow:
				io.WriteString(stream, "Id=web.service\nNames=web.service\nActiveState=active\n")
			case fixtureRestart:
			default:
				status = 127
			}
			stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			break
		}
		stream.Close()
	}
}

func (f *mcpSSHFixture) policy(t *testing.T, enabled, write bool) {
	t.Helper()
	if err := f.a.SetMCPSettings(MCPPolicy{Enabled: enabled, Restricted: true, Grants: map[string]MCPGrant{f.server.ID: {Service: "web.service", Write: write}}}); err != nil {
		t.Fatal(err)
	}
}
func (f *mcpSSHFixture) checkCommands(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	for len(f.commands) > 0 {
		got = append(got, <-f.commands)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("SSH commands %q, want %q", got, want)
	}
}

func TestMCPCallLoopbackRead(t *testing.T) {
	f := newMCPSSHFixture(t)
	args := map[string]any{"server": "test/web"}
	result, err := MCPCall(t.Context(), f.a, "list_services", args)
	want := []map[string]string{{"name": "web.service", "state": "active"}}
	if err != nil || !reflect.DeepEqual(result, want) {
		t.Fatalf("list_services = %#v, %v", result, err)
	}
	f.checkCommands(t, fixtureShow)
	for _, tc := range []struct{ name, pin, message string }{{"unknown", "", "未知主机指纹"}, {"changed", "different", "指纹发生变化"}} {
		t.Run(tc.name, func(t *testing.T) {
			pins := map[string]string{}
			if tc.pin != "" {
				pins[f.address] = tc.pin
			}
			if err := f.a.save("hosts.json", pins); err != nil {
				t.Fatal(err)
			}
			_, err := MCPCall(t.Context(), f.a, "list_services", args)
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("fingerprint error = %v", err)
			}
			f.checkCommands(t)
			saved := map[string]string{}
			if err := f.a.load("hosts.json", &saved); err != nil || !reflect.DeepEqual(saved, pins) {
				t.Fatalf("saved pins = %v, %v", saved, err)
			}
		})
	}
}

func TestMCPCallLoopbackAdmission(t *testing.T) {
	f := newMCPSSHFixture(t)
	for _, tc := range []struct {
		name, tool, server string
		enabled            bool
	}{{"workspace disabled", "list_services", "fixture", false}, {"ungranted server", "list_services", "other", true}, {"read only", "restart_service", "fixture", true}, {"unknown tool", "exec", "fixture", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f.policy(t, tc.enabled, false)
			_, err := MCPCall(t.Context(), f.a, tc.tool, map[string]any{"server": tc.server, "target": "web.service"})
			if err == nil {
				t.Fatal("unexpected admission")
			}
			if f.connections.Load() != 0 {
				t.Fatal("SSH connection before admission")
			}
			f.checkCommands(t)
		})
	}
}

func TestMCPCallLoopbackRestart(t *testing.T) {
	f := newMCPSSHFixture(t)
	denied := errors.New("operator declined")
	for _, decision := range []string{"approve", "deny", "cancel", "revoke"} {
		t.Run(decision, func(t *testing.T) {
			f.policy(t, true, true)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			args := map[string]any{"server": f.server.ID, "target": "web.service"}
			calls := 0
			result, err := mcpCall(ctx, f.a, "restart_service", args, func(s Server, g MCPGrant, tool string, shown map[string]any) error {
				calls++
				f.checkCommands(t)
				if s.ID != f.server.ID || g.Service != "web.service" || !g.Write || tool != "restart_service" || !reflect.DeepEqual(args, shown) {
					t.Fatal("incorrect confirmation details")
				}
				switch decision {
				case "deny":
					return denied
				case "cancel":
					cancel()
				case "revoke":
					f.policy(t, false, false)
				}
				return nil
			})
			if calls != 1 {
				t.Fatalf("confirmation count = %d", calls)
			}
			switch decision {
			case "approve":
				if err != nil || result != true {
					t.Fatal(result, err)
				}
				f.checkCommands(t, fixtureShow, fixtureRestart)
				return
			case "deny":
				if !errors.Is(err, denied) {
					t.Fatal(err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case "revoke":
				if err == nil || !strings.Contains(err.Error(), "授权已变更") {
					t.Fatal(err)
				}
			}
			f.checkCommands(t)
		})
	}
}
