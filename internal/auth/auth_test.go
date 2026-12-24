package auth

import (
	"bytes"
	"crypto/ed25519"
	"encoding/pem"
	"errors"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestAuthenticationStrategies(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ssh.MarshalPrivateKey(key, "test")
	if err != nil {
		t.Fatal(err)
	}
	locked, err := ssh.MarshalPrivateKeyWithPassphrase(key, "test", []byte("passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	plainData, lockedData := pem.EncodeToMemory(plain), pem.EncodeToMemory(locked)
	for _, tc := range []struct {
		name    string
		method  func() (ssh.AuthMethod, error)
		want    error
		message string
	}{
		{name: "missing testSecret", method: func() (ssh.AuthMethod, error) { return Password("") }, want: ErrNeedSecret},
		{name: "testSecret", method: func() (ssh.AuthMethod, error) { return Password("testSecret") }},
		{name: "plain key", method: func() (ssh.AuthMethod, error) { return PrivateKey(plainData, "") }},
		{name: "plain key ignores secret", method: func() (ssh.AuthMethod, error) { return PrivateKey(plainData, "unused") }},
		{name: "locked key", method: func() (ssh.AuthMethod, error) { return PrivateKey(lockedData, "") }, want: ErrKeyLocked},
		{name: "unlocked key", method: func() (ssh.AuthMethod, error) { return PrivateKey(lockedData, "passphrase") }},
		{name: "wrong passphrase", method: func() (ssh.AuthMethod, error) { return PrivateKey(lockedData, "wrong") }, message: "私钥口令错误或文件损坏"},
		{name: "invalid key", method: func() (ssh.AuthMethod, error) { return PrivateKey([]byte("invalid"), "") }, message: "ssh: no key found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			method, err := tc.method()
			if tc.want != nil || tc.message != "" {
				if method != nil || err == nil || (tc.want != nil && err != tc.want) || (tc.message != "" && err.Error() != tc.message) {
					t.Fatalf("method=%v error=%v", method, err)
				}
				return
			}
			if err != nil || method == nil {
				t.Fatalf("method=%v error=%v", method, err)
			}
			verifyMethod(t, method, signer)
		})
	}
}

func verifyMethod(t *testing.T, method ssh.AuthMethod, signer ssh.Signer) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, testSecret []byte) (*ssh.Permissions, error) {
			if string(testSecret) != "testSecret" {
				return nil, errors.New("unexpected testSecret")
			}
			return nil, nil
		},
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if !bytes.Equal(key.Marshal(), signer.PublicKey().Marshal()) {
				return nil, errors.New("unexpected key")
			}
			return nil, nil
		},
	}
	config.AddHostKey(signer)
	result := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, _, _, err = ssh.NewServerConn(conn, config)
		result <- err
	}()
	conn, err := net.DialTimeout("tcp", listener.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	client, _, _, err := ssh.NewClientConn(conn, listener.Addr().String(), &ssh.ClientConfig{
		User: "test", Auth: []ssh.AuthMethod{method}, HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
