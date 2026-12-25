package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"serverbox/internal/remote"
)

const operationsScriptLimit = 64 << 10
const operationsOutputLimit = 64 << 10
const operationsTaskLimit = 20

type OperationScript struct {
	ID      string
	Name    string
	Body    string
	Builtin bool `json:",omitempty"`
}
type OperationTarget struct {
	SessionID string
	ServerID  string
	Name      string
	Host      string
	User      string
	Port      int
}
type OperationRequest struct {
	Targets        []OperationTarget
	Name           string
	Body           string
	TimeoutSeconds int
}
type OperationCheck struct {
	Target OperationTarget
	Error  string
}

type OperationPreview struct {
	Token          string
	Targets        []OperationTarget
	Failures       []OperationCheck `json:",omitempty"`
	Name           string
	Body           string
	TimeoutSeconds int
	ExpiresAt      int64
}
type OperationResult struct {
	Target     OperationTarget
	State      string
	Output     string
	Error      string
	StartedAt  int64
	FinishedAt int64
}
type OperationTask struct {
	ID        string
	Name      string
	Body      string
	CreatedAt int64
	State     string
	Results   []OperationResult
}
type operationPlan struct {
	preview   OperationPreview
	sessions  []*session
	temporary []string
}
type operationJob struct {
	task      OperationTask
	cancel    context.CancelFunc
	temporary []string
}
type operationRunner func(context.Context, *session, string, io.Writer, io.Writer, func() bool) error

type operationLiveOutput struct {
	manager *operationsManager
	job     *operationJob
	index   int
}

func (w operationLiveOutput) Write(p []byte) (int, error) {
	w.manager.mu.Lock()
	defer w.manager.mu.Unlock()
	r := &w.job.task.Results[w.index]
	if len(p) <= 2*operationsOutputLimit-len(r.Output) {
		r.Output += string(p)
	}
	return len(p), nil
}

type operationsManager struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	stopped bool
	plans   map[string]operationPlan
	jobs    map[string]*operationJob
	slots   chan struct{}
	run     operationRunner
	history *historyManager
}

var operationManagers sync.Map
var operationRegistryMu sync.Mutex

func operationID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func (a *Application) operations() *operationsManager {
	operationRegistryMu.Lock()
	defer operationRegistryMu.Unlock()
	if v, ok := operationManagers.Load(a); ok {
		return v.(*operationsManager)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &operationsManager{ctx: ctx, cancel: cancel, plans: map[string]operationPlan{}, jobs: map[string]*operationJob{}, slots: make(chan struct{}, 3)}
	m.run = func(ctx context.Context, s *session, body string, out, stderr io.Writer, valid func() bool) error {
		return remote.Execute(ctx, s.client, "sh -c "+"'"+strings.ReplaceAll(body, "'", "'\"'\"'")+"'", out, stderr, valid, 0, nil)
	}
	m.history = newHistoryManager(a, m)
	operationManagers.Store(a, m)
	return m
}

// stopOperations is called before closing user sessions in Shutdown.
// The stopped tombstone prevents concurrent bridge calls from restarting workers.
func (a *Application) stopOperations() {
	m := a.operations()
	m.mu.Lock()
	m.stopped = true
	m.cancel()
	for _, plan := range m.plans {
		a.closeTemporarySessions(plan.temporary)
	}
	for _, job := range m.jobs {
		a.closeTemporarySessions(job.temporary)
	}
	m.plans = map[string]operationPlan{}
	m.mu.Unlock()
	m.history.stop()
	// Keep only the tombstone; output and session snapshots are released.
	m.mu.Lock()
	m.jobs = map[string]*operationJob{}
	m.mu.Unlock()
}

func operationsLoad(dir, name string, limit int64, target any) error {
	f, err := os.Open(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errors.New("本地数据超出大小限制")
	}
	return json.Unmarshal(data, target)
}
func operationText(name, body string) error {
	if !utf8.ValidString(name) || !utf8.ValidString(body) || strings.TrimSpace(name) == "" || len(name) > 160 || strings.ContainsAny(name, "\x00\r\n") || strings.TrimSpace(body) == "" || len(body) > operationsScriptLimit || strings.ContainsRune(body, 0) {
		return errors.New("名称须为1至160字节，脚本须为1至64KiB且不含NUL")
	}
	return nil
}
func (a *Application) OperationScripts() ([]OperationScript, error) {
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	user, err := a.operationScriptsLocked()
	if err != nil {
		return nil, err
	}
	return append(builtinOperationScripts(), user...), nil
}
func (a *Application) operationScriptsLocked() ([]OperationScript, error) {
	list := []OperationScript{}
	if err := operationsLoad(a.dir, "operations-scripts.json", 10<<20, &list); err != nil {
		return nil, err
	}
	if len(list) > 100 {
		return nil, errors.New("脚本库超过100项")
	}
	seen := map[string]bool{}
	user := make([]OperationScript, 0, len(list))
	for _, s := range list {
		if isBuiltinOperationScript(s.ID) {
			continue
		}
		if len(s.ID) != 32 || seen[s.ID] {
			return nil, errors.New("脚本库ID无效")
		}
		seen[s.ID] = true
		s.Builtin = false
		if err := operationText(s.Name, s.Body); err != nil {
			return nil, err
		}
		user = append(user, s)
	}
	return user, nil
}
func (a *Application) SaveOperationScript(script OperationScript) (OperationScript, error) {
	if err := operationText(script.Name, script.Body); err != nil {
		return script, err
	}
	if isBuiltinOperationScript(script.ID) {
		return script, errors.New("内置脚本不能修改，请另存为新脚本")
	}
	script.Builtin = false
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return script, errors.New("应用正在退出")
	}
	list, err := a.operationScriptsLocked()
	if err != nil {
		return script, err
	}
	found := false
	if script.ID == "" {
		if len(list) >= 100 {
			return script, errors.New("最多保存100个脚本")
		}
		script.ID = operationID()
		list = append(list, script)
		found = true
	} else {
		for i := range list {
			if list[i].ID == script.ID {
				list[i] = script
				found = true
				break
			}
		}
	}
	if !found {
		return script, errors.New("脚本不存在")
	}
	return script, a.save("operations-scripts.json", list)
}
func (a *Application) DeleteOperationScript(id string) error {
	if isBuiltinOperationScript(id) {
		return errors.New("内置脚本不能删除")
	}
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return errors.New("应用正在退出")
	}
	list, err := a.operationScriptsLocked()
	if err != nil {
		return err
	}
	for i, s := range list {
		if s.ID == id {
			return a.save("operations-scripts.json", append(list[:i], list[i+1:]...))
		}
	}
	return errors.New("脚本不存在")
}
func (a *Application) operationSession(id string) (*session, error) {
	if id == "" || len(id) > 256 {
		return nil, errors.New("会话ID无效")
	}
	v, ok := a.sessions.Load(id)
	if !ok {
		return nil, errors.New("会话未连接")
	}
	s := v.(*session)
	if s.shared || s.ended.Load() || s.client == nil {
		return nil, errors.New("只允许在线非容器主机会话")
	}
	return s, nil
}
func (a *Application) PrepareOperation(req OperationRequest) (OperationPreview, error) {
	var empty OperationPreview
	if err := operationText(req.Name, req.Body); err != nil {
		return empty, err
	}
	if len(req.Targets) < 1 || len(req.Targets) > operationsTargetLimit || req.TimeoutSeconds < 1 || req.TimeoutSeconds > 600 {
		return empty, fmt.Errorf("请选择1至%d台主机，超时范围1至600秒", operationsTargetLimit)
	}
	servers, err := a.Servers()
	if err != nil {
		return empty, err
	}
	targets := make([]OperationTarget, 0, len(req.Targets))
	sessions := make([]*session, 0, len(req.Targets))
	failures := []OperationCheck{}
	temporary := []string{}
	seen := map[*session]bool{}
	hosts := map[string]bool{}
	for _, t := range req.Targets {
		if t.ServerID == "" || hosts[t.ServerID] {
			a.closeTemporarySessions(temporary)
			return empty, errors.New("不能重复选择服务器")
		}
		hosts[t.ServerID] = true
		var config *Server
		for i := range servers {
			if servers[i].ID == t.ServerID {
				config = &servers[i]
				break
			}
		}
		if config == nil || config.Name != t.Name || config.Host != t.Host || config.User != t.User || config.Port != t.Port {
			a.closeTemporarySessions(temporary)
			return empty, errors.New("服务器配置已变更，请重新选择")
		}
		var s *session
		sessionID := t.SessionID
		if sessionID != "" {
			if live, err := a.operationSession(sessionID); err == nil && live.target.ID == config.ID && live.target.Host == config.Host && live.target.User == config.User && live.target.Port == config.Port {
				s = live
			}
		}
		if s == nil {
			live, id, created, err := a.openOperationSession(*config)
			if err != nil {
				failures = append(failures, OperationCheck{Target: t, Error: operationConnectError(err)})
				continue
			}
			s = live
			sessionID = id
			if created {
				temporary = append(temporary, id)
			}
		}
		if seen[s] {
			a.closeTemporarySessions(temporary)
			return empty, errors.New("不能重复选择服务器")
		}
		seen[s] = true
		t.SessionID = sessionID
		targets = append(targets, t)
		sessions = append(sessions, s)
	}
	if len(targets) == 0 {
		a.closeTemporarySessions(temporary)
		if len(failures) == 1 {
			return empty, errors.New(failures[0].Error)
		}
		return empty, errors.New("所选服务器均未能连接，请检查凭据后重试")
	}
	p := OperationPreview{Token: operationID(), Targets: targets, Failures: failures, Name: req.Name, Body: req.Body, TimeoutSeconds: req.TimeoutSeconds, ExpiresAt: time.Now().Add(2 * time.Minute).UnixMilli()}
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		a.closeTemporarySessions(temporary)
		return empty, errors.New("应用正在退出")
	}
	for k, v := range m.plans {
		if v.preview.ExpiresAt < time.Now().UnixMilli() {
			a.closeTemporarySessions(v.temporary)
			delete(m.plans, k)
		}
	}
	if len(m.plans) >= 20 {
		a.closeTemporarySessions(temporary)
		return empty, errors.New("待确认任务过多")
	}
	m.plans[p.Token] = operationPlan{preview: p, sessions: sessions, temporary: temporary}
	return p, nil
}
func (a *Application) StartOperation(token string, confirmed bool) (string, error) {
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || !confirmed {
		return "", errors.New("需要明确二次确认")
	}
	p, ok := m.plans[token]
	if !ok {
		return "", errors.New("确认快照不存在")
	}
	delete(m.plans, token)
	if p.preview.ExpiresAt < time.Now().UnixMilli() {
		a.closeTemporarySessions(p.temporary)
		return "", errors.New("确认已过期")
	}
	for i, t := range p.preview.Targets {
		s, err := a.operationSession(t.SessionID)
		if err != nil || s != p.sessions[i] {
			a.closeTemporarySessions(p.temporary)
			return "", errors.New("会话已变更，请重新确认")
		}
	}
	if len(m.jobs) >= operationsTaskLimit {
		var oldest string
		var stamp int64 = 1<<63 - 1
		for id, j := range m.jobs {
			if j.task.State == "finished" && j.task.CreatedAt < stamp {
				oldest = id
				stamp = j.task.CreatedAt
			}
		}
		if oldest == "" {
			a.closeTemporarySessions(p.temporary)
			return "", errors.New("任务队列已满")
		}
		delete(m.jobs, oldest)
	}
	ctx, cancel := context.WithCancel(m.ctx)
	id := operationID()
	job := &operationJob{task: OperationTask{ID: id, Name: p.preview.Name, Body: p.preview.Body, CreatedAt: time.Now().UnixMilli(), State: "running", Results: []OperationResult{}}, cancel: cancel, temporary: p.temporary}
	for _, t := range p.preview.Targets {
		job.task.Results = append(job.task.Results, OperationResult{Target: t, State: "queued"})
	}
	m.jobs[id] = job
	go a.executeOperation(m, ctx, job, p)
	return id, nil
}
func (a *Application) executeOperation(m *operationsManager, ctx context.Context, j *operationJob, p operationPlan) {
	var wg sync.WaitGroup
	for i, s := range p.sessions {
		wg.Add(1)
		go func(i int, s *session) {
			defer wg.Done()
			select {
			case m.slots <- struct{}{}:
			case <-ctx.Done():
				m.mu.Lock()
				j.task.Results[i].State = "cancelled"
				j.task.Results[i].FinishedAt = time.Now().UnixMilli()
				m.mu.Unlock()
				return
			}
			workerCtx, cancel := context.WithTimeout(ctx, time.Duration(p.preview.TimeoutSeconds)*time.Second)
			defer cancel()
			m.mu.Lock()
			j.task.Results[i].State = "running"
			j.task.Results[i].StartedAt = time.Now().UnixMilli()
			m.mu.Unlock()
			result := remote.Run(workerCtx, remote.Options{StdoutLimit: operationsOutputLimit, StderrLimit: operationsOutputLimit, Finished: func() { <-m.slots }}, func(c context.Context, out, stderr io.Writer) error {
				live := operationLiveOutput{manager: m, job: j, index: i}
				return m.run(c, s, p.preview.Body, io.MultiWriter(out, live), io.MultiWriter(stderr, live), func() bool {
					v, ok := a.sessions.Load(p.preview.Targets[i].SessionID)
					return ok && v == s && !s.ended.Load() && !s.shared
				})
			})
			state, msg := "succeeded", ""
			if result.Err != nil {
				state = "failed"
				msg = "SSH命令执行失败"
			}
			if result.Cause != nil {
				switch {
				case errors.Is(result.Cause, remote.ErrOverflow):
					state = "output_limit"
					msg = "输出达到上限，已关闭命令通道"
				case errors.Is(result.Cause, context.DeadlineExceeded):
					state = "timed_out"
					msg = "单机执行超时"
				default:
					state = "cancelled"
					msg = "任务已取消"
				}
			}
			m.mu.Lock()
			r := &j.task.Results[i]
			r.State = state
			r.Error = msg
			r.Output = strings.ToValidUTF8(r.Output, "�")
			r.FinishedAt = time.Now().UnixMilli()
			m.mu.Unlock()
		}(i, s)
	}
	wg.Wait()
	j.cancel()
	a.closeTemporarySessions(j.temporary)
	m.mu.Lock()
	j.task.State = "finished"
	m.mu.Unlock()
}
func (a *Application) OperationTasks() []OperationTask {
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range m.plans {
		if v.preview.ExpiresAt < time.Now().UnixMilli() {
			a.closeTemporarySessions(v.temporary)
			delete(m.plans, k)
		}
	}
	list := make([]OperationTask, 0, len(m.jobs))
	for _, j := range m.jobs {
		t := j.task
		t.Results = append([]OperationResult{}, t.Results...)
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt > list[j].CreatedAt })
	return list
}
func (a *Application) CancelOperation(id string) error {
	m := a.operations()
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return fmt.Errorf("任务不存在")
	}
	j.cancel()
	return nil
}
