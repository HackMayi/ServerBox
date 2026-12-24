package application

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestBackupEncryptedMigration(t *testing.T) {
	src := &Application{dir: t.TempDir()}
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(private, "fixture", []byte(fakePassword))
	if err != nil {
		t.Fatal(err)
	}
	text := pem.EncodeToMemory(block)
	path := filepath.Join(src.dir, "fixture-key")
	if err = os.WriteFile(path, text, 0600); err != nil {
		t.Fatal(err)
	}
	servers := []Server{
		{ID: "jump", Name: "jump", Host: "jump.example", User: "u", Port: 22},
		{ID: "paste", Name: "paste", Host: "paste.example", User: "u", Port: 22, AuthMode: "key", JumpID: "jump"},
		{ID: "file", Name: "file", Host: "key.example", User: "u", Port: 22, Key: path},
		{ID: "skip", Name: "skip", Host: "skip.example", User: "u", Port: 22, Key: filepath.Join(src.dir, "not-selected")},
	}
	servers[1].Key, err = src.ProtectKey(servers[1], string(text))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range servers {
		if err := src.saveCredential(s, fakePassword); err != nil {
			t.Fatal(err)
		}
	}
	const pass = " temporary migration phrase "
	data, err := src.migrationExport(BackupResult{servers, []string{"whoami"}}, []string{path}, pass)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{fakePassword, "PRIVATE KEY", pass, "jump.example", "whoami", pastedKeyPrefix} {
		if bytes.Contains(data, []byte(marker)) {
			t.Fatal("plaintext export")
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"merge", "replace"} {
		t.Run(mode, func(t *testing.T) {
			dst := &Application{dir: t.TempDir()}
			local := servers[0]
			local.ID = "existing"
			if err := dst.Save([]Server{local}); err != nil {
				t.Fatal(err)
			}
			if err := dst.saveCredential(local, "local-only"); err != nil {
				t.Fatal(err)
			}
			preview, err := dst.migrationPrepare("fixture.sbx", data, pass, nil)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(preview)
			if err != nil || preview.ExistingServers != 1 || bytes.Contains(encoded, []byte(fakePassword)) || bytes.Contains(encoded, []byte(pastedKeyPrefix)) || bytes.Contains(encoded, []byte("PRIVATE KEY")) {
				t.Fatal("unsafe preview", err)
			}
			for _, entry := range preview.Data.Servers {
				if entry.KeyPath != "" {
					t.Fatal("path in preview")
				}
			}
			files, _ := filepath.Glob(filepath.Join(dst.dir, "credential-*.json"))
			if len(files) != 1 {
				t.Fatal("preview wrote credentials")
			}
			preview.Data.Servers[0].Host = "edited.example"
			out, err := dst.BackupRestore(preview.Token, mode, nil)
			if err != nil {
				t.Fatal(err)
			}
			list, err := dst.Servers()
			if err != nil || !slices.Equal(list, out.Servers) || len(list) != 4 || !slices.Equal(out.Commands, []string{"whoami"}) || list[1].JumpID != list[0].ID || list[3].Key != "" || list[0].Host != local.Host {
				t.Fatal("unexpected restore", err)
			}
			for i, s := range list {
				if s.ID == servers[i].ID {
					t.Fatal("reused source ID")
				}
				want := fakePassword
				if i == 0 && mode == "merge" {
					want = "local-only"
					if s != local {
						t.Fatal("overwrote local")
					}
				}
				if i == 3 {
					want = ""
				}
				got, err := dst.savedCredential(s)
				if err != nil || got != want {
					t.Fatalf("credential %d: %v", i, err)
				}
				if i == 1 || i == 2 {
					plain, err := unlockKey(s)
					if err != nil || !bytes.Equal(plain, text) || s.Key == servers[i].Key {
						t.Fatal("key binding", err)
					}
				}
			}
			files, _ = filepath.Glob(filepath.Join(dst.dir, "credential-*.json"))
			wantCount := 4
			if mode == "merge" {
				wantCount = 3
			}
			if len(files) != wantCount {
				t.Fatal("unexpected credential count", len(files))
			}
			if _, err = dst.BackupRestore(preview.Token, mode, nil); err == nil {
				t.Fatal("replay")
			}
		})
	}
}

func TestBackupEncryptedGuards(t *testing.T) {
	const pass = "fixture phrase"
	plain := []byte("fixture")
	one, err := migrationSeal(plain, pass)
	if err != nil {
		t.Fatal(err)
	}
	two, err := migrationSeal(plain, pass)
	if err != nil || bytes.Equal(one, two) {
		t.Fatal("missing randomness", err)
	}
	if _, err = migrationOpen(one, "incorrect"); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
	for _, i := range []int{0, len(migrationMagic), len(one) - 1} {
		bad := slices.Clone(one)
		bad[i] ^= 1
		if _, err = migrationOpen(bad, pass); err == nil {
			t.Fatal("tamper accepted", i)
		}
	}
	if _, err = migrationSeal(plain, "  "); err == nil {
		t.Fatal("blank passphrase")
	}
	for _, p := range []string{`\\host\share\id`, `C:\id:stream`, `relative`, `\\?\C:\id`} {
		if migrationKeyPath(p) != "" {
			t.Fatal("unsafe path")
		}
	}
	path := filepath.Join(t.TempDir(), "invalid")
	if err = os.WriteFile(path, []byte(strings.Repeat("a", migrationFieldLimit+1)), 0600); err != nil {
		t.Fatal(err)
	}
	a := &Application{dir: t.TempDir()}
	if _, err := a.migrationExport(BackupResult{}, []string{path}, pass); err == nil {
		t.Fatal("unmatched selection silently ignored")
	}
	if key, err := migrationKey(Server{Key: path}, nil); err != nil || len(key) > 0 {
		t.Fatal("implicit key read")
	}
	if _, err := migrationKey(Server{Key: path}, []string{path}); err == nil {
		t.Fatal("oversized key")
	}
}

func TestBackupEncryptedRollback(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	if err := os.Mkdir(filepath.Join(a.dir, "servers.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := a.backupCommit([]Server{{ID: "fresh"}}, map[string]backupProtected{"1": {id: "fresh", credential: []byte("fixture")}}); err == nil {
		t.Fatal("expected save failure")
	}
	files, err := filepath.Glob(filepath.Join(a.dir, "credential-*.json"))
	if err != nil || len(files) != 0 {
		t.Fatal("orphan credential", err)
	}
}
