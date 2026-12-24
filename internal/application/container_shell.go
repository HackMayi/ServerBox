package application

import (
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"regexp"
	"strings"
)

var shellContainerID = regexp.MustCompile(`^(?:[a-f0-9]{12}|[a-f0-9]{64})$`)

func (a *Application) Latency(id string) int64 {
	if v, ok := a.sessions.Load(id); ok {
		return v.(*session).latency.Load()
	}
	return 0
}

// Container terminals own only their PTY channel, never the parent transport.
func (a *Application) ContainerShell(parent, id, container string, cols, rows int) error {
	if !shellContainerID.MatchString(container) || !strings.HasPrefix(id, "exec-") || id == parent || cols < 1 || rows < 1 {
		return errors.New("无效的容器终端参数")
	}
	value, ok := a.sessions.Load(parent)
	if !ok || value.(*session).shared {
		return errors.New("主机连接已断开")
	}
	owner := value.(*session)
	sh, err := owner.client.NewSession()
	if err != nil {
		return sshError(err)
	}
	live := false
	defer func() {
		if !live {
			sh.Close()
		}
	}()
	if err = sh.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
		return sshError(err)
	}
	in, err := sh.StdinPipe()
	if err != nil {
		return sshError(err)
	}
	r, w := io.Pipe()
	sh.Stdout = w
	sh.Stderr = w
	if err = sh.Start("docker exec -it " + container + " /bin/sh"); err != nil {
		r.Close()
		return sshError(err)
	}
	s := &session{client: owner.client, shell: sh, in: in, out: r, shared: true}
	if _, exists := a.sessions.LoadOrStore(id, s); exists {
		r.Close()
		return errors.New("会话 ID 已占用")
	}
	live = true
	go s.wait(w, make(chan struct{}))
	return nil
}
