package application

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type transferDrop struct {
	app     *Application
	paths   []string
	expires time.Time
}

func (a *Application) issueTransferDrop(paths []string) string {
	token := rand.Text()
	a.transferDrops.Store(token, transferDrop{a, append([]string(nil), paths...), time.Now().Add(time.Minute)})
	time.AfterFunc(time.Minute, func() { a.transferDrops.Delete(token) })
	return token
}

func (a *Application) takeTransferDrop(token string) ([]string, error) {
	v, _ := a.transferDrops.LoadAndDelete(token)
	d, _ := v.(transferDrop)
	if d.app != a || time.Now().After(d.expires) {
		return nil, errors.New("拖放已失效，请重新拖入文件")
	}
	return d.paths, nil
}

// Register once in OnStartup. Keep this method outside the Wails bindings.
func (a *Application) registerTransferDrop(ctx context.Context) {
	runtime.OnFileDrop(ctx, func(x, y int, paths []string) {
		if len(paths) > 0 {
			runtime.EventsEmit(ctx, "sftp:drop", x, y, a.issueTransferDrop(paths))
		}
	})
}

type TransferTask struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Upload bool   `json:"upload"`
	State  string `json:"state"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	Speed  int64  `json:"speed"`
	Error  string `json:"error"`
}

type transferJob struct {
	TransferTask
	local    string
	original os.FileInfo
	cancel   context.CancelFunc
}

type transferQueue struct {
	sync.Mutex
	jobs    []*transferJob
	pending []*transferJob
	running bool
	closed  bool
}

func (a *Application) queueFor(s *session) *transferQueue {
	v, loaded := a.transferQueues.LoadOrStore(s, &transferQueue{})
	q := v.(*transferQueue)
	if !loaded {
		go func() {
			s.client.Wait()
			q.Lock()
			q.closed = true
			for _, j := range q.jobs {
				if j.cancel != nil {
					j.cancel()
				}
			}
			q.pending = nil
			q.Unlock()
			a.transferQueues.Delete(s)
		}()
	}
	return q
}

func (a *Application) transferSession(id, dir string) (*session, error) {
	if !path.IsAbs(dir) || path.Clean(dir) != dir || strings.ContainsAny(dir, "\\\x00\r\n") {
		return nil, errors.New("远程目录无效")
	}
	return a.sftpSession(id)
}

func (a *Application) SFTPUploadBatch(id, dir string) (int, error) {
	s, err := a.transferSession(id, dir)
	if err != nil {
		return 0, err
	}
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择上传文件（可多选，不覆盖）"})
	if err != nil || len(paths) == 0 {
		return 0, err
	}
	return a.enqueueTransfers(id, s, dir, paths, true)
}

func (a *Application) SFTPUploadDrop(id, dir, token string) (int, error) {
	paths, err := a.takeTransferDrop(token)
	if err != nil {
		return 0, err
	}
	s, err := a.transferSession(id, dir)
	if err != nil {
		return 0, err
	}
	preview := strings.Join(paths[:min(5, len(paths))], "\n")
	if len(paths) > 5 {
		preview += "\n…"
	}
	answer, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "确认拖放上传", DefaultButton: "No", Message: fmt.Sprintf("将 %d 个文件上传到 %s 的 %s ？同名文件不会覆盖。\n\n%s", len(paths), s.client.RemoteAddr(), dir, preview)})
	if err != nil || answer != "Yes" {
		return 0, err
	}
	return a.enqueueTransfers(id, s, dir, paths, true)
}

func (a *Application) SFTPDownloadBatch(id, dir string, names []string) (int, error) {
	s, err := a.transferSession(id, dir)
	if err != nil {
		return 0, err
	}
	if len(names) == 0 {
		return 0, errors.New("请先选择普通文件")
	}
	for _, name := range names {
		if !safeSFTPName(name) {
			return 0, errors.New("下载文件名无效")
		}
	}
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择下载目录（不覆盖）"})
	if err != nil || folder == "" {
		return 0, err
	}
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(folder, name)
	}
	return a.enqueueTransfers(id, s, dir, paths, false)
}

func newTransferJob(dir, local string, upload bool) (*transferJob, error) {
	local = filepath.FromSlash(local)
	name := filepath.Base(local)
	if !safeSFTPName(name) || !filepath.IsAbs(local) || filepath.Clean(local) != local || strings.HasPrefix(filepath.ToSlash(local), "//") {
		return nil, errors.New("文件名或本地路径不安全")
	}
	j := &transferJob{TransferTask: TransferTask{ID: rand.Text(), Name: name, Dir: dir, Upload: upload, State: "queued"}, local: local}
	target := filepath.Dir(local)
	if upload {
		target = local
	}
	info, err := os.Lstat(target)
	if err != nil {
		return nil, err
	}
	if upload {
		if !info.Mode().IsRegular() {
			return nil, errors.New("仅支持上传普通文件")
		}
		j.Total = info.Size()
	} else if !info.IsDir() {
		return nil, errors.New("请选择普通目录")
	}
	j.original = info
	return j, nil
}

func (a *Application) enqueueTransfers(id string, s *session, dir string, paths []string, upload bool) (int, error) {
	jobs := make([]*transferJob, 0, len(paths))
	for _, local := range paths {
		j, err := newTransferJob(dir, local, upload)
		if err != nil {
			return 0, err
		}
		jobs = append(jobs, j)
	}
	if current, _ := a.sftpSession(id); current != s {
		return 0, errors.New("SSH 会话已变更")
	}
	q := a.queueFor(s)
	q.Lock()
	defer q.Unlock()
	if q.closed {
		return 0, errors.New("SSH 会话已断开")
	}
	q.jobs = append(q.jobs, jobs...)
	q.pending = append(q.pending, jobs...)
	q.start(a, id, s)
	return len(jobs), nil
}

func (q *transferQueue) start(a *Application, id string, s *session) {
	if q.running {
		return
	}
	q.running = true
	go q.run(a, id, s)
}

func (q *transferQueue) run(a *Application, id string, s *session) {
	q.Lock()
	defer q.Unlock()
	for len(q.pending) > 0 && !q.closed {
		j := q.pending[0]
		q.pending[0] = nil
		q.pending = q.pending[1:]
		if j.State != "queued" {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		j.cancel = cancel
		j.State = "running"
		spec := *j
		q.Unlock()
		last, previous := time.Now(), int64(0)
		report := func(done, total int64) {
			q.Lock()
			defer q.Unlock()
			j.Done, j.Total = done, total
			if elapsed := time.Since(last); elapsed >= 250*time.Millisecond {
				j.Speed = int64(float64(done-previous) / elapsed.Seconds())
				previous, last = done, time.Now()
			}
		}
		err := a.executeTransfer(ctx, id, s, spec, report)
		cancel()
		q.Lock()
		j.cancel = nil
		j.Speed = 0
		switch {
		case err == nil:
			j.State = "done"
		case err == context.Canceled:
			j.State = "cancelled"
		default:
			j.State = "failed"
			j.Error = err.Error()
		}
	}
	q.running = false
}

func (a *Application) SFTPTasks(id string) []TransferTask {
	tasks := []TransferTask{}
	s, err := a.sftpSession(id)
	if err != nil {
		return tasks
	}
	v, ok := a.transferQueues.Load(s)
	if !ok {
		return tasks
	}
	q := v.(*transferQueue)
	q.Lock()
	defer q.Unlock()
	for _, j := range q.jobs {
		tasks = append(tasks, j.TransferTask)
	}
	return tasks
}

func (a *Application) SFTPTaskAction(id, key, action string) error {
	s, err := a.sftpSession(id)
	if err != nil {
		return err
	}
	v, ok := a.transferQueues.Load(s)
	if !ok {
		return errors.New("任务已失效")
	}
	q := v.(*transferQueue)
	q.Lock()
	defer q.Unlock()
	if q.closed {
		return errors.New("SSH 会话已断开")
	}
	if action == "clear" {
		kept := q.jobs[:0]
		for _, j := range q.jobs {
			if j.State == "queued" || j.cancel != nil {
				kept = append(kept, j)
			}
		}
		clear(q.jobs[len(kept):])
		q.jobs = kept
		return nil
	}
	for _, j := range q.jobs {
		if j.ID != key {
			continue
		}
		switch {
		case action == "cancel" && j.State == "queued":
			j.State = "cancelled"
		case action == "cancel" && j.cancel != nil:
			j.State = "cancelling"
			j.cancel()
		case action == "retry" && (j.State == "failed" || j.State == "cancelled"):
			// A cancelled queued job may still have a slot in the FIFO.
			j.State = "queued"
			j.Done = 0
			j.Error = ""
			for _, p := range q.pending {
				if p == j {
					return nil
				}
			}
			q.pending = append(q.pending, j)
			q.start(a, id, s)
		default:
			return errors.New("任务状态已变更")
		}
		return nil
	}
	return errors.New("任务不存在")
}

func (a *Application) executeTransfer(ctx context.Context, id string, s *session, j transferJob, report func(int64, int64)) error {
	if current, _ := a.sftpSession(id); current != s {
		return errors.New("SSH 会话已变更")
	}
	c, err := sftp.NewClient(s.client)
	if err != nil {
		return err
	}
	defer c.Close()
	base, err := sftpDirectory(c, j.Dir)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return j.copy(ctx, c, path.Join(base, j.Name), report)
}

func (j transferJob) copy(ctx context.Context, c *sftp.Client, remote string, report func(int64, int64)) error {
	const create = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if j.Upload {
		info, err := os.Lstat(j.local)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !os.SameFile(info, j.original) {
			return errors.New("本地文件已被替换，请重新选择")
		}
		src, err := os.Open(j.local)
		if err != nil {
			return err
		}
		defer src.Close()
		info, err = src.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(info, j.original) {
			return errors.New("本地文件已变更")
		}
		if _, err := c.Lstat(remote); err == nil {
			return errors.New("远程已存在同名文件，未覆盖")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		dst, err := c.OpenFile(remote, create)
		if err != nil {
			return err
		}
		return transferCopy(ctx, dst, src, info.Size(), report, func() error { return c.Remove(remote) })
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
	root, err := os.OpenRoot(filepath.Dir(j.local))
	if err != nil {
		return err
	}
	defer root.Close()
	parent, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(parent, j.original) {
		return errors.New("保存目录已变更，请重新选择")
	}
	dst, err := root.OpenFile(j.Name, create, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("本地已存在同名文件，未覆盖")
	}
	if err != nil {
		return err
	}
	return transferCopy(ctx, dst, src, info.Size(), report, func() error { return root.Remove(j.Name) })
}

func transferCopy(ctx context.Context, dst io.WriteCloser, src io.Reader, total int64, report func(int64, int64), remove func() error) error {
	report(0, total)
	buf := make([]byte, 32*1024)
	var done int64
	var err error
	for err == nil {
		if err = ctx.Err(); err != nil {
			break
		}
		n, readErr := src.Read(buf)
		if err = ctx.Err(); err != nil {
			break
		}
		if n > 0 {
			if done+int64(n) > total {
				err = errors.New("源文件大小已变化")
				break
			}
			var written int
			written, err = dst.Write(buf[:n])
			done += int64(written)
			report(done, total)
			if err != nil {
				break
			}
			if written != n {
				err = io.ErrShortWrite
				break
			}
		}
		if readErr == io.EOF {
			if done != total {
				err = io.ErrUnexpectedEOF
			}
			break
		}
		err = readErr
	}
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if cleanup := remove(); cleanup != nil {
			return fmt.Errorf("%w，残留文件清理失败：%v", err, cleanup)
		}
	}
	return err
}
