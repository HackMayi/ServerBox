package application

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/argon2"
	"golang.org/x/sys/windows"
)

const (
	migrationMagic      = "ServerBox\x00\x01"
	migrationSalt       = 16
	migrationLimit      = 32 << 20
	migrationFieldLimit = 64 << 10
)

var migrationFilters = []runtime.FileFilter{{DisplayName: "ServerBox 加密备份 (*.sbx)", Pattern: "*.sbx"}}
var errMigration = errors.New("加密备份格式无效或超出限制")

// Only locally protected material survives preview. Ref identifies the first
// imported row for an endpoint, including when a jump target was deduplicated.
type backupProtected struct {
	id, key    string
	credential []byte
}

func migrationPassword(passphrase string) error {
	if strings.TrimSpace(passphrase) == "" || len(passphrase) > 1024 {
		return errors.New("备份密码不能为空或超过 1024 字节")
	}
	return nil
}

// v1 fixes the Argon2id cost. No file-controlled allocation parameters.
func migrationCipher(passphrase string, salt []byte) (cipher.AEAD, error) {
	pass := []byte(passphrase)
	defer clear(pass)
	key := argon2.IDKey(pass, salt, 3, 64*1024, 4, 32)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func migrationSeal(plain []byte, passphrase string) ([]byte, error) {
	if err := migrationPassword(passphrase); err != nil {
		return nil, err
	}
	header := make([]byte, len(migrationMagic)+migrationSalt)
	copy(header, migrationMagic)
	salt := header[len(migrationMagic):]
	rand.Read(salt)
	gcm, err := migrationCipher(passphrase, salt)
	if err != nil {
		return nil, err
	}
	if len(plain) > migrationLimit-len(header)-gcm.Overhead() {
		return nil, errMigration
	}
	return append(header, gcm.Seal(nil, nil, plain, header)...), nil
}

func migrationOpen(data []byte, passphrase string) ([]byte, error) {
	if err := migrationPassword(passphrase); err != nil {
		return nil, err
	}
	const n = len(migrationMagic) + migrationSalt
	if len(data) < n+12+16 || len(data) > migrationLimit || !bytes.HasPrefix(data, []byte(migrationMagic)) {
		return nil, errMigration
	}
	gcm, err := migrationCipher(passphrase, data[len(migrationMagic):n])
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nil, data[n:], data[:n])
	if err != nil {
		return nil, errors.New("备份密码错误或文件已损坏")
	}
	return plain, nil
}

func migrationRead(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errMigration
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		return nil, errMigration
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		clear(data)
		return nil, errMigration
	}
	return data, nil
}

func migrationKeyPath(path string) string {
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || strings.Contains(path[2:], ":") {
		return ""
	}
	return filepath.Clean(path)
}

func migrationKey(s Server, selected []string) ([]byte, error) {
	if strings.HasPrefix(s.Key, pastedKeyPrefix) {
		return unlockKey(s)
	}
	if len(selected) == 0 || s.Key == "" {
		return nil, nil
	}
	want := migrationKeyPath(s.Key)
	for _, path := range selected {
		// Never open the path from the server record, even after matching.
		if want == "" || !strings.EqualFold(want, migrationKeyPath(path)) {
			continue
		}
		root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
		if err != nil {
			return nil, errMigration
		}
		switch windows.GetDriveType(root) {
		case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK:
		default:
			return nil, errors.New("请选择本机私钥文件")
		}
		data, err := migrationRead(path, migrationFieldLimit)
		if err != nil || len(data) == 0 {
			return nil, errors.New("无法读取所选私钥，请选择不超过 64 KiB 的普通文件")
		}
		return data, nil
	}
	return nil, nil
}

// Payload is the existing strict JSON document followed by one pair of
// length-prefixed key and login secret fields per server, in document order.
func migrationAppend(buf *bytes.Buffer, field []byte, limit int) error {
	if len(field) > limit || buf.Len()+4+len(field) > migrationLimit {
		return errMigration
	}
	buf.Write(binary.BigEndian.AppendUint32(nil, uint32(len(field))))
	buf.Write(field)
	return nil
}

func (a *Application) migrationExport(state BackupResult, selected []string, passphrase string) ([]byte, error) {
	if err := migrationPassword(passphrase); err != nil {
		return nil, err
	}
	for _, path := range selected {
		chosen := migrationKeyPath(path)
		if chosen == "" || !filepath.IsAbs(path) || !slices.ContainsFunc(state.Servers, func(s Server) bool {
			return authMode(s) == "key" && strings.EqualFold(chosen, migrationKeyPath(s.Key))
		}) {
			return nil, errors.New("所选私钥与服务器配置路径不匹配，请重新选择")
		}
	}
	metadata := BackupResult{Servers: slices.Clone(state.Servers), Commands: state.Commands}
	for i, s := range state.Servers {
		metadata.Servers[i].AuthMode = authMode(s)
		metadata.Servers[i].Key = ""
	}
	doc, err := backupEncode(metadata)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	defer func() { clear(buf.Bytes()) }()
	if err = migrationAppend(&buf, doc, backupLimit); err != nil {
		return nil, err
	}
	for i, s := range state.Servers {
		if err := a.migrationAppendServer(&buf, s, selected); err != nil {
			return nil, fmt.Errorf("第 %d 台服务器：%w", i+1, err)
		}
	}
	return migrationSeal(buf.Bytes(), passphrase)
}

func (a *Application) migrationAppendServer(buf *bytes.Buffer, s Server, selected []string) error {
	var key []byte
	var err error
	if authMode(s) == "key" {
		key, err = migrationKey(s, selected)
		if err != nil {
			return err
		}
		defer clear(key)
		if len(key) > 0 {
			normalized := []byte(strings.TrimSpace(strings.ReplaceAll(string(key), "\r\n", "\n")) + "\n")
			defer clear(normalized)
			if err := validatePrivateKey(normalized); err != nil {
				return err
			}
		}
	}
	if err = migrationAppend(buf, key, migrationFieldLimit); err != nil {
		return err
	}
	var secret string
	if authMode(s) == "pass"+"word" || len(key) > 0 {
		secret, err = a.savedCredential(s)
		if err != nil {
			return errors.New("无法解密已保存的凭据")
		}
	}
	return migrationAppend(buf, []byte(secret), migrationFieldLimit)
}

func migrationNext(buf *bytes.Buffer, limit int) ([]byte, error) {
	if buf.Len() < 4 {
		return nil, errMigration
	}
	n := binary.BigEndian.Uint32(buf.Next(4))
	if n > uint32(limit) || int(n) > buf.Len() {
		return nil, errMigration
	}
	return buf.Next(int(n)), nil
}

func (a *Application) migrationPrepare(source string, data []byte, passphrase string, commands []string) (*BackupPreview, error) {
	plain, err := migrationOpen(data, passphrase)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	buf := bytes.NewBuffer(plain)
	doc, err := migrationNext(buf, backupLimit)
	if err != nil {
		return nil, err
	}
	d, err := backupDecode(doc)
	if err != nil {
		return nil, err
	}
	protected := make(map[string]backupProtected, len(d.Servers))
	for _, entry := range d.Servers {
		if d.Version != 2 || entry.KeyPath != "" {
			return nil, errMigration
		}
		key, err := migrationNext(buf, migrationFieldLimit)
		if err != nil {
			return nil, err
		}
		secret, err := migrationNext(buf, migrationFieldLimit)
		if err != nil {
			return nil, err
		}
		if (len(key) > 0 && entry.AuthMode != "key") || (len(secret) > 0 && entry.AuthMode != "pass"+"word" && len(key) == 0) {
			return nil, errMigration
		}
		s := Server{ID: rand.Text(), Host: entry.Host, User: entry.User, Port: entry.Port}
		if len(key) > 0 {
			s.Key, err = a.ProtectKey(s, string(key))
			if err != nil {
				return nil, err
			}
		}
		p := backupProtected{id: s.ID, key: s.Key}
		if len(secret) > 0 {
			_, binding := credentialBinding(s)
			p.credential, err = dpapi(secret, binding, true)
			if err != nil {
				return nil, errors.New("Windows 无法加密凭据")
			}
		}
		protected[entry.Ref] = p
	}
	if buf.Len() != 0 {
		return nil, errMigration
	}
	return a.backupPrepareProtected(source, d, commands, protected)
}

// Caller holds files. Create only credentials for fresh IDs that survived merge.
func (a *Application) backupCommit(servers []Server, protected map[string]backupProtected) (err error) {
	credentials := make(map[string][]byte)
	for _, p := range protected {
		if len(p.credential) > 0 {
			credentials[p.id] = p.credential
		}
	}
	var created []string
	defer func() {
		if err != nil {
			for _, path := range created {
				err = errors.Join(err, os.Remove(path))
			}
		}
	}()
	for _, s := range servers {
		if blob := credentials[s.ID]; len(blob) > 0 {
			name, _ := credentialBinding(s)
			path := filepath.Join(a.dir, name)
			data, err := json.Marshal(blob)
			if err != nil {
				return err
			}
			if err := backupWriteNew(path, data); err != nil {
				return err
			}
			created = append(created, path)
		}
	}
	return a.save("servers.json", servers)
}

func (a *Application) BackupExportEncrypted(commands []string, passphrase string, includeKeyFiles bool, serverIDs []string) (bool, error) {
	if err := migrationPassword(passphrase); err != nil {
		return false, err
	}
	list, err := a.Servers()
	if err != nil {
		return false, err
	}
	list, err = backupSelection(list, serverIDs)
	if err != nil {
		return false, err
	}
	var selected []string
	if includeKeyFiles && slices.ContainsFunc(list, func(s Server) bool {
		return authMode(s) == "key" && s.Key != "" && !strings.HasPrefix(s.Key, pastedKeyPrefix)
	}) {
		selected, err = runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择要迁移的本机私钥（仅包含与配置路径匹配的所选文件）"})
		if err != nil || len(selected) == 0 {
			return false, err
		}
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出加密备份（使用新文件名）", DefaultFilename: "ServerBox-" + time.Now().Format("20060102-150405") + ".sbx", Filters: migrationFilters})
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".sbx") || strings.Contains(filepath.Base(path), ":") {
		return false, errors.New("请使用 .sbx 文件名")
	}
	data, err := a.migrationExport(BackupResult{list, commands}, selected, passphrase)
	if err != nil {
		return false, err
	}
	err = backupWriteNew(path, data)
	return err == nil, err
}

func (a *Application) BackupOpenEncrypted(passphrase string, commands []string) (*BackupPreview, error) {
	if err := migrationPassword(passphrase); err != nil {
		return nil, err
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择 ServerBox 加密备份", Filters: migrationFilters})
	if err != nil || path == "" {
		return nil, err
	}
	data, err := migrationRead(path, migrationLimit)
	if err != nil {
		return nil, err
	}
	return a.migrationPrepare(filepath.Base(path), data, passphrase, commands)
}
