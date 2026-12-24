package application

import (
	"bytes"
	"crypto/ed25519"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func checkSFTP(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func loopbackSFTP(t *testing.T, opts ...sftp.RequestServerOption) (*session, <-chan struct{}) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	checkSFTP(t, err)
	signer, err := ssh.NewSignerFromKey(key)
	checkSFTP(t, err)
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	checkSFTP(t, err)
	t.Cleanup(func() { ln.Close() })
	closed := make(chan struct{}, 32)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, channels, requests, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		handlers := sftp.InMemHandler()
		for channel := range channels {
			ch, reqs, err := channel.Accept()
			if err != nil {
				return
			}
			go func() {
				defer ch.Close()
				r := <-reqs
				var sub struct{ Name string }
				if r == nil || r.Type != "subsystem" || ssh.Unmarshal(r.Payload, &sub) != nil || sub.Name != "sftp" {
					return
				}
				r.Reply(true, nil)
				go ssh.DiscardRequests(reqs)
				server := sftp.NewRequestServer(ch, handlers, opts...)
				server.Serve()
				server.Close()
				closed <- struct{}{}
			}()
		}
	}()
	client, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{User: "test", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())})
	checkSFTP(t, err)
	t.Cleanup(func() { client.Close() })
	return &session{client: client}, closed
}

func TestSFTPLoopback(t *testing.T) {
	s, closed := loopbackSFTP(t)
	a := &Application{}
	a.sessions.Store("tab", s)
	waitClose := func() {
		t.Helper()
		select {
		case <-closed:
		case <-time.After(3 * time.Second):
			t.Fatal("SFTP channel leaked")
		}
	}
	c, err := sftp.NewClient(s.client)
	checkSFTP(t, err)
	checkSFTP(t, c.Mkdir("/docs"))
	checkSFTP(t, c.Symlink("/docs", "/link"))
	checkSFTP(t, c.Close())
	waitClose()
	entries, err := a.SFTPList("tab", "")
	checkSFTP(t, err)
	waitClose()
	if len(entries) != 2 || !entries[0].Dir || entries[0].Name != "docs" || !entries[1].Blocked {
		t.Fatal(entries)
	}
	for _, dir := range []string{"../docs", "docs/..", "/docs/", "//docs", "/docs/../docs", "/./docs", "/link", `docs\..`, "docs//x", "link", "link/sub"} {
		if _, err := a.SFTPList("tab", dir); err == nil {
			t.Fatalf("accepted %q", dir)
		}
		waitClose()
	}
	if _, err := a.SFTPList("missing", ""); err == nil {
		t.Fatal("missing session")
	}
	local := t.TempDir()
	src, dst := filepath.Join(local, "data"), filepath.Join(local, "copy")
	data := bytes.Repeat([]byte("测试\x00"), 50000)
	checkSFTP(t, os.WriteFile(src, data, 0600))
	transfer := func(upload bool, file string) error {
		t.Helper()
		var events []int64
		err := a.sftpTransfer("tab", s, "docs", "data", file, upload, func(done, total int64) {
			if total != int64(len(data)) || done > total {
				t.Errorf("invalid progress %d/%d", done, total)
			}
			events = append(events, done)
		})
		waitClose()
		if err == nil && (len(events) < 2 || events[0] != 0 || events[len(events)-1] != int64(len(data))) {
			t.Fatal(events)
		}
		return err
	}
	checkSFTP(t, transfer(true, src))
	entries, err = a.SFTPList("tab", "docs")
	checkSFTP(t, err)
	waitClose()
	if len(entries) != 1 || entries[0].Size != int64(len(data)) {
		t.Fatal(entries)
	}
	checkSFTP(t, os.WriteFile(src, []byte("changed"), 0600))
	if transfer(true, src) == nil {
		t.Fatal("overwrote remote")
	}
	checkSFTP(t, transfer(false, dst))
	got, err := os.ReadFile(dst)
	checkSFTP(t, err)
	if !bytes.Equal(got, data) {
		t.Fatal("round trip mismatch")
	}
	if transfer(false, src) == nil {
		t.Fatal("overwrote local")
	}
	got, err = os.ReadFile(src)
	checkSFTP(t, err)
	if string(got) != "changed" {
		t.Fatal("local content changed")
	}
	if err := a.sftpTransfer("tab", s, "", "link", filepath.Join(local, "link"), false, nil); err == nil {
		t.Fatal("followed link")
	}
	waitClose()
	for _, invalid := range []string{"../copy", local + "/../copy", `\\host\share\copy`} {
		if err := a.sftpTransfer("tab", s, "docs", "data", invalid, false, nil); err == nil || err.Error() != "文件名或本地路径不安全" {
			t.Fatalf("local path %q: %v", invalid, err)
		}
	}
	a.sessions.Delete("tab")
	if err := a.sftpTransfer("tab", s, "docs", "data", src, true, nil); err == nil {
		t.Fatal("stale session")
	}
}

func TestSFTPDirectoryOperations(t *testing.T) {
	s, _ := loopbackSFTP(t, sftp.WithStartDirectory("/home"))
	a := &Application{}
	a.sessions.Store("tab", s)
	c, err := sftp.NewClient(s.client)
	checkSFTP(t, err)
	defer c.Close()
	checkSFTP(t, c.Mkdir("/home"))
	checkSFTP(t, c.Symlink("/home", "/alias"))
	home, err := a.SFTPHome("tab")
	checkSFTP(t, err)
	if home != "/home" {
		t.Fatal(home)
	}
	checkSFTP(t, a.SFTPCreate("tab", "", "docs", true))
	checkSFTP(t, a.SFTPCreate("tab", "docs", "草稿", false))
	checkSFTP(t, a.SFTPRename("tab", "/home/docs", "草稿", "正文"))
	checkSFTP(t, a.SFTPCreate("tab", "/", "outside", false))
	for _, dir := range []string{"/", "/home", "docs", "/home/docs"} {
		_, err := a.SFTPList("tab", dir)
		checkSFTP(t, err)
	}
	for i, err := range []error{
		a.SFTPCreate("tab", "/", "outside", false),
		a.SFTPCreate("tab", "/", "../bad", true),
		a.SFTPCreate("tab", "/alias/docs", "bad", false),
		a.SFTPRename("tab", "/", "alias", "new"),
		a.SFTPRename("tab", "/", "outside", "home"),
		a.SFTPRename("tab", "/", "outside", "../bad"),
		a.SFTPDelete("tab", "/", "alias"),
		a.SFTPDelete("tab", "/", "home/docs"),
		a.SFTPDelete("tab", "/home", "docs"),
	} {
		if err == nil {
			t.Errorf("unsafe operation %d succeeded", i)
		}
	}
	items, err := a.SFTPList("tab", "docs")
	checkSFTP(t, err)
	if len(items) != 1 || items[0].Name != "正文" || items[0].Size != 0 || items[0].Blocked {
		t.Fatal(items)
	}
	checkSFTP(t, a.SFTPDelete("tab", "docs", "正文"))
	checkSFTP(t, a.SFTPDelete("tab", "/home", "docs"))
}

func TestSFTPNames(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../a", `..\a`, `C:\a`, "a:b", "/file", "x\x00y", "x\ny", "x.", "x ", "a/b"} {
		if safeSFTPName(name) {
			t.Errorf("accepted %q", name)
		}
	}
	if !safeSFTPName("中文 file.txt") {
		t.Fatal("valid name rejected")
	}
}

func TestSFTPPartialCleanup(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "partial")
	checkSFTP(t, err)
	err = copySFTP(file, bytes.NewReader([]byte("short")), 20, func(int64, int64) {}, func() error { return os.Remove(file.Name()) })
	if err == nil {
		t.Fatal("short copy succeeded")
	}
	if _, err = os.Stat(file.Name()); !os.IsNotExist(err) {
		t.Fatal("partial file retained")
	}
}
