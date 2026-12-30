package application

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/windows"
)

var productWorkspaceID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var productCredentialName = regexp.MustCompile(`^credential-[a-f0-9]{64}\.json$`)

// Reject every reparse point, including Windows junctions and non-symlink reparse tags.
func productSafeDirectory(dir string) error {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		name, err := windows.UTF16PtrFromString(current)
		if err != nil {
			return err
		}
		attrs, err := windows.GetFileAttributes(name)
		if err != nil {
			return err
		}
		if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return errors.New("配置路径包含软链、重解析点或非目录")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return nil
}
func productLock(path string) (func(), error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(handle, &info); err != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(handle)
		return nil, errors.New("实例锁路径不安全")
	}
	return func() { windows.CloseHandle(handle) }, nil
}

// OpenProductProfile owns a process slot and an exclusive profile until release is called.
func OpenProductProfile(root, workspace string) (string, func(), error) {
	if workspace != "" && !productWorkspaceID.MatchString(workspace) {
		return "", nil, errors.New("非法工作区 ID")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", nil, err
	}
	if err := productSafeDirectory(root); err != nil {
		return "", nil, err
	}
	dir := root
	if workspace != "" {
		dir = filepath.Join(root, "workspaces", workspace)
		if err := productSafeDirectory(dir); err != nil {
			return "", nil, err
		}
	}
	var slot func()
	for i := 0; i < 8; i++ {
		unlock, err := productLock(filepath.Join(root, fmt.Sprintf(".instance-%d.lock", i)))
		if err == nil {
			slot = unlock
			break
		}
	}
	if slot == nil {
		return "", nil, errors.New("最多允许 8 个 ServerBox 实例")
	}
	profile, err := productLock(filepath.Join(dir, ".profile.lock"))
	if err != nil {
		slot()
		return "", nil, errors.New("此工作区已打开或配置目录无法锁定")
	}
	return dir, func() { profile(); slot() }, nil
}
func productReadConfig(path string) ([]byte, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), path)
	defer file.Close()
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(handle, &info); err != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return nil, errors.New("配置文件不是安全的常规文件")
	}
	data, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 || !json.Valid(data) {
		return nil, errors.New("配置超出上限或 JSON 无效")
	}
	return data, nil
}
func productCopySnapshot(source, target string) error {
	if err := productSafeDirectory(source); err != nil {
		return err
	}
	if err := productSafeDirectory(target); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	allowed := map[string]bool{"servers.json": true, "hosts.json": true, "tunnels.json": true, "close-to-tray.json": true, "product-settings.json": true, "gateway.json": true}
	var total int
	for _, entry := range entries {
		name := entry.Name()
		if !allowed[name] && !productCredentialName.MatchString(name) {
			continue
		}
		data, err := productReadConfig(filepath.Join(source, name))
		if err != nil {
			return err
		}
		total += len(data)
		if total > 32<<20 {
			return errors.New("工作区配置快照超出上限")
		}
		if name == "servers.json" {
			var servers []Server
			if err = json.Unmarshal(data, &servers); err != nil {
				return err
			}
			for _, s := range servers {
				if strings.Contains(s.Key, "PRIVATE KEY-----") || strings.ContainsAny(s.Key, "\r\n") {
					return errors.New("服务器配置含明文私钥，请先转换为加密凭据")
				}
			}
			// Persist only the server schema; unknown legacy fields may contain plaintext secrets.
			data, err = json.Marshal(servers)
			if err != nil {
				return err
			}
		}
		if productCredentialName.MatchString(name) {
			var cipher []byte
			if err = json.Unmarshal(data, &cipher); err != nil || len(cipher) == 0 {
				return errors.New("凭据文件不是加密数据")
			}
		}
		file, err := os.OpenFile(filepath.Join(target, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	// Independent windows exit through the normal active-session confirmation by default.
	return os.WriteFile(filepath.Join(target, traySetting), []byte("false"), 0600)
}
func (a *Application) NewWorkspaceWindow() (ProductStatus, error) {
	p := a.product()
	p.Lock()
	defer p.Unlock()
	if err := productSafeDirectory(p.root); err != nil {
		return ProductStatus{}, err
	}
	available := false
	for i := 0; i < 8; i++ {
		unlock, err := productLock(filepath.Join(p.root, fmt.Sprintf(".instance-%d.lock", i)))
		if err == nil {
			unlock()
			available = true
			break
		}
	}
	if !available {
		return ProductStatus{}, errors.New("最多允许 8 个 ServerBox 实例")
	}
	base := filepath.Join(p.root, "workspaces")
	if err := os.MkdirAll(base, 0700); err != nil {
		return ProductStatus{}, err
	}
	if err := productSafeDirectory(base); err != nil {
		return ProductStatus{}, err
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return ProductStatus{}, err
	}
	id := hex.EncodeToString(idBytes)
	dir := filepath.Join(base, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return ProductStatus{}, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	a.files.Lock()
	err := productCopySnapshot(a.dir, dir)
	a.files.Unlock()
	if err != nil {
		return ProductStatus{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return ProductStatus{}, err
	}
	cmd := exec.Command(exe, "--workspace="+id)
	if err = cmd.Start(); err != nil {
		return ProductStatus{}, err
	}
	go cmd.Wait()
	ok = true
	return ProductStatus{Version: ProductVersion, Workspace: id, Independent: true, Development: ProductDevelopment(), DataDir: ProductDataDirName()}, nil
}
