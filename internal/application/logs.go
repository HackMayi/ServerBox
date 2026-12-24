package application

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var logContainerID = regexp.MustCompile(`^[0-9a-fA-F]{4,64}$`)

func logCommand(container string, tail int, timestamps bool) (string, error) {
	if !logContainerID.MatchString(container) || tail < 0 || tail > 2000 {
		return "", errors.New("容器 ID 或日志行数无效")
	}
	flags := ""
	if timestamps {
		flags = " --timestamps"
	}
	// Merge at the remote shell so concurrent SSH copies cannot split UTF-8 sequences.
	return fmt.Sprintf("exec docker logs --follow --tail %d%s %s 2>&1", tail, flags, container), nil
}

const logMaxStreams = 8

type logStream struct {
	session *session
	owner   *Application
	reader  *io.PipeReader
	cancel  context.CancelFunc
	reading atomic.Bool
	idle    *time.Timer
}

func (a *Application) StartLogs(id, container string, tail int, timestamps bool) (string, error) {
	command, err := logCommand(container, tail, timestamps)
	if err != nil {
		return "", err
	}
	value, ok := a.sessions.Load(id)
	if !ok || value.(*session).ended.Load() {
		return "", errors.New("SSH 会话已关闭")
	}
	s := value.(*session)
	return a.openSessionLogStream(s, func(ctx context.Context, output io.Writer) error {
		ch, err := s.client.NewSession()
		if err != nil {
			return sshError(err)
		}
		defer ch.Close()
		stop := context.AfterFunc(ctx, func() { ch.Close() })
		defer stop()
		if current, _ := a.sessions.Load(id); current != s || ctx.Err() != nil || s.ended.Load() {
			return errors.New("SSH 会话已切换")
		}
		ch.Stdout, ch.Stderr = output, output
		if err := ch.Run(command); err != nil {
			return errors.New("日志读取中断，请检查 SSH 连接、容器状态和 Docker 权限")
		}
		return nil
	})
}

func (a *Application) openLogStream(run func(context.Context, io.Writer) error) (string, error) {
	return a.openSessionLogStream(nil, run)
}

func (a *Application) openSessionLogStream(s *session, run func(context.Context, io.Writer) error) (string, error) {
	a.initialize()
	select {
	case a.logSlots <- struct{}{}:
	default:
		return "", errors.New("日志流数量已达上限，请关闭其他日志页后重试")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r, w := io.Pipe()
	key := strconv.FormatUint(a.logSequence.Add(1), 10)
	stream := &logStream{session: s, owner: a, reader: r, cancel: cancel}
	stream.idle = time.AfterFunc(30*time.Second, func() { a.StopLogs(key) })
	a.logStreams.Store(key, stream)
	go func() {
		// Keep the slot until even a pending SSH channel open has returned.
		defer func() { <-a.logSlots }()
		w.CloseWithError(run(ctx, w))
		<-ctx.Done()
	}()
	return key, nil
}

func (a *Application) ReadLogs(key string) (string, error) {
	v, ok := a.logStreams.Load(key)
	if !ok || v.(*logStream).owner != a {
		return "", errors.New("日志流已关闭")
	}
	stream := v.(*logStream)
	if !stream.reading.CompareAndSwap(false, true) {
		return "", errors.New("日志流正在读取")
	}
	defer stream.reading.Store(false)
	stream.idle.Stop()
	buf := make([]byte, 32768)
	n, err := stream.reader.Read(buf)
	if err != nil {
		a.StopLogs(key)
		if err == io.EOF {
			return "", nil
		}
		return "", err
	}
	stream.idle.Reset(30 * time.Second)
	return base64.StdEncoding.EncodeToString(buf[:n]), nil
}

func (a *Application) StopLogs(key string) {
	v, ok := a.logStreams.Load(key)
	if ok && v.(*logStream).owner == a && a.logStreams.CompareAndDelete(key, v) {
		stream := v.(*logStream)
		stream.idle.Stop()
		stream.cancel()
		stream.reader.Close()
	}
}

func (a *Application) SaveLogs(container, text string) (bool, error) {
	if !logContainerID.MatchString(container) || len(text) > 4<<20 || text == "" {
		return false, errors.New("日志内容或容器 ID 无效")
	}
	if !a.files.TryLock() {
		return false, errors.New("请先完成其他文件操作")
	}
	defer a.files.Unlock()
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "保存日志到新文件（不覆盖）", DefaultFilename: "docker-" + container + "-" + time.Now().Format("20060102-150405") + ".log",
	})
	if err != nil || path == "" {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false, errors.New("无法创建文件，请选择可写目录和未使用的文件名")
	}
	_, err = f.WriteString(text)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(path)
		return false, errors.New("日志写入失败")
	}
	return true, nil
}
