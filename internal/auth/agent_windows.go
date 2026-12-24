package auth

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Agent connects only to a local agent; forwarding the agent to a server is never enabled.
func Agent() (ssh.AuthMethod, func(), error) {
	endpoint := os.Getenv("SSH_AUTH_SOCK")
	if endpoint == "" {
		endpoint = `\\.\pipe\openssh-ssh-agent`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var conn net.Conn
	var err error
	if strings.HasPrefix(strings.ToLower(endpoint), `\\.\pipe\`) {
		conn, err = winio.DialPipeContext(ctx, endpoint)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "unix", endpoint)
	}
	if err != nil {
		return nil, func() {}, errors.New("无法连接本机 SSH Agent，请启动 Agent 并载入密钥")
	}
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	signers, err := agent.NewClient(conn).Signers()
	if err != nil || len(signers) == 0 {
		conn.Close()
		return nil, func() {}, errors.New("SSH Agent 没有可用密钥")
	}
	return ssh.PublicKeys(signers...), func() { conn.Close() }, nil
}
