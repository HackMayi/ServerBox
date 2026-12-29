package application

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const productLatest = "https://api.github.com/repos/HackMayi/ServerBox/releases/latest"
const productMaxPackage = 256 << 20

var productVersionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

type productAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}
type productRelease struct {
	Channel    string         `json:"channel,omitempty"`
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []productAsset `json:"assets"`
}
type ProductUpdate struct {
	Version       string `json:"version"`
	Available     bool   `json:"available"`
	Asset         string `json:"asset"`
	Size          int64  `json:"size"`
	ManualInstall bool   `json:"manualInstall"`
}
type ProductDownload struct {
	Directory     string `json:"directory"`
	Archive       string `json:"archive"`
	Installer     string `json:"installer"`
	ManualInstall bool   `json:"manualInstall"`
}

func productURL(raw string) error {
	if _, err := productUpdateSource(); err != nil {
		return err
	}
	if ProductChannel == "internal" {
		return productInternalURL(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || strings.ContainsAny(raw, "\\\r\n") {
		return errors.New("更新地址必须使用官方 HTTPS 主机")
	}
	switch u.Host {
	case "api.github.com":
		if u.Path != "/repos/HackMayi/ServerBox/releases/latest" || u.RawQuery != "" {
			return errors.New("非法发布 API 路径")
		}
	case "github.com":
		if !strings.HasPrefix(u.Path, "/HackMayi/ServerBox/releases/download/") || u.RawQuery != "" {
			return errors.New("非法发布资产路径")
		}
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
	default:
		return errors.New("更新主机不在官方允许列表")
	}
	return nil
}
func productClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("重定向过多")
		}
		return productURL(req.URL.String())
	}}
}
func productRead(ctx context.Context, client *http.Client, raw string, limit int64) ([]byte, error) {
	return productReadProgress(ctx, client, raw, limit, nil)
}
func productReadProgress(ctx context.Context, client *http.Client, raw string, limit int64, report func(received, total int64)) ([]byte, error) {
	if err := productURL(raw); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ServerBox/"+ProductVersion)
	req.Header.Set("Accept", "application/octet-stream")
	source, _ := productUpdateSource()
	if raw == source {
		req.Header.Set("Cache-Control", "no-cache")
		if ProductChannel == "internal" {
			req.Header.Set("Accept", "application/json")
		}
	}
	if raw == productLatest {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法访问当前渠道更新服务")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return nil, errors.New("更新响应状态或大小不合法")
	}
	var data []byte
	buf := make([]byte, 32<<10)
	var received int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			received += int64(n)
			if received > limit {
				return nil, errors.New("更新响应超过大小上限")
			}
			data = append(data, buf[:n]...)
			if report != nil {
				report(received, resp.ContentLength)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	return data, nil
}
func (a *Application) emitProductDownload(phase string, received, total int64) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, "product:download", map[string]any{"phase": phase, "received": received, "total": total})
}
func productNewer(remote, current string) bool {
	a := productVersionPattern.FindStringSubmatch(remote)
	b := productVersionPattern.FindStringSubmatch(current)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}
func productAssets(r productRelease) (productAsset, productAsset, error) {
	if (ProductChannel == "internal" && r.Channel != "internal") || (r.Channel != "" && r.Channel != ProductChannel) {
		return productAsset{}, productAsset{}, errors.New("发布信息与当前更新渠道不匹配")
	}
	if _, err := productUpdateSource(); err != nil {
		return productAsset{}, productAsset{}, err
	}
	if !productVersionPattern.MatchString(r.Tag) || r.Draft || r.Prerelease {
		return productAsset{}, productAsset{}, errors.New("仅支持稳定语义版本发布")
	}
	name := "ServerBox-v" + strings.TrimPrefix(r.Tag, "v") + "-windows-x64.zip"
	var archive, sum productAsset
	for _, asset := range r.Assets {
		if asset.Name != name && asset.Name != name+".sha256" {
			continue
		}
		expected, err := productAssetURL(r.Tag, asset.Name)
		if err != nil || asset.URL != expected || asset.Size <= 0 {
			return archive, sum, errors.New("发布资产地址或大小不合法")
		}
		if asset.Name == name {
			if archive.Name != "" || asset.Size > productMaxPackage {
				return archive, sum, errors.New("ZIP 重复或过大")
			}
			archive = asset
		} else {
			if sum.Name != "" || asset.Size > 4096 {
				return archive, sum, errors.New("校验文件重复或过大")
			}
			sum = asset
		}
	}
	if archive.Name == "" || sum.Name == "" {
		return archive, sum, errors.New("发布缺少 ZIP 或 SHA256 资产")
	}
	return archive, sum, nil
}
func (a *Application) CheckProductUpdate() (ProductUpdate, error) {
	return a.checkProductUpdate(context.Background())
}
func (a *Application) checkProductUpdate(ctx context.Context) (ProductUpdate, error) {
	p := a.product()
	p.Lock()
	if p.busy {
		p.Unlock()
		return ProductUpdate{}, errors.New("更新操作正在进行")
	}
	p.busy = true
	p.release = nil
	p.Unlock()
	defer func() { p.Lock(); p.busy = false; p.Unlock() }()
	source, err := productUpdateSource()
	if err != nil {
		return ProductUpdate{}, err
	}
	data, err := productRead(ctx, productClient(), source, 1<<20)
	if err != nil {
		return ProductUpdate{}, err
	}
	var release productRelease
	if err = json.Unmarshal(data, &release); err != nil {
		return ProductUpdate{}, errors.New("无法解析发布信息")
	}
	asset, _, err := productAssets(release)
	if err != nil {
		return ProductUpdate{}, err
	}
	p.Lock()
	p.release = &release
	if p.download != "" && filepath.Base(p.download) != productArchiveName(release.Tag) {
		p.download = ""
	}
	p.Unlock()
	a.restoreProductPending()
	return ProductUpdate{strings.TrimPrefix(release.Tag, "v"), productNewer(release.Tag, ProductVersion), asset.Name, asset.Size, true}, nil
}
func productChecksum(data []byte, name string) (string, error) {
	fields := strings.Fields(string(data))
	if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
		return "", errors.New("SHA256 文件格式不合法")
	}
	hash, err := hex.DecodeString(fields[0])
	if err != nil || len(hash) != 32 {
		return "", errors.New("SHA256 值不合法")
	}
	return strings.ToLower(fields[0]), nil
}
func productValidateZIP(data []byte) ([]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("ZIP 无效")
	}
	if len(reader.File) < 1 || len(reader.File) > 2 {
		return nil, errors.New("ZIP 内容不符合发布格式")
	}
	var setup []byte
	seen := map[string]bool{}
	for _, file := range reader.File {
		if (file.Name != "ServerBox.exe" && file.Name != "ServerBox-setup.exe") || seen[file.Name] || !file.Mode().IsRegular() || file.UncompressedSize64 > productMaxPackage {
			return nil, errors.New("ZIP 包含非法路径、重复项或超大文件")
		}
		seen[file.Name] = true
		f, e := file.Open()
		if e != nil {
			return nil, e
		}
		content, e := io.ReadAll(io.LimitReader(f, productMaxPackage+1))
		closeErr := f.Close()
		if e != nil || closeErr != nil || len(content) > productMaxPackage || len(content) < 2 || string(content[:2]) != "MZ" {
			return nil, errors.New("ZIP 文件内容或 CRC 校验失败")
		}
		if file.Name == "ServerBox-setup.exe" {
			setup = content
		}
	}
	if !seen["ServerBox.exe"] {
		return nil, errors.New("ZIP 缺少主程序")
	}
	return setup, nil
}
func (a *Application) DownloadProductUpdate(confirmed bool) (ProductDownload, error) {
	if !confirmed {
		return ProductDownload{}, errors.New("下载需要用户明确确认")
	}
	p := a.product()
	p.Lock()
	if p.busy || p.release == nil {
		p.Unlock()
		return ProductDownload{}, errors.New("请先检查更新，或等待当前操作结束")
	}
	release := *p.release
	p.busy = true
	p.Unlock()
	defer func() { p.Lock(); p.busy = false; p.Unlock() }()
	if !productNewer(release.Tag, ProductVersion) {
		return ProductDownload{}, errors.New("没有更高版本可下载")
	}
	asset, sum, err := productAssets(release)
	if err != nil {
		return ProductDownload{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return a.downloadProductRelease(ctx, productClient(), asset, sum)
}

func (a *Application) downloadProductRelease(ctx context.Context, client *http.Client, asset, sum productAsset) (ProductDownload, error) {
	p := a.product()
	a.emitProductDownload("checksum", 0, sum.Size)
	checksum, err := productRead(ctx, client, sum.URL, 4096)
	if err != nil {
		return ProductDownload{}, err
	}
	expected, err := productChecksum(checksum, asset.Name)
	if err != nil {
		return ProductDownload{}, err
	}
	a.emitProductDownload("download", 0, asset.Size)
	var lastReport time.Time
	var lastReceived int64
	data, err := productReadProgress(ctx, client, asset.URL, productMaxPackage, func(received, total int64) {
		if total <= 0 {
			total = asset.Size
		}
		now := time.Now()
		if received < total && now.Sub(lastReport) < 80*time.Millisecond && received-lastReceived < 256<<10 {
			return
		}
		lastReport, lastReceived = now, received
		a.emitProductDownload("download", received, total)
	})
	if err != nil {
		return ProductDownload{}, err
	}
	a.emitProductDownload("verify", int64(len(data)), asset.Size)
	actual := sha256.Sum256(data)
	if int64(len(data)) != asset.Size || fmt.Sprintf("%x", actual) != expected {
		return ProductDownload{}, errors.New("下载大小或 SHA256 校验失败")
	}
	setup, err := productValidateZIP(data)
	if err != nil {
		return ProductDownload{}, err
	}
	if err = os.MkdirAll(a.dir, 0700); err != nil {
		return ProductDownload{}, err
	}
	if err = productSafeDirectory(a.dir); err != nil {
		return ProductDownload{}, err
	}
	dir, err := os.MkdirTemp(a.dir, "update-")
	if err != nil {
		return ProductDownload{}, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	archive := filepath.Join(dir, asset.Name)
	if err = os.WriteFile(archive, data, 0600); err != nil {
		return ProductDownload{}, err
	}
	installer := ""
	if len(setup) > 0 {
		installer = filepath.Join(dir, "ServerBox-setup.exe")
		if err = os.WriteFile(installer, setup, 0600); err != nil {
			return ProductDownload{}, err
		}
	}
	hash := sha256.Sum256(setup)
	p.Lock()
	p.download = archive
	p.installerHash = hash
	release := p.release
	p.Unlock()
	result := ProductDownload{dir, archive, installer, installer == "" || p.workspace != ""}
	if release != nil {
		if err = a.saveProductPending(*release, result, hash); err != nil {
			return ProductDownload{}, err
		}
	}
	ok = true
	return result, nil
}
