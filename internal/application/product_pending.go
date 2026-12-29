package application

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const productPendingName = "product-pending.json"

type ProductPending struct {
	Version       string `json:"version"`
	Directory     string `json:"directory"`
	Archive       string `json:"archive"`
	Installer     string `json:"installer"`
	ManualInstall bool   `json:"manualInstall"`
}

type productPendingRecord struct {
	Release       productRelease `json:"release"`
	Archive       string         `json:"archive"`
	InstallerHash string         `json:"installerHash"`
	ManualInstall bool           `json:"manualInstall"`
}

func productArchiveName(tag string) string {
	return "ServerBox-v" + strings.TrimPrefix(tag, "v") + "-windows-x64.zip"
}

func productFileHash(path string) ([32]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return [32]byte{}, err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, productMaxPackage+1))
	if err != nil || n > productMaxPackage {
		return [32]byte{}, errors.New("更新文件校验失败")
	}
	var sum [32]byte
	copy(sum[:], hash.Sum(nil))
	return sum, nil
}

func (a *Application) pendingArchivePath(rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", errors.New("更新包路径无效")
	}
	archive := filepath.Join(a.dir, rel)
	absDir, err := filepath.Abs(a.dir)
	if err != nil {
		return "", err
	}
	absArchive, err := filepath.Abs(archive)
	if err != nil {
		return "", err
	}
	relToRoot, err := filepath.Rel(absDir, absArchive)
	if err != nil || strings.HasPrefix(relToRoot, "..") {
		return "", errors.New("更新包路径无效")
	}
	if !strings.HasPrefix(filepath.Base(filepath.Dir(absArchive)), "update-") {
		return "", errors.New("更新包路径无效")
	}
	return absArchive, nil
}

func (a *Application) saveProductPending(release productRelease, download ProductDownload, hash [32]byte) error {
	rel, err := filepath.Rel(a.dir, download.Archive)
	if err != nil {
		return err
	}
	if _, err = a.pendingArchivePath(rel); err != nil {
		return err
	}
	a.files.Lock()
	defer a.files.Unlock()
	return a.save(productPendingName, productPendingRecord{
		Release:       release,
		Archive:       rel,
		InstallerHash: hex.EncodeToString(hash[:]),
		ManualInstall: download.ManualInstall,
	})
}

func (a *Application) clearProductPending() {
	a.files.Lock()
	defer a.files.Unlock()
	_ = os.Remove(filepath.Join(a.dir, productPendingName))
}

func (a *Application) pendingFromMemory() *ProductPending {
	p := a.product()
	p.Lock()
	defer p.Unlock()
	if p.release == nil || p.download == "" || !productNewer(p.release.Tag, ProductVersion) {
		return nil
	}
	if filepath.Base(p.download) != productArchiveName(p.release.Tag) {
		return nil
	}
	installer := ""
	if _, err := os.Stat(filepath.Join(filepath.Dir(p.download), "ServerBox-setup.exe")); err == nil {
		installer = filepath.Join(filepath.Dir(p.download), "ServerBox-setup.exe")
	}
	return &ProductPending{
		Version:       strings.TrimPrefix(p.release.Tag, "v"),
		Directory:     filepath.Dir(p.download),
		Archive:       p.download,
		Installer:     installer,
		ManualInstall: installer == "" || p.workspace != "",
	}
}

func (a *Application) restoreProductPending() *ProductPending {
	if pending := a.pendingFromMemory(); pending != nil {
		return pending
	}
	var record productPendingRecord
	a.files.Lock()
	err := a.load(productPendingName, &record)
	a.files.Unlock()
	if err != nil || record.Archive == "" || record.Release.Tag == "" {
		return nil
	}
	if !productNewer(record.Release.Tag, ProductVersion) {
		a.clearProductPending()
		return nil
	}
	p := a.product()
	p.Lock()
	current := p.release
	p.Unlock()
	if current != nil && current.Tag != record.Release.Tag {
		return nil
	}
	if _, _, err = productAssets(record.Release); err != nil {
		a.clearProductPending()
		return nil
	}
	archive, err := a.pendingArchivePath(record.Archive)
	if err != nil || filepath.Base(archive) != productArchiveName(record.Release.Tag) {
		a.clearProductPending()
		return nil
	}
	if err = productSafeDirectory(filepath.Dir(archive)); err != nil {
		a.clearProductPending()
		return nil
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		a.clearProductPending()
		return nil
	}
	setup, err := productValidateZIP(data)
	if err != nil {
		a.clearProductPending()
		return nil
	}
	hashBytes, err := hex.DecodeString(record.InstallerHash)
	if err != nil || len(hashBytes) != 32 {
		a.clearProductPending()
		return nil
	}
	var hash [32]byte
	copy(hash[:], hashBytes)
	if sha256.Sum256(setup) != hash {
		a.clearProductPending()
		return nil
	}
	installer := ""
	if len(setup) > 0 {
		installer = filepath.Join(filepath.Dir(archive), "ServerBox-setup.exe")
		actual, hashErr := productFileHash(installer)
		if hashErr != nil || actual != hash {
			a.clearProductPending()
			return nil
		}
	}
	p.Lock()
	release := record.Release
	p.release = &release
	p.download = archive
	p.installerHash = hash
	p.Unlock()
	return &ProductPending{
		Version:       strings.TrimPrefix(record.Release.Tag, "v"),
		Directory:     filepath.Dir(archive),
		Archive:       archive,
		Installer:     installer,
		ManualInstall: record.ManualInstall || installer == "",
	}
}
