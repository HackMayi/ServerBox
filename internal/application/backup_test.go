package application

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBackupSelection(t *testing.T) {
	list := []Server{
		{ID: "jump", Name: "跳板"},
		{ID: "target", JumpID: "jump"},
		{ID: "other"},
	}
	out, err := backupSelection(list, []string{"target", "target"})
	if err != nil || !slices.Equal(out, list[:2]) {
		t.Fatalf("selection: %v, %v", out, err)
	}
	if _, err := backupSelection(list, []string{"missing"}); err == nil {
		t.Fatal("missing server accepted")
	}
	out, err = backupSelection(list, nil)
	if err != nil || len(out) != 0 {
		t.Fatal("empty selection must not export all servers")
	}
	list[0].JumpID = "target"
	if out, err = backupSelection(list, []string{"target"}); err != nil || len(out) != 2 {
		t.Fatal("cycle traversal did not terminate")
	}
}

func backupFixture(t *testing.T) (*Application, BackupResult, BackupDocument) {
	t.Helper()
	a := &Application{dir: t.TempDir()}
	old := BackupResult{[]Server{{ID: "old", Name: "本地", Host: "db.example", User: "root", Port: 22, Key: `C:\private\id`, Group: "生产", Favorite: true}}, []string{"pwd"}}
	if err := a.Save(old.Servers); err != nil {
		t.Fatal(err)
	}
	data, err := backupEncode(old)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"ID"`) || strings.Contains(string(data), `"Key"`) {
		t.Fatal("leaked local fields")
	}
	d, err := backupDecode(data)
	if err != nil {
		t.Fatal(err)
	}
	if d.Servers[0].KeyPath != old.Servers[0].Key || !d.Servers[0].Favorite || d.Servers[0].Group != "生产" {
		t.Fatal(d)
	}
	return a, old, d
}
func TestBackupStrict(t *testing.T) {
	_, old, _ := backupFixture(t)
	b, _ := backupEncode(old)
	s := string(b)
	for _, pair := range [][2]string{{`"Version": 1`, `"Version": 2`}, {`"Name"`, `"name"`}, {`"Name"`, `"ID":"old","Name"`}, {`"Name"`, `"Key":"bad","Name"`}, {`"Format"`, `"hosts":{},"Format"`}, {`"Format"`, `"Password":"bad","Format"`}, {`"Group"`, `"Group":"x","Group"`}, {`true`, `null`}, {`"Port": 22`, `"Port": 65536`}, {`db.example`, `file:///C:/secret`}, {`pwd`, `a\nb`}, {`pwd`, `-----BEGIN OPENSSH PRIVATE KEY-----`}, {`pwd`, `\ud800`}, {`"Commands"`, `"commands"`}} {
		bad := strings.Replace(s, pair[0], pair[1], 1)
		if _, err := backupDecode([]byte(bad)); err == nil {
			t.Errorf("accepted %v", pair)
		}
	}
	for _, bad := range []string{s + "{}", s + "\xff", strings.Repeat(" ", backupLimit) + s, `null`, `{}`} {
		if _, err := backupDecode([]byte(bad)); err == nil {
			t.Error("invalid input accepted")
		}
	}
}
func TestBackupMergeHistory(t *testing.T) {
	a, old, d := backupFixture(t)
	d.Servers[0].Host = "DB.EXAMPLE"
	d.Servers[0].Name = "改名"
	extra := d.Servers[0]
	extra.Host = "new.example"
	extra.KeyPath = `C:\Users\someone\.ssh\id_rsa`
	d.Servers = append(d.Servers, extra, extra)
	d.Commands = []string{"pwd", "echo demo", "echo demo"}
	for _, n := range []string{"hosts.json", "credential-test.json"} {
		if err := os.WriteFile(filepath.Join(a.dir, n), []byte("unchanged"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := a.backupPrepare("demo", d, old.Commands)
	if err != nil {
		t.Fatal(err)
	}
	if p.DuplicateCommands != 1 || p.ExistingCommands != 1 || p.DuplicateServers != 1 || p.ExistingServers != 1 {
		t.Fatal(p)
	}
	out, err := a.BackupRestore(p.Token, "merge", old.Commands)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Servers) != 2 || out.Servers[0] != old.Servers[0] || out.Servers[1].Key != "" || out.Servers[1].ID == "old" || out.Servers[1].ID == "" || !slices.Equal(out.Commands, []string{"pwd", "echo demo"}) {
		t.Fatal(out)
	}
	if _, err = a.BackupRestore(p.Token, "merge", old.Commands); err == nil {
		t.Fatal("replay")
	}
	h, err := a.BackupHistory()
	if err != nil || len(h) != 1 {
		t.Fatal(h, err)
	}
	p, err = a.BackupOpen(h[0], out.Commands)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := a.BackupRestore(p.Token, "replace", out.Commands)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Servers) != 1 || restored.Servers[0].Key != "" || restored.Servers[0].ID == "old" || restored.Servers[0].Name != "本地" || !slices.Equal(restored.Commands, old.Commands) {
		t.Fatal(restored)
	}
	h, err = a.BackupHistory()
	if err != nil || len(h) != 2 {
		t.Fatal(h, err)
	}
	for _, n := range []string{"hosts.json", "credential-test.json"} {
		data, err := os.ReadFile(filepath.Join(a.dir, n))
		if err != nil || string(data) != "unchanged" {
			t.Fatal(n, err)
		}
	}
}
func TestBackupGuards(t *testing.T) {
	a, old, d := backupFixture(t)
	if _, err := a.BackupOpen(`..\servers.json`, nil); err == nil {
		t.Fatal("traversal")
	}
	if err := backupWrite(filepath.Join(a.dir, "servers.json"), nil); err == nil {
		t.Fatal("overwrite")
	}
	p, err := a.backupPrepare("demo", d, old.Commands)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"replace", "invalid"} {
		if _, err = a.BackupRestore(p.Token, mode, nil); err == nil {
			t.Fatal(mode)
		}
	}
	if err = a.Save([]Server{}); err != nil {
		t.Fatal(err)
	}
	if _, err = a.BackupRestore(p.Token, "replace", old.Commands); err == nil {
		t.Fatal("stale preview")
	}
	if err = a.Save(old.Servers); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(a.backupDir(), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.BackupRestore(p.Token, "replace", old.Commands); err == nil {
		t.Fatal("snapshot failure ignored")
	}
	current, err := a.Servers()
	if err != nil || !slices.Equal(current, old.Servers) {
		t.Fatal(current, err)
	}
}
