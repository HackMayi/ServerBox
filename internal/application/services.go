package application

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"regexp"
	"serverbox/internal/remote"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	serviceCtl  = "LC_ALL=C SYSTEMD_COLORS=0 systemctl --no-pager --no-ask-pass" + "word --full "
	serviceList = serviceCtl + "list-units --type=service --all --plain --no-legend && printf '\\n::files::\\n' && " + serviceCtl + "list-unit-files --type=service --no-legend"
)

var (
	serviceName         = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.:-]*(@[a-zA-Z0-9_.:-]*)?\.service$`)
	serviceOverflow     = errors.New("服务输出超过大小限制")
	serviceDisconnected = errors.New("SSH 会话已断开或切换")
	serviceProtected    = errors.New("关键服务受保护，禁止修改")
)

type ServiceInfo struct {
	Name, Description, State, Sub, Boot string
	Protected                           bool
}

func validService(name string) bool {
	return len(name) <= 255 && serviceName.MatchString(name) && !strings.Contains(name, "..")
}

func protectedService(name string) bool {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSuffix(name, ".service")), "@")
	switch base {
	case "ssh", "sshd", "sshd-keygen", "ssh-session", "sshd-session", "dropbear", "dbus", "dbus-broker", "network", "networking", "networkmanager", "network-manager", "networkmanager-dispatcher", "networkd-dispatcher", "systemd", "init", "udev", "polkit", "firewalld", "ufw", "iptables", "ip6tables", "nftables", "wicked", "connman", "dhcpcd", "resolved", "logind", "journald", "getty", "serial-getty":
		return true
	}
	return strings.HasPrefix(base, "systemd-")
}

func parseServices(text string) ([]ServiceInfo, error) {
	units, files, ok := strings.Cut(text, "\n::files::\n")
	if !ok {
		return nil, errors.New("无法识别 systemd 列表")
	}
	rows := make(map[string]ServiceInfo)
	for _, line := range strings.Split(units, "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && (f[0] == "●" || f[0] == "×") {
			f = f[1:]
		}
		if len(f) < 4 || !validService(f[0]) || f[1] == "not-found" {
			continue
		}
		state := f[2]
		if f[1] == "error" || f[1] == "bad-setting" {
			state = "failed"
		}
		rows[f[0]] = ServiceInfo{Name: f[0], State: state, Sub: f[3], Description: strings.Join(f[4:], " ")}
	}
	for _, line := range strings.Split(files, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || !validService(f[0]) || f[1] == "alias" {
			continue
		}
		row, found := rows[f[0]]
		if !found {
			row = ServiceInfo{Name: f[0], State: "inactive", Sub: "dead"}
		}
		row.Boot = f[1]
		rows[row.Name] = row
	}
	if len(rows) > 10000 {
		return nil, serviceOverflow
	}
	result := make([]ServiceInfo, 0, len(rows))
	for _, row := range rows {
		row.Protected = protectedService(row.Name)
		result = append(result, row)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func (a *Application) serviceSession(id string) (*session, error) {
	v, _ := a.sessions.Load(id)
	s, _ := v.(*session)
	if id == "" || s == nil || s.client == nil || s.ended.Load() {
		return nil, serviceDisconnected
	}
	return s, nil
}

// NewSession 无法单独取消，超时后保留并发配额直到通道返回，避免关闭共享连接。
func (a *Application) serviceRun(ctx context.Context, id string, s *session, cmd string, output io.Writer, limit int) (string, error) {
	a.initialize()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	openingError := errors.New("SSH 服务通道启动超时，请刷新核对状态")
	opening := time.AfterFunc(10*time.Second, func() { cancel(openingError) })
	defer opening.Stop()
	busy := errors.New("服务通道繁忙，请稍后重试")
	result := remote.Run(ctx, remote.Options{StdoutLimit: limit, StderrLimit: 32 << 10, Overflow: serviceOverflow, Output: output, Slots: a.serviceSlots, Busy: busy}, func(ctx context.Context, out, stderr io.Writer) error {
		return remote.ExecuteStarted(ctx, s.client, cmd, out, stderr, func() bool { current, _ := a.serviceSession(id); return current == s }, func() { opening.Stop() })
	})
	if cause := result.Cause; cause != nil {
		if cause == context.DeadlineExceeded {
			return "", errors.New("服务命令超时，请刷新核对状态")
		}
		return "", cause
	}
	if result.Err == busy {
		return "", busy
	}
	if current, _ := a.serviceSession(id); current != s || errors.Is(result.Err, remote.ErrOpen) {
		return "", serviceDisconnected
	}
	if result.Err != nil {
		msg := strings.ToLower(string(result.Stderr))
		switch {
		case strings.Contains(msg, "denied"), strings.Contains(msg, "authentication"), strings.Contains(msg, "permitted"):
			return "", errors.New("当前 SSH 用户权限不足，不会自动提权")
		case strings.Contains(msg, "not found"), strings.Contains(msg, "systemd as init"), strings.Contains(msg, "connect to bus"):
			return "", errors.New("无法访问 systemd，请检查系统环境及服务名称")
		}
		return "", errors.New("服务命令失败，请检查权限、服务状态及 SSH 连接")
	}
	return string(result.Stdout), nil
}

func (a *Application) ListServices(id string) ([]ServiceInfo, error) {
	s, err := a.serviceSession(id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	text, err := a.serviceRun(ctx, id, s, serviceList, nil, 2<<20)
	if err != nil {
		return nil, err
	}
	return parseServices(text)
}

func (a *Application) ServiceConfig(id, name string) (string, error) {
	if !validService(name) {
		return "", errors.New("服务名无效")
	}
	s, err := a.serviceSession(id)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.serviceRun(ctx, id, s, serviceCtl+"cat -- "+name, nil, 512<<10)
}

func serviceActionCommand(name, action string) (string, error) {
	if !validService(name) || strings.HasSuffix(name, "@.service") {
		return "", errors.New("请选择具体服务实例")
	}
	if protectedService(name) {
		return "", serviceProtected
	}
	switch action {
	case "start", "stop", "restart", "enable", "disable":
		return serviceCtl + action + " -- " + name, nil
	}
	return "", errors.New("无效的服务操作")
}

func checkServiceIdentity(name, identity string) error {
	canonical := false
	for _, line := range strings.Split(identity, "\n") {
		key, value, _ := strings.Cut(line, "=")
		if key == "Id" {
			canonical = value == name
		}
		if key == "Names" || key == "Id" {
			for _, alias := range strings.Fields(value) {
				if protectedService(alias) {
					return serviceProtected
				}
			}
		}
	}
	if !canonical {
		return errors.New("服务名称不匹配，请刷新并使用正式名称")
	}
	return nil
}

func (a *Application) ServiceAction(id, name, action string) error {
	cmd, err := serviceActionCommand(name, action)
	if err != nil {
		return err
	}
	s, err := a.serviceSession(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	identity, err := a.serviceRun(ctx, id, s, serviceCtl+"show --property=Id,Names -- "+name, nil, 16<<10)
	if err != nil {
		return err
	}
	if err = checkServiceIdentity(name, identity); err != nil {
		return err
	}
	_, err = a.serviceRun(ctx, id, s, cmd, nil, 32<<10)
	return err
}

type serviceJournal struct {
	session *session
	owner   *Application
	cancel  context.CancelFunc
	idle    *time.Timer
	reading atomic.Bool
	chunks  chan []byte
	err     error
	ctx     context.Context
}

func (j *serviceJournal) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		size := min(len(p), 32768)
		select {
		case <-j.ctx.Done():
			return n, j.ctx.Err()
		case j.chunks <- bytes.Clone(p[:size]):
			n += size
			p = p[size:]
		}
	}
	return n, nil
}

func (a *Application) StartServiceLogs(id, name string) (string, error) {
	if !validService(name) {
		return "", errors.New("服务名无效")
	}
	s, err := a.serviceSession(id)
	if err != nil {
		return "", err
	}
	return a.openSessionServiceJournal(s, func(ctx context.Context, w io.Writer) error {
		_, err := a.serviceRun(ctx, id, s, "exec journalctl --no-pager --quiet --lines=150 --follow --output=short-iso --unit="+name, w, 0)
		return err
	})
}

func (a *Application) openServiceJournal(run func(context.Context, io.Writer) error) (string, error) {
	return a.openSessionServiceJournal(nil, run)
}

func (a *Application) openSessionServiceJournal(s *session, run func(context.Context, io.Writer) error) (string, error) {
	a.initialize()
	select {
	case a.journalSlots <- struct{}{}:
	default:
		return "", errors.New("服务日志流已达上限")
	}
	ctx, cancel := context.WithCancel(context.Background())
	key := strconv.FormatUint(a.serviceJournalID.Add(1), 10)
	j := &serviceJournal{session: s, owner: a, cancel: cancel, ctx: ctx, chunks: make(chan []byte, 8)}
	j.idle = time.AfterFunc(30*time.Second, func() { a.StopServiceLogs(key) })
	a.serviceJournals.Store(key, j)
	go func() {
		j.err = run(ctx, j)
		select {
		case j.chunks <- nil:
		case <-ctx.Done():
		}
		<-ctx.Done()
		<-a.journalSlots
	}()
	return key, nil
}

// 空串表示本次长轮询无新日志，前端继续读取以续租。
func (a *Application) ReadServiceLogs(key string) (string, error) {
	v, _ := a.serviceJournals.Load(key)
	j, _ := v.(*serviceJournal)
	if j == nil || j.owner != a {
		return "", errors.New("服务日志已关闭")
	}
	if !j.reading.CompareAndSwap(false, true) {
		return "", errors.New("服务日志正在读取")
	}
	defer j.reading.Store(false)
	j.idle.Reset(30 * time.Second)
	select {
	case <-j.ctx.Done():
		return "", errors.New("服务日志已停止")
	case <-time.After(5 * time.Second):
		return "", nil
	case p := <-j.chunks:
		if p == nil {
			a.StopServiceLogs(key)
			if j.err != nil {
				return "", j.err
			}
			return "", errors.New("日志跟随已结束")
		}
		return base64.StdEncoding.EncodeToString(p), nil
	}
}

func (a *Application) StopServiceLogs(key string) {
	v, _ := a.serviceJournals.Load(key)
	j, _ := v.(*serviceJournal)
	if j != nil && j.owner == a && a.serviceJournals.CompareAndDelete(key, j) {
		j.idle.Stop()
		j.cancel()
	}
}
