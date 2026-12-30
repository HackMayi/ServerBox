package gateway

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"

	"golang.org/x/crypto/ssh"
)

func generateEd25519() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

func newTargetKey() (privatePEM, publicAuthorized string, err error) {
	_, key, err := generateEd25519()
	if err != nil {
		return "", "", err
	}
	block, err := ssh.MarshalPrivateKey(key, "serverbox-gateway")
	if err != nil {
		return "", "", err
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return "", "", err
	}
	return string(pem.EncodeToMemory(block)), string(ssh.MarshalAuthorizedKey(signer.PublicKey())), nil
}

func randID() string { return rand.Text() }
