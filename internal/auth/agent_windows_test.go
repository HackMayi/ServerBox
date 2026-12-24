package auth

import (
	"crypto/ed25519"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/crypto/ssh/agent"
)

func TestAgentNamedPipe(t *testing.T) {
	endpoint := fmt.Sprintf(`\\.\pipe\serverbox-agent-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	listener, err := winio.ListenPipe(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ring := agent.NewKeyring()
	_, key, _ := ed25519.GenerateKey(nil)
	if err := ring.Add(agent.AddedKey{PrivateKey: key}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); agent.ServeAgent(ring, c) }()
		}
	}()
	t.Setenv("SSH_AUTH_SOCK", endpoint)
	method, closeAgent, err := Agent()
	if err != nil || method == nil {
		t.Fatal(err)
	}
	closeAgent()
	ring.RemoveAll()
	if _, closeAgent, err = Agent(); err == nil {
		closeAgent()
		t.Fatal("empty agent accepted")
	}
	t.Setenv("SSH_AUTH_SOCK", endpoint+"-missing")
	if _, closeAgent, err = Agent(); err == nil {
		closeAgent()
		t.Fatal("missing agent accepted")
	}
}
