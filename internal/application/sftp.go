package application

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type SFTPEntry struct {
	Name     string `json:"name"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Blocked  bool   `json:"blocked"`
}

func (a *Application) sftpSession(id string) (*session, error) {
	v, _ := a.sessions.Load(id)
	s, _ := v.(*session)
	if s == nil || s.client == nil {
		return nil, errors.New("SSH 会话已断开")
	}
	return s, nil
}

func safeSFTPName(name string) bool {
	return name != "" && name != "." && name != ".." && utf8.ValidString(name) &&
		!strings.ContainsAny(name, `/\:*?"<>|`) && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ") &&
		strings.IndexFunc(name, unicode.IsControl) < 0 && filepath.IsLocal(name)
}

// Empty and legacy relative paths start at login. Never clean away user-supplied traversal.
func sftpDirectory(c *sftp.Client, dir string) (string, error) {
	if !path.IsAbs(dir) {
		home, err := c.Getwd()
		if err != nil {
			return "", err
		}
		if !path.IsAbs(home) || path.Clean(home) != home {
			return "", errors.New("无效的 SFTP 登录目录")
		}
		if dir == "" {
			dir = home
		} else {
			dir = strings.TrimSuffix(home, "/") + "/" + dir
		}
	}
	if dir == "/" {
		return dir, nil
	}
	parts := strings.Split(dir[1:], "/")
	for _, part := range parts {
		if !safeSFTPName(part) {
			return "", errors.New("无效的远程目录")
		}
	}
	current := "/"
	for _, part := range parts {
		current = path.Join(current, part)
		info, err := c.Lstat(current)
		if err != nil {
			return "", err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("只允许进入普通目录")
		}
	}
	return current, nil
}

func (a *Application) openSFTPDirectory(id, dir string) (*sftp.Client, string, error) {
	s, err := a.sftpSession(id)
	if err != nil {
		return nil, "", err
	}
	c, err := sftp.NewClient(s.client)
	if err != nil {
		return nil, "", fmt.Errorf("打开 SFTP 通道失败：%w", err)
	}
	base, err := sftpDirectory(c, dir)
	if err != nil {
		c.Close()
		return nil, "", err
	}
	return c, base, nil
}

func (a *Application) SFTPHome(id string) (string, error) {
	c, home, err := a.openSFTPDirectory(id, "")
	if err != nil {
		return "", err
	}
	defer c.Close()
	return home, nil
}

func requireSFTPAbsent(c *sftp.Client, target string) error {
	_, err := c.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		return errors.New("目标已存在，未覆盖")
	}
	return err
}

func (a *Application) SFTPCreate(id, dir, name string, folder bool) error {
	if !safeSFTPName(name) {
		return errors.New("无效的文件名")
	}
	c, base, err := a.openSFTPDirectory(id, dir)
	if err != nil {
		return err
	}
	defer c.Close()
	target := path.Join(base, name)
	if err := requireSFTPAbsent(c, target); err != nil {
		return err
	}
	if folder {
		return c.Mkdir(target)
	}
	f, err := c.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	return f.Close()
}

func sftpEntryInfo(c *sftp.Client, target string) (os.FileInfo, error) {
	info, err := c.Lstat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, errors.New("只允许操作普通文件和目录")
	}
	return info, nil
}

func (a *Application) SFTPRename(id, dir, name, next string) error {
	if !safeSFTPName(name) || !safeSFTPName(next) {
		return errors.New("无效的文件名")
	}
	c, base, err := a.openSFTPDirectory(id, dir)
	if err != nil {
		return err
	}
	defer c.Close()
	src, dst := path.Join(base, name), path.Join(base, next)
	if _, err := sftpEntryInfo(c, src); err != nil {
		return err
	}
	if err := requireSFTPAbsent(c, dst); err != nil {
		return err
	}
	return c.Rename(src, dst)
}

func (a *Application) SFTPDelete(id, dir, name string) error {
	if !safeSFTPName(name) {
		return errors.New("无效的文件名")
	}
	c, base, err := a.openSFTPDirectory(id, dir)
	if err != nil {
		return err
	}
	defer c.Close()
	target := path.Join(base, name)
	info, err := sftpEntryInfo(c, target)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return c.RemoveDirectory(target)
	}
	return c.Remove(target)
}

func (a *Application) SFTPList(id, dir string) ([]SFTPEntry, error) {
	c, base, err := a.openSFTPDirectory(id, dir)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	items, err := c.ReadDir(base)
	if err != nil {
		return nil, err
	}
	entries := make([]SFTPEntry, 0, len(items))
	for _, f := range items {
		entries = append(entries, SFTPEntry{
			Name: f.Name(), Dir: f.IsDir(), Size: f.Size(), Modified: f.ModTime().Unix(),
			Blocked: !safeSFTPName(f.Name()) || (!f.IsDir() && !f.Mode().IsRegular()),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

func (a *Application) SFTPUpload(id, dir string) (string, error) {
	s, err := a.sftpSession(id)
	if err != nil {
		return "", err
	}
	local, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择上传文件"})
	if err != nil || local == "" {
		return "", err
	}
	name := filepath.Base(local)
	return name, a.sftpTransfer(id, s, dir, name, local, true, a.sftpProgress(id))
}

func (a *Application) SFTPDownload(id, dir, name string) (string, error) {
	if !safeSFTPName(name) {
		return "", errors.New("无效的下载文件名")
	}
	s, err := a.sftpSession(id)
	if err != nil {
		return "", err
	}
	local, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "另存为新文件（不覆盖）", DefaultFilename: name})
	if err != nil || local == "" {
		return "", err
	}
	return filepath.Base(local), a.sftpTransfer(id, s, dir, name, local, false, a.sftpProgress(id))
}

type sftpReport func(done, total int64)

func (a *Application) sftpProgress(id string) sftpReport {
	return func(done, total int64) {
		runtime.EventsEmit(a.ctx, "sftp:progress:"+id, done, total)
	}
}

func (a *Application) sftpTransfer(id string, original *session, dir, name, local string, upload bool, report sftpReport) error {
	local = filepath.FromSlash(local)
	if !safeSFTPName(name) || !filepath.IsAbs(local) || filepath.Clean(local) != local ||
		!safeSFTPName(filepath.Base(local)) || strings.HasPrefix(filepath.ToSlash(local), "//") {
		return errors.New("文件名或本地路径不安全")
	}
	s, err := a.sftpSession(id)
	if err != nil || s != original {
		return errors.New("SSH 会话已变更，请重试")
	}
	c, err := sftp.NewClient(s.client)
	if err != nil {
		return fmt.Errorf("打开 SFTP 通道失败：%w", err)
	}
	defer c.Close()
	base, err := sftpDirectory(c, dir)
	if err != nil {
		return err
	}
	remote := path.Join(base, name)
	const create = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if upload {
		src, err := os.Open(local)
		if err != nil {
			return err
		}
		defer src.Close()
		info, err := src.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("仅支持上传普通文件")
		}
		if _, err := c.Lstat(remote); err == nil {
			return errors.New("远程已存在同名文件，未覆盖")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		dst, err := c.OpenFile(remote, create)
		if err != nil {
			return fmt.Errorf("新建远程文件失败：%w", err)
		}
		return copySFTP(dst, src, info.Size(), report, func() error { return c.Remove(remote) })
	}
	info, err := c.Lstat(remote)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("仅支持下载普通文件")
	}
	src, err := c.Open(remote)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(local, create, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("本地已存在同名文件，请另选文件名")
	}
	if err != nil {
		return err
	}
	return copySFTP(dst, src, info.Size(), report, func() error { return os.Remove(local) })
}

type sftpCounter struct {
	done, total int64
	last        time.Time
	report      sftpReport
}

func (p *sftpCounter) Write(data []byte) (int, error) {
	p.done += int64(len(data))
	if time.Since(p.last) >= 100*time.Millisecond && p.done < p.total {
		p.report(p.done, p.total)
		p.last = time.Now()
	}
	return len(data), nil
}

func copySFTP(dst io.WriteCloser, src io.Reader, total int64, report sftpReport, cleanup func() error) error {
	report(0, total)
	counter := &sftpCounter{total: total, last: time.Now(), report: report}
	written, err := io.Copy(io.MultiWriter(dst, counter), src)
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err == nil && written != total {
		err = errors.New("传输期间文件大小发生变化")
	}
	if err != nil {
		if removeErr := cleanup(); removeErr != nil {
			return fmt.Errorf("传输失败：%w，未能清理残留文件：%v", err, removeErr)
		}
		return err
	}
	report(written, total)
	return nil
}
