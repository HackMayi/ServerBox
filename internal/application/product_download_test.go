package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProductDownloadOffline(t *testing.T) {
	data := productTestZIP(t, "ServerBox.exe", "ServerBox-setup.exe")
	name := "ServerBox-v1.8.1-windows-x64.zip"
	base := "https://github.com/HackMayi/ServerBox/releases/download/v1.8.1/"
	asset := productAsset{name, base + name, int64(len(data))}
	sum := productAsset{name + ".sha256", base + name + ".sha256", 100}
	for _, valid := range []bool{false, true} {
		t.Run(fmt.Sprint(valid), func(t *testing.T) {
			a := New(t.TempDir())
			hash := fmt.Sprintf("%x", sha256.Sum256(data))
			if !valid {
				hash = strings.Repeat("0", 64)
			}
			requests := 0
			client := &http.Client{Transport: productRoundTrip(func(r *http.Request) (*http.Response, error) {
				requests++
				body := data
				if r.URL.String() == sum.URL {
					body = []byte(hash + "  " + name + "\n")
				} else if r.URL.String() != asset.URL {
					t.Fatal("unexpected request", r.URL)
				}
				return &http.Response{StatusCode: 200, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
			})}
			result, err := a.downloadProductRelease(context.Background(), client, asset, sum)
			if !valid {
				if err == nil {
					t.Fatal("checksum mismatch accepted")
				}
				entries, _ := os.ReadDir(a.dir)
				if len(entries) != 0 {
					t.Fatal("unverified data persisted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if requests != 2 || result.ManualInstall || result.Installer == "" {
				t.Fatal(result)
			}
			setup, err := os.ReadFile(result.Installer)
			if err != nil || string(setup) != "MZtest" {
				t.Fatal(err)
			}
			file, err := verifiedInstaller(result.Archive, a.product().installerHash)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(result.Installer, []byte("tampered"), 0600); err == nil {
				t.Error("verified installer was writable")
			}
			file.Close()
			if err := os.WriteFile(result.Installer, []byte("tampered"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := verifiedInstaller(result.Archive, a.product().installerHash); err == nil {
				t.Fatal("modified installer accepted")
			}
			if filepath.Dir(result.Archive) != result.Directory {
				t.Fatal(result)
			}
		})
	}
}
func TestProductInternalDownloadOffline(t *testing.T) {
	channel, source := ProductChannel, ProductUpdateURL
	t.Cleanup(func() { ProductChannel, ProductUpdateURL = channel, source })
	ProductChannel, ProductUpdateURL = "internal", "https://updates.example.test/serverbox/latest.json"
	data := productTestZIP(t, "ServerBox.exe", "ServerBox-setup.exe")
	name := "ServerBox-v1.9.3-windows-x64.zip"
	base := "https://updates.example.test/serverbox/releases/1.9.3/"
	asset := productAsset{name, base + name, int64(len(data))}
	sum := productAsset{name + ".sha256", base + name + ".sha256", 100}
	client := &http.Client{Transport: productRoundTrip(func(r *http.Request) (*http.Response, error) {
		var body []byte
		switch r.URL.String() {
		case asset.URL:
			body = data
		case sum.URL:
			body = fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(data), name)
		default:
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	a := New(t.TempDir())
	result, err := a.downloadProductRelease(context.Background(), client, asset, sum)
	if err != nil || result.Installer == "" || result.ManualInstall {
		t.Fatal(result, err)
	}
	if _, err := os.Stat(result.Archive); err != nil {
		t.Fatal(err)
	}
}

func TestProductReadProgressReportsBytes(t *testing.T) {
	body := bytes.Repeat([]byte("a"), 70<<10)
	client := &http.Client{Transport: productRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	var reports [][2]int64
	data, err := productReadProgress(context.Background(), client, productLatest, productMaxPackage, func(received, total int64) {
		reports = append(reports, [2]int64{received, total})
	})
	if err != nil || len(data) != len(body) {
		t.Fatal(err, len(data))
	}
	if len(reports) < 2 || reports[0][1] != int64(len(body)) || reports[len(reports)-1][0] != int64(len(body)) {
		t.Fatal(reports)
	}
}
func TestProductActiveSSHBlocksUpdateAction(t *testing.T) {
	a := New(t.TempDir())
	if err := a.InstallProductUpdate(false); err == nil {
		t.Fatal("missing confirmation")
	}
	a.sessions.Store("fake-session", nil)
	if err := a.InstallProductUpdate(true); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatal(err)
	}
	if err := a.OpenUpdateDownload(); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatal(err)
	}
	a.CloseProductSSH()
	status, err := a.ProductSettings()
	if err != nil || status.ActiveSSH != 0 {
		t.Fatal(status, err)
	}
}
func TestProductPendingDownloadSurvivesRestart(t *testing.T) {
	data := productTestZIP(t, "ServerBox.exe", "ServerBox-setup.exe")
	name := "ServerBox-v1.9.10-windows-x64.zip"
	base := "https://github.com/HackMayi/ServerBox/releases/download/v1.9.10/"
	asset := productAsset{name, base + name, int64(len(data))}
	sum := productAsset{name + ".sha256", base + name + ".sha256", 100}
	client := &http.Client{Transport: productRoundTrip(func(r *http.Request) (*http.Response, error) {
		body := data
		if r.URL.String() == sum.URL {
			body = []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name))
		} else if r.URL.String() != asset.URL {
			t.Fatal("unexpected request", r.URL)
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	dir := t.TempDir()
	a := New(dir)
	release := productRelease{Tag: "v1.9.10", Assets: []productAsset{asset, sum}}
	a.product().release = &release
	result, err := a.downloadProductRelease(context.Background(), client, asset, sum)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "product-pending.json")); err != nil {
		t.Fatal(err)
	}
	b := New(dir)
	status, err := b.ProductSettings()
	if err != nil || status.Pending == nil || status.Pending.Version != "1.9.10" || status.Pending.Archive != result.Archive {
		t.Fatal(status, err)
	}
	if b.product().download != result.Archive || b.product().release == nil {
		t.Fatal("pending download was not restored")
	}
	if err = os.WriteFile(result.Installer, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	c := New(dir)
	status, err = c.ProductSettings()
	if err != nil || status.Pending != nil {
		t.Fatal("tampered installer restored", status, err)
	}
}
