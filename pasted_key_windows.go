package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
)

const pastedKeyPrefix = "serverbox:dpapi:v1:"

var badPaste = errors.New("请粘贴完整的 OpenSSH 或 PEM 私钥，包含 BEGIN 和 END 行")

func keyEntropy(s Server) []byte {
	data, _ := json.Marshal([]any{"ServerBox/private-key/v1", s.ID, s.User, s.Host, s.Port})
	sum := sha256.Sum256(data)
	return sum[:]
}

func (a *App) ProtectKey(s Server, text string) (string, error) {
	if s.ID == "" || len(text) > 65536 {
		return "", badPaste
	}
	data := []byte(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")) + "\n")
	defer clear(data)
	block, rest := pem.Decode(data)
	if block == nil || len(rest) != 0 || !strings.HasPrefix(string(data), "-----BEGIN "+block.Type+"-----\n") || !strings.HasSuffix(block.Type, "PRIVATE KEY") {
		return "", badPaste
	}
	defer clear(block.Bytes)
	if _, err := privateAuth(data, ""); err != nil && err != keyLocked {
		return "", badPaste
	}
	cipher, err := dpapi(data, keyEntropy(s), true)
	if err != nil {
		return "", errors.New("Windows 无法加密私钥")
	}
	return pastedKeyPrefix + base64.StdEncoding.EncodeToString(cipher), nil
}

func unlockKey(s Server) ([]byte, error) {
	invalid := errors.New("无法解密私钥，请使用原 Windows 账户并核对地址、端口和用户名，或重新粘贴私钥")
	if len(s.Key) > 128<<10 {
		return nil, invalid
	}
	cipher, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s.Key, pastedKeyPrefix))
	if err != nil {
		return nil, invalid
	}
	plain, err := dpapi(cipher, keyEntropy(s), false)
	if err != nil {
		return nil, invalid
	}
	return plain, nil
}

func validateKeySource(s Server) error {
	if strings.HasPrefix(s.Key, pastedKeyPrefix) {
		plain, err := unlockKey(s)
		clear(plain)
		return err
	}
	if strings.ContainsAny(s.Key, "\r\n") || strings.Contains(s.Key, "PRIVATE KEY-----") {
		return badPaste
	}
	return nil
}
