package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const editorLimit = 2 << 20

// Serialize competing saves across tabs, including distinct SSH connections.
var editorLocks [64]sync.Mutex

var editorConflict = errors.New("保存冲突：远程文件已变化，请保留本地修改并重新读取")

type EditorDocument struct {
	Text    string `json:"text"`
	Version string `json:"version"`
	Backup  string `json:"backup"`
}

type editorAttrs struct {
	Mode     os.FileMode
	UID, GID uint32
}

func editorValidate(text string) error {
	if len(text) > editorLimit {
		return errors.New("文件超过 2 MiB，无法编辑")
	}
	if !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool { return r < 32 && r != '\n' && r != '\r' && r != '\t' || r == 127 }) >= 0 {
		return errors.New("仅支持 UTF-8 文本，无法编辑二进制文件")
	}
	rest := strings.ReplaceAll(text, "\r\n", "")
	if strings.Contains(rest, "\r") || len(rest) != len(text) && strings.Contains(rest, "\n") {
		return errors.New("不支持混合换行符或单独的 CR，请先统一为 LF 或 CRLF")
	}
	return nil
}

func editorDirectory(c *sftp.Client, name string) error {
	dir := path.Dir(name)
	base, err := sftpDirectory(c, dir)
	if err != nil {
		return err
	}
	if base != dir {
		return errors.New("远程目录不匹配")
	}
	return nil
}

func editorAttrsOf(info os.FileInfo) (editorAttrs, error) {
	stat, ok := info.Sys().(*sftp.FileStat)
	if !ok || !info.Mode().IsRegular() || info.Mode() & ^os.ModePerm != 0 {
		return editorAttrs{}, errors.New("只支持权限可识别的普通文件，不支持链接或特殊权限")
	}
	return editorAttrs{info.Mode().Perm(), stat.UID, stat.GID}, nil
}

func editorRead(c *sftp.Client, s *session, name string) (EditorDocument, editorAttrs, error) {
	var doc EditorDocument
	var attrs editorAttrs
	if err := editorDirectory(c, name); err != nil {
		return doc, attrs, err
	}
	info, err := c.Lstat(name)
	if err != nil {
		return doc, attrs, err
	}
	attrs, err = editorAttrsOf(info)
	if err != nil {
		return doc, attrs, err
	}
	if info.Size() < 0 || info.Size() > editorLimit {
		return doc, attrs, errors.New("文件大小异常或超过 2 MiB")
	}
	f, err := c.Open(name)
	if err != nil {
		return doc, attrs, err
	}
	data, err := io.ReadAll(io.LimitReader(f, editorLimit+1))
	closeErr := f.Close()
	if err != nil {
		return doc, attrs, err
	}
	if closeErr != nil {
		return doc, attrs, closeErr
	}
	if int64(len(data)) != info.Size() {
		return doc, attrs, editorConflict
	}
	doc.Text = string(data)
	if err = editorValidate(doc.Text); err != nil {
		return doc, attrs, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%x:%q:%v:%d:", s.client.SessionID(), name, attrs, info.ModTime().UnixNano())
	h.Write(data)
	doc.Version = fmt.Sprintf("%x", h.Sum(nil))
	return doc, attrs, nil
}

func (a *App) editorClient(id, name string) (*sftp.Client, *session, error) {
	if !path.IsAbs(name) || path.Clean(name) != name || !safeSFTPName(path.Base(name)) {
		return nil, nil, errors.New("需要规范的远程文件绝对路径")
	}
	s, err := a.sftpSession(id)
	if err != nil {
		return nil, nil, err
	}
	c, err := sftp.NewClient(s.client)
	return c, s, err
}

func (a *App) EditorOpen(id, name string) (EditorDocument, error) {
	c, s, err := a.editorClient(id, name)
	if err != nil {
		return EditorDocument{}, err
	}
	defer c.Close()
	doc, _, err := editorRead(c, s, name)
	return doc, err
}

// Only write after the server confirms permissions. Some SFTP servers silently ignore chmod.
func editorStage(c *sftp.Client, s *session, name, text string, attrs editorAttrs) (err error) {
	f, err := c.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return err
	}
	defer func() {
		if f != nil {
			err = errors.Join(err, f.Close())
		}
		if err != nil {
			err = errors.Join(err, c.Remove(name))
		}
	}()
	info, err := c.Lstat(name)
	if err != nil {
		return err
	}
	got, err := editorAttrsOf(info)
	if err != nil {
		return err
	}
	if got.UID != attrs.UID || got.GID != attrs.GID {
		if err = c.Chown(name, int(attrs.UID), int(attrs.GID)); err != nil {
			return err
		}
	}
	if err = c.Chmod(name, attrs.Mode); err != nil {
		return err
	}
	info, err = c.Lstat(name)
	if err != nil {
		return err
	}
	if got, err = editorAttrsOf(info); err != nil || got != attrs {
		return errors.New("无法保留原文件权限、所有者或组")
	}
	n, err := f.Write([]byte(text))
	if err != nil {
		return err
	}
	if n != len(text) {
		return io.ErrShortWrite
	}
	if _, ok := c.HasExtension("fsync@" + "openssh.com"); ok {
		if err = f.Sync(); err != nil {
			return err
		}
	}
	err = f.Close()
	f = nil
	if err != nil {
		return err
	}
	check, got, err := editorRead(c, s, name)
	if err != nil {
		return err
	}
	if check.Text != text || got != attrs {
		return errors.New("写入校验失败")
	}
	return nil
}

func (a *App) EditorSave(id, name, text, version string) (result EditorDocument, err error) {
	if version == "" {
		return result, editorConflict
	}
	if err = editorValidate(text); err != nil {
		return result, err
	}
	key := sha256.Sum256([]byte(name))
	lock := &editorLocks[int(key[0])%len(editorLocks)]
	lock.Lock()
	defer lock.Unlock()
	c, s, err := a.editorClient(id, name)
	if err != nil {
		return result, err
	}
	defer c.Close()
	original, attrs, err := editorRead(c, s, name)
	if err != nil {
		return result, fmt.Errorf("无法核对原文件：%w", err)
	}
	if original.Version != version {
		return result, editorConflict
	}
	if text == original.Text {
		return original, nil
	}
	if attrs.Mode&0222 == 0 {
		return result, errors.New("文件为只读，已取消保存")
	}
	if _, ok := c.HasExtension("posix-rename@" + "openssh.com"); !ok {
		return result, errors.New("服务器不支持原子替换，已取消保存")
	}
	var nonce [12]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return result, err
	}
	prefix := path.Join(path.Dir(name), fmt.Sprintf(".serverbox-%s-%x", time.Now().UTC().Format("20060102T150405Z"), nonce))
	tmp, backup := prefix+".tmp", prefix+".bak"
	if err = editorStage(c, s, tmp, text, attrs); err != nil {
		return result, fmt.Errorf("临时文件写入失败：%w", err)
	}
	committed := false
	defer func() {
		if !committed {
			if e := c.Remove(tmp); e != nil && !os.IsNotExist(e) {
				err = errors.Join(err, fmt.Errorf("请检查临时文件 %s：%w", tmp, e))
			}
		}
	}()
	if err = editorStage(c, s, backup, original.Text, attrs); err != nil {
		return result, fmt.Errorf("备份失败：%w", err)
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w（原内容已备份至 %s）", err, backup)
		}
	}()
	current, _, err := editorRead(c, s, name)
	if err != nil {
		return result, fmt.Errorf("替换前复核失败：%w", err)
	}
	if current.Version != version {
		return result, editorConflict
	}
	if active, _ := a.sftpSession(id); active != s {
		return result, errors.New("SSH 会话已变更")
	}
	if err = c.PosixRename(tmp, name); err != nil {
		return result, fmt.Errorf("替换未确认，请重新读取：%w", err)
	}
	committed = true
	result, actual, err := editorRead(c, s, name)
	if err != nil {
		return result, fmt.Errorf("已替换，回读失败：%w", err)
	}
	if result.Text != text || actual != attrs {
		return result, errors.New("已替换，但远程内容或权限再次变化，请重新读取")
	}
	result.Backup = backup
	return result, nil
}
