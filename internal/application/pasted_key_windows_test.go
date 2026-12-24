package application

import (
	"bytes"
	"crypto/ed25519"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPastedKey(t *testing.T) {
	a, s := localSSH(t, nil, nil)
	s.Name, s.Group = "回环", "测试"
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "demo")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(pem.EncodeToMemory(block)), "\n", "\r\n")
	s.Key = text
	if a.Save([]Server{s}) == nil {
		t.Fatal("saved plain key")
	}
	s.Key, err = a.ProtectKey(s, strings.TrimSpace(text))
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Save([]Server{s}); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(a.dir, "servers.json"))
	if err != nil || bytes.Contains(disk, []byte("PRIVATE KEY")) {
		t.Fatal("plaintext key")
	}
	list, err := a.Servers()
	if err != nil || len(list) != 1 {
		t.Fatal(err)
	}
	if err = a.Open("", list[0], "", false); err != nil {
		t.Fatal(err)
	}
	export, err := backupEncode(BackupResult{Servers: list})
	if err != nil || bytes.Contains(export, []byte(pastedKeyPrefix)) {
		t.Fatal("backup", err)
	}
	changed := s
	changed.Host += "x"
	if _, err = authentication(changed, ""); err == nil {
		t.Fatal("wrong binding")
	}
	block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "demo", []byte(fakePassword))
	if err != nil {
		t.Fatal(err)
	}
	s.Key, err = a.ProtectKey(s, string(pem.EncodeToMemory(block)))
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Open("", s, "", false); err != keyLocked {
		t.Fatal(err)
	}
	if err = a.Open("", s, fakePassword, true); err != nil {
		t.Fatal(err)
	}
	if err = a.Open("", s, "", false); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "ssh-ed25519 invalid", text + text, strings.Repeat("x", 65537)} {
		if _, err = a.ProtectKey(s, v); err == nil {
			t.Fatal("invalid paste accepted")
		}
	}
}
