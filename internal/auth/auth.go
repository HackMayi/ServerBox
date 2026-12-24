package auth

import (
	"errors"

	"golang.org/x/crypto/ssh"
)

var (
	ErrNeedSecret = errors.New("NEED_SECRET")
	ErrKeyLocked  = errors.New("KEY_LOCKED")
)

func Password(secret string) (ssh.AuthMethod, error) {
	if secret == "" {
		return nil, ErrNeedSecret
	}
	return ssh.Password(secret), nil
}

func PrivateKey(data []byte, secret string) (ssh.AuthMethod, error) {
	signer, err := ssh.ParsePrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		if secret == "" {
			return nil, ErrKeyLocked
		}
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(secret))
		if err != nil {
			return nil, errors.New("私钥口令错误或文件损坏")
		}
	}
	if err != nil {
		return nil, err
	}
	return ssh.PublicKeys(signer), nil
}
