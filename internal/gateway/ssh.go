package gateway

import (
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type liveSession struct {
	id       string
	memberID string
	deviceID string
	serverID string
	client   net.Conn
	target   *ssh.Client
	started  time.Time
}

type SessionInfo struct {
	ID       string `json:"id"`
	MemberID string `json:"memberId"`
	DeviceID string `json:"deviceId"`
	ServerID string `json:"serverId"`
	Started  string `json:"started"`
}

func loadOrCreateHostKey(dir string) (ssh.Signer, error) {
	path := filepath.Join(dir, "ssh_host_ed25519")
	if data, err := os.ReadFile(path); err == nil {
		return ssh.ParsePrivateKey(data)
	}
	return generateHostKey(path)
}

func generateHostKey(path string) (ssh.Signer, error) {
	_, key, err := generateEd25519()
	if err != nil {
		return nil, err
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(key)
}

func (s *Server) serveSSH() error {
	ln, err := net.Listen("tcp", s.cfg.SSHAddr)
	if err != nil {
		return err
	}
	s.sshLn = ln
	s.acceptSSH(ln)
	return nil
}

func (s *Server) authDevice(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	authorized := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	var member Member
	var device Device
	err := s.store.View(func(state State) error {
		d, ok := findDeviceByKey(state, authorized)
		if !ok {
			return errors.New("unknown device")
		}
		m, ok := findMember(state, d.MemberID)
		if !ok || m.Disabled {
			return errors.New("member disabled")
		}
		device, member = d, m
		return nil
	})
	if err != nil {
		return nil, err
	}
	serverID := strings.TrimPrefix(conn.User(), "sbx:")
	if serverID == conn.User() || serverID == "" || !allowed(member, serverID) {
		return nil, errors.New("server not granted")
	}
	return &ssh.Permissions{Extensions: map[string]string{
		"member": member.ID,
		"device": device.ID,
		"server": serverID,
	}}, nil
}

func (s *Server) handleSSH(conn net.Conn, cfg *ssh.ServerConfig) {
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	scc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})
	memberID := scc.Permissions.Extensions["member"]
	deviceID := scc.Permissions.Extensions["device"]
	serverID := scc.Permissions.Extensions["server"]
	target, err := s.dialTarget(serverID)
	if err != nil {
		scc.Close()
		return
	}
	live := &liveSession{id: randID(), memberID: memberID, deviceID: deviceID, serverID: serverID, client: conn, target: target, started: time.Now()}
	s.sessions.Store(live.id, live)
	defer func() {
		s.sessions.Delete(live.id)
		target.Close()
		scc.Close()
	}()
	go ssh.DiscardRequests(reqs)
	for incoming := range chans {
		if !s.memberActive(memberID, serverID) {
			incoming.Reject(ssh.Prohibited, "disabled")
			return
		}
		switch incoming.ChannelType() {
		case "session":
			go s.proxySession(incoming, target)
		case "direct-tcpip":
			go s.proxyDirect(incoming, target)
		default:
			incoming.Reject(ssh.UnknownChannelType, "unsupported")
		}
	}
}

func (s *Server) memberActive(memberID, serverID string) bool {
	ok := false
	_ = s.store.View(func(state State) error {
		m, found := findMember(state, memberID)
		ok = found && allowed(m, serverID)
		return nil
	})
	return ok
}

func (s *Server) dialTarget(id string) (*ssh.Client, error) {
	var target Target
	err := s.store.View(func(state State) error {
		t, ok := findTarget(state, id)
		if !ok {
			return errors.New("target missing")
		}
		target = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey([]byte(target.PrivateKey))
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User: target.User,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if target.Fingerprint == "" || ssh.FingerprintSHA256(key) == target.Fingerprint {
				return nil
			}
			return fmt.Errorf("host key mismatch")
		},
		Timeout: 10 * time.Second,
	}
	return ssh.Dial("tcp", net.JoinHostPort(target.Host, fmt.Sprintf("%d", target.Port)), cfg)
}

func (s *Server) proxySession(incoming ssh.NewChannel, target *ssh.Client) {
	clientCh, clientReqs, err := incoming.Accept()
	if err != nil {
		return
	}
	defer clientCh.Close()
	targetCh, targetReqs, err := target.OpenChannel("session", nil)
	if err != nil {
		return
	}
	defer targetCh.Close()
	targetDone := make(chan struct{})
	go proxyRequests(clientReqs, targetCh)
	go func() {
		proxyRequests(targetReqs, clientCh)
		close(targetDone)
	}()
	proxyCopyHalf(clientCh, targetCh)
	<-targetDone
}

func (s *Server) proxyDirect(incoming ssh.NewChannel, target *ssh.Client) {
	var payload struct {
		DestAddr   string
		DestPort   uint32
		OriginAddr string
		OriginPort uint32
	}
	if ssh.Unmarshal(incoming.ExtraData(), &payload) != nil {
		incoming.Reject(ssh.ConnectionFailed, "bad payload")
		return
	}
	remote, err := target.Dial("tcp", net.JoinHostPort(payload.DestAddr, fmt.Sprintf("%d", payload.DestPort)))
	if err != nil {
		incoming.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	clientCh, reqs, err := incoming.Accept()
	if err != nil {
		remote.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	defer clientCh.Close()
	defer remote.Close()
	proxyCopy(clientCh, remote)
}

func proxyRequests(in <-chan *ssh.Request, dest interface {
	SendRequest(string, bool, []byte) (bool, error)
}) {
	for req := range in {
		ok, err := dest.SendRequest(req.Type, req.WantReply, req.Payload)
		if req.WantReply {
			_ = req.Reply(err == nil && ok, nil)
		}
	}
}

func proxyCopy(a, b io.ReadWriteCloser) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); io.Copy(a, b); a.Close() }()
	go func() { defer wg.Done(); io.Copy(b, a); b.Close() }()
	wg.Wait()
}

func proxyCopyHalf(a, b ssh.Channel) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); io.Copy(a, b); _ = a.CloseWrite() }()
	go func() { defer wg.Done(); io.Copy(b, a); _ = b.CloseWrite() }()
	wg.Wait()
}

func (s *Server) Sessions() []SessionInfo {
	out := []SessionInfo{}
	s.sessions.Range(func(_, v any) bool {
		live := v.(*liveSession)
		out = append(out, SessionInfo{ID: live.id, MemberID: live.memberID, DeviceID: live.deviceID, ServerID: live.serverID, Started: live.started.UTC().Format(time.RFC3339)})
		return true
	})
	return out
}

func (s *Server) KickMember(memberID string) int {
	n := 0
	s.sessions.Range(func(_, v any) bool {
		live := v.(*liveSession)
		if live.memberID == memberID {
			live.client.Close()
			live.target.Close()
			n++
		}
		return true
	})
	return n
}
