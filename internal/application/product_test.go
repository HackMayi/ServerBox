package application

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustProductURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

type productRoundTrip func(*http.Request) (*http.Response, error)

func (f productRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestProductURLAndBounds(t *testing.T) {
	for _, raw := range []string{"http://github.com/HackMayi/ServerBox/releases/download/v1.8.1/a.zip", "https://github.com.evil.test/x", "https://github.com:443/HackMayi/ServerBox/releases/download/v1/a", "https://user@github.com/HackMayi/ServerBox/releases/download/v1/a", "https://api.github.com/repos/evil/ServerBox/releases/latest", "https://github.com/evil/ServerBox/releases/download/v1/a"} {
		if productURL(raw) == nil {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{productLatest, "https://github.com/HackMayi/ServerBox/releases/download/v1.8.1/a.zip", "https://release-assets.githubusercontent.com/github-production-release-asset/a?token=1"} {
		if err := productURL(raw); err != nil {
			t.Fatal(err)
		}
	}
	client := &http.Client{Transport: productRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader("12345"))}, nil
	})}
	if _, err := productRead(context.Background(), client, productLatest, 4); err == nil {
		t.Fatal("unbounded response")
	}
	if err := productClient().CheckRedirect(&http.Request{URL: mustProductURL(t, "https://evil.test/")}, nil); err == nil {
		t.Fatal("redirect escaped allowlist")
	}
}
func TestProductInternalChannel(t *testing.T) {
	channel, source := ProductChannel, ProductUpdateURL
	t.Cleanup(func() { ProductChannel, ProductUpdateURL = channel, source })
	ProductChannel, ProductUpdateURL = "internal", "https://updates.example.test:8443/serverbox/latest.json"
	base := "https://updates.example.test:8443/serverbox/releases/1.9.3/"
	name := "ServerBox-v1.9.3-windows-x64.zip"
	r := productRelease{Channel: "internal", Tag: "v1.9.3", Assets: []productAsset{{name, base + name, 12}, {name + ".sha256", base + name + ".sha256", 100}}}
	if _, _, err := productAssets(r); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{ProductUpdateURL, base + name} {
		if err := productURL(raw); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{productLatest, "http://updates.example.test:8443/serverbox/latest.json", "https://updates.example.test/serverbox/latest.json", base + "../other/file", base + name + "?x=1", "https://updates.example.test:8443/other/releases/1.9.3/file"} {
		if productURL(raw) == nil {
			t.Fatalf("accepted foreign URL %s", raw)
		}
		if productClient().CheckRedirect(&http.Request{URL: mustProductURL(t, raw)}, nil) == nil {
			t.Fatalf("accepted redirect %s", raw)
		}
	}
	r.Channel = "github"
	if _, _, err := productAssets(r); err == nil {
		t.Fatal("accepted other channel")
	}
	r.Channel = "internal"
	r.Assets[0].URL = "https://github.com/HackMayi/ServerBox/releases/download/v1.9.3/" + name
	if _, _, err := productAssets(r); err == nil {
		t.Fatal("accepted GitHub asset in internal channel")
	}
	for _, invalid := range []string{"", "http://updates.example.test/latest.json", "https://updates.example.test/../latest.json", "https://user@updates.example.test/latest.json", "https://updates.example.test/latest.json?token=1"} {
		ProductUpdateURL = invalid
		if _, err := productUpdateSource(); err == nil {
			t.Fatalf("accepted source %s", invalid)
		}
	}
	ProductChannel, ProductUpdateURL = "github", "https://updates.example.test/latest.json"
	if _, err := productUpdateSource(); err == nil {
		t.Fatal("GitHub source overridden")
	}
	ProductChannel = "unknown"
	if _, err := productUpdateSource(); err == nil {
		t.Fatal("unknown channel accepted")
	}
}

func TestProductVersionsAndAssets(t *testing.T) {
	for _, pair := range [][2]string{{"v1.8.1", "1.8.0"}, {"2.0.0", "1.99.99"}} {
		if !productNewer(pair[0], pair[1]) {
			t.Fatal(pair)
		}
	}
	for _, v := range []string{"v1.8.0", "v1.7.99", "v1.8.1-rc1", "../../x", "01.9.0"} {
		if productNewer(v, "1.8.0") {
			t.Fatal(v)
		}
	}
	r := productRelease{Tag: "v1.8.1"}
	name := "ServerBox-v1.8.1-windows-x64.zip"
	base := "https://github.com/HackMayi/ServerBox/releases/download/v1.8.1/"
	r.Assets = []productAsset{{name, base + name, 12}, {name + ".sha256", base + name + ".sha256", 100}}
	if _, _, err := productAssets(r); err != nil {
		t.Fatal(err)
	}
	r.Assets[0].URL = "https://github.com/evil/release"
	if _, _, err := productAssets(r); err == nil {
		t.Fatal("wrong repo")
	}
	sum := strings.Repeat("ab", 32)
	if got, err := productChecksum([]byte(sum+"  "+name+"\n"), name); err != nil || got != sum {
		t.Fatal(got, err)
	}
	if _, err := productChecksum([]byte(sum+"  other.zip"), name); err == nil {
		t.Fatal("wrong checksum filename")
	}
}
func productTestZIP(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, name := range names {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("MZtest"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestProductZIP(t *testing.T) {
	setup, err := productValidateZIP(productTestZIP(t, "ServerBox.exe", "ServerBox-setup.exe"))
	if err != nil || string(setup) != "MZtest" {
		t.Fatal(err)
	}
	for _, names := range [][]string{{"../ServerBox.exe"}, {"ServerBox.exe", "ServerBox.exe"}, {"ServerBox-setup.exe"}, {"ServerBox.exe", "evil.exe"}} {
		if _, err := productValidateZIP(productTestZIP(t, names...)); err == nil {
			t.Fatal(names)
		}
	}
}
func TestProductSnapshotPreservesEncryptedBinding(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	a := New(source)
	s := Server{ID: "original-id", Host: "localhost", User: "same-user", Port: 22}
	if err := a.Save([]Server{s}); err != nil {
		t.Fatal(err)
	}
	if err := a.RememberLogin(s, "test-only-secret"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetProductSettings(ProductPreferences{AutoCheckUpdates: false}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(source, "secret.pem"), []byte("NEVER COPY"), 0600)
	if err := productCopySnapshot(source, target); err != nil {
		t.Fatal(err)
	}
	b := New(target)
	list, err := b.Servers()
	if err != nil || len(list) != 1 || list[0].ID != s.ID {
		t.Fatal(list, err)
	}
	secret, err := b.savedCredential(list[0])
	if err != nil || secret != "test-only-secret" {
		t.Fatal("DPAPI binding changed", err)
	}
	if _, err := os.Stat(filepath.Join(target, "secret.pem")); !os.IsNotExist(err) {
		t.Fatal("plaintext key copied")
	}
	if b.CloseToTray() {
		t.Fatal("workspace defaults to tray")
	}
	status, err := b.ProductSettings()
	if err != nil || status.Preferences.AutoCheckUpdates {
		t.Fatal(status, err)
	}
	list[0].Name = "child"
	if err := b.Save(list); err != nil {
		t.Fatal(err)
	}
	original, _ := a.Servers()
	if original[0].Name == "child" {
		t.Fatal("profiles share config")
	}
}
func TestProductProfileLocksAndIDs(t *testing.T) {
	root := t.TempDir()
	_, release, err := OpenProductProfile(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if otherWorkspaceOpen(root) {
		t.Fatal("main workspace blocked itself")
	}
	if _, unlock, err := OpenProductProfile(root, ""); err == nil {
		unlock()
		t.Fatal("profile opened twice")
	}
	for _, id := range []string{"../escape", "..\\escape", "C:\\evil", "", strings.Repeat("a", 31)} {
		if id == "" {
			continue
		}
		if _, unlock, err := OpenProductProfile(root, id); err == nil {
			unlock()
			t.Fatal(id)
		}
	}
	var slots []func()
	defer func() {
		for _, close := range slots {
			close()
		}
	}()
	for i := 1; i < 8; i++ {
		unlock, err := productLock(filepath.Join(root, ".instance-"+string(rune('0'+i))+".lock"))
		if err != nil {
			t.Fatal(err)
		}
		slots = append(slots, unlock)
	}
	if !otherWorkspaceOpen(root) {
		t.Fatal("update allowed with other workspaces open")
	}
	id := strings.Repeat("b", 32)
	os.MkdirAll(filepath.Join(root, "workspaces", id), 0700)
	if _, unlock, err := OpenProductProfile(root, id); err == nil {
		unlock()
		t.Fatal("instance limit ignored")
	}
}
func TestProductSnapshotRejectsPlaintextAndLinks(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	data, _ := json.Marshal([]Server{{ID: "x", Key: "-----BEGIN PRIVATE KEY-----\nplain"}})
	os.WriteFile(filepath.Join(source, "servers.json"), data, 0600)
	if err := productCopySnapshot(source, target); err == nil {
		t.Fatal("plaintext accepted")
	}
	os.Remove(filepath.Join(source, "servers.json"))
	outside := filepath.Join(t.TempDir(), "outside.json")
	os.WriteFile(outside, []byte("[]"), 0600)
	if err := os.Symlink(outside, filepath.Join(source, "servers.json")); err != nil {
		t.Skip("Windows symlink privilege unavailable")
	}
	if err := productCopySnapshot(source, target); err == nil {
		t.Fatal("symlink accepted")
	}
}
func TestProductDownloadRequiresConfirmation(t *testing.T) {
	a := New(t.TempDir())
	if _, err := a.DownloadProductUpdate(false); err == nil {
		t.Fatal("unconfirmed download")
	}
	if err := a.OpenUpdateDownload(); err == nil {
		t.Fatal("opened missing download")
	}
}
