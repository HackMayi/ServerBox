package application

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

// Keep the verified file locked against writes and replacement through CreateProcess.
func verifiedInstaller(archive string, expected [32]byte) (*os.File, error) {
	if archive == "" || expected == sha256.Sum256(nil) {
		return nil, errors.New("请先下载含安装器的更新包")
	}
	dir := filepath.Dir(archive)
	if err := productSafeDirectory(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "ServerBox-setup.exe")
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(handle), path)
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(handle, &info) != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		f.Close()
		return nil, errors.New("更新安装器路径无效")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, productMaxPackage+1))
	if err != nil || n > productMaxPackage || [32]byte(hash.Sum(nil)) != expected {
		f.Close()
		return nil, errors.New("安装器校验失败，请重新下载")
	}
	return f, nil
}

func otherWorkspaceOpen(root string) bool {
	occupied := 0
	for i := 0; i < 8; i++ {
		release, err := productLock(filepath.Join(root, fmt.Sprintf(".instance-%d.lock", i)))
		if err != nil {
			occupied++
		} else {
			release()
		}
	}
	return occupied > 1
}

func (a *Application) InstallProductUpdate(confirmed bool) error {
	if !confirmed {
		return errors.New("请确认安装并重启")
	}
	status, err := a.ProductSettings()
	if err != nil {
		return err
	}
	if status.Independent || status.ActiveSSH > 0 {
		return errors.New("请断开 SSH 并在主工作区安装更新")
	}
	a.restoreProductPending()
	p := a.product()
	p.Lock()
	defer p.Unlock()
	if p.busy || p.release == nil || !productNewer(p.release.Tag, ProductVersion) || filepath.Base(p.download) != "ServerBox-v"+strings.TrimPrefix(p.release.Tag, "v")+"-windows-x64.zip" {
		return errors.New("请重新检查并下载更新")
	}
	if otherWorkspaceOpen(p.root) {
		return errors.New("请先退出其他 ServerBox 工作区，包括托盘中的窗口")
	}
	file, err := verifiedInstaller(p.download, p.installerHash)
	if err != nil {
		return err
	}
	defer file.Close()
	cmd := exec.Command(file.Name(), "/SILENT", "/NORESTART", fmt.Sprintf("/SERVERBOXPID=%d", os.Getpid()))
	cmd.Dir = filepath.Dir(file.Name())
	if err = cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	p.busy = true
	a.tray.exit.Store(true)
	go runtime.Quit(a.ctx)
	return nil
}
