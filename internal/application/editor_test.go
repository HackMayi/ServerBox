package application

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

func TestEditorLoopback(t *testing.T) {
	s, _ := loopbackSFTP(t)
	a := &Application{}
	a.sessions.Store("tab", s)
	c, err := sftp.NewClient(s.client)
	checkSFTP(t, err)
	defer c.Close()
	checkSFTP(t, c.Mkdir("/etc"))
	const name = "/etc/demo.conf"
	write := func(text string) {
		t.Helper()
		f, e := c.Create(name)
		checkSFTP(t, e)
		_, e = f.Write([]byte(text))
		checkSFTP(t, e)
		checkSFTP(t, f.Close())
	}
	open := func(file string) EditorDocument {
		t.Helper()
		d, e := a.EditorOpen("tab", file)
		checkSFTP(t, e)
		return d
	}
	const original = "\ufeff配置=a\r\n"
	write(original)
	checkSFTP(t, c.Symlink(name, "/etc/link"))
	checkSFTP(t, c.Symlink("/etc", "/alias"))
	for _, file := range []string{"etc/demo.conf", "/etc/../etc/demo.conf", "/etc//demo.conf", "/etc", "/alias/demo.conf", "/etc/link"} {
		if _, e := a.EditorOpen("tab", file); e == nil {
			t.Fatalf("accepted %s", file)
		}
	}
	d := open(name)
	if d.Text != original || d.Version == "" {
		t.Fatal(d)
	}
	for _, text := range []string{"a\x00b", "\xff", "a\r\nb\n", "a\rb", strings.Repeat("x", editorLimit+1)} {
		if _, e := a.EditorSave("tab", name, text, d.Version); e == nil {
			t.Fatal("invalid save")
		}
		write(text)
		if _, e := a.EditorOpen("tab", name); e == nil {
			t.Fatal("invalid open")
		}
	}
	write(original)
	d = open(name)
	write("\ufeff配置=b\r\n")
	if _, e := a.EditorSave("tab", name, "overwrite", d.Version); !errors.Is(e, editorConflict) {
		t.Fatal(e)
	}
	d = open(name)
	if d.Text != "\ufeff配置=b\r\n" {
		t.Fatal(d)
	}
	type outcome struct {
		doc EditorDocument
		err error
	}
	results := make(chan outcome, 2)
	for _, text := range []string{"one\n", "two\n"} {
		go func(value string) {
			saved, e := a.EditorSave("tab", name, value, d.Version)
			results <- outcome{saved, e}
		}(text)
	}
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	checkSFTP(t, first.err)
	if !errors.Is(second.err, editorConflict) {
		t.Fatal(second.err)
	}
	if open(first.doc.Backup).Text != d.Text || open(name).Version != first.doc.Version {
		t.Fatal(first.doc)
	}
	for _, file := range []string{name, first.doc.Backup} {
		info, e := c.Stat(file)
		checkSFTP(t, e)
		if info.Mode().Perm() != 0644 {
			t.Fatal(info.Mode())
		}
	}
	saved, e := a.EditorSave("tab", name, "", first.doc.Version)
	checkSFTP(t, e)
	if open(name).Text != "" || open(saved.Backup).Text != first.doc.Text || saved.Backup == first.doc.Backup {
		t.Fatal(saved)
	}
	// The in-memory server ignores chmod. A mode mismatch must abort and clean up.
	if e = editorStage(c, s, "/etc/rejected", "secret", editorAttrs{Mode: 0600}); e == nil {
		t.Fatal("ignored chmod")
	}
	if _, e = c.Stat("/etc/rejected"); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	entries, e := c.ReadDir("/etc")
	checkSFTP(t, e)
	if len(entries) != 4 {
		t.Fatal(entries)
	}
}
