package gateway

import (
	"crypto/rand"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type Config struct {
	DataDir    string
	HTTPSAddr  string
	SSHAddr    string
	Name       string
	Host       string
	AdminToken string
	Channel    string
}

type Server struct {
	cfg      Config
	store    *Store
	hostKey  ssh.Signer
	tlsCert  tls.Certificate
	tlsFP    string
	httpLn   net.Listener
	sshLn    net.Listener
	httpSrv  *http.Server
	sessions sync.Map
}

func New(cfg Config) (*Server, error) {
	if cfg.DataDir == "" {
		return nil, errors.New("data dir required")
	}
	if cfg.HTTPSAddr == "" {
		cfg.HTTPSAddr = ":8443"
	}
	if cfg.SSHAddr == "" {
		cfg.SSHAddr = ":2222"
	}
	store, err := OpenStore(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	hostKey, err := loadOrCreateHostKey(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	cert, fp, err := loadOrCreateTLS(cfg.DataDir, cfg.Host)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, store: store, hostKey: hostKey, tlsCert: cert, tlsFP: fp}
	tokenPath := filepath.Join(cfg.DataDir, "admin.token")
	if cfg.AdminToken == "" {
		if data, err := os.ReadFile(tokenPath); err == nil {
			cfg.AdminToken = string(data)
		}
	}
	if err := store.Update(func(state *State) error {
		if cfg.Name != "" {
			state.Name = cfg.Name
		}
		if cfg.AdminToken == "" {
			cfg.AdminToken = rand.Text() + rand.Text()
		}
		if state.AdminTokenHash == "" {
			state.AdminTokenHash = hashToken(cfg.AdminToken)
		} else if state.AdminTokenHash != hashToken(cfg.AdminToken) {
			return errors.New("管理员令牌与已有网关数据不匹配")
		}
		s.cfg.AdminToken = cfg.AdminToken
		return nil
	}); err != nil {
		return nil, err
	}
	_ = os.WriteFile(tokenPath, []byte(s.cfg.AdminToken), 0600)
	return s, nil
}

func (s *Server) AdminToken() string     { return s.cfg.AdminToken }
func (s *Server) TLSFingerprint() string { return s.tlsFP }
func (s *Server) SSHFingerprint() string { return ssh.FingerprintSHA256(s.hostKey.PublicKey()) }

func (s *Server) Start() error {
	sshLn, err := net.Listen("tcp", s.cfg.SSHAddr)
	if err != nil {
		return err
	}
	s.sshLn = sshLn
	httpLn, err := tls.Listen("tcp", s.cfg.HTTPSAddr, &tls.Config{Certificates: []tls.Certificate{s.tlsCert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		sshLn.Close()
		return err
	}
	s.httpLn = httpLn
	s.cfg.SSHAddr = sshLn.Addr().String()
	s.cfg.HTTPSAddr = httpLn.Addr().String()
	s.httpSrv = &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	go s.acceptSSH(sshLn)
	go s.httpSrv.Serve(httpLn)
	return nil
}

func (s *Server) HTTPSAddr() string { return s.cfg.HTTPSAddr }
func (s *Server) SSHAddr() string   { return s.cfg.SSHAddr }

func (s *Server) ListenAndServe() error {
	if err := s.Start(); err != nil {
		return err
	}
	select {}
}

func (s *Server) acceptSSH(ln net.Listener) {
	cfg := &ssh.ServerConfig{PublicKeyCallback: s.authDevice}
	cfg.AddHostKey(s.hostKey)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go s.handleSSH(conn, cfg)
	}
}

func (s *Server) Close() error {
	if s.httpSrv != nil {
		_ = s.httpSrv.Close()
	}
	if s.httpLn != nil {
		_ = s.httpLn.Close()
	}
	if s.sshLn != nil {
		_ = s.sshLn.Close()
	}
	return nil
}
