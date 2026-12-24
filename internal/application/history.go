package application

import (
	"context"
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

	"serverbox/internal/remote"
)

const historyDayLimit = 512 << 10
const historyDayRows = 1500

type HistoryRule struct {
	ID              string
	Target          OperationTarget
	IntervalSeconds int
	RetentionDays   int
	Enabled         bool
}
type HistoryPoint struct {
	RuleID          string
	At              int64
	Missing         string
	Load            []float64
	MemoryTotal     uint64
	MemoryAvailable uint64
	Disk            []uint64
	CPU             []uint64
}
type HistoryPage struct {
	Points  []HistoryPoint
	Before  int64
	HasMore bool
	Notice  string
}
type historyManager struct {
	mu      sync.Mutex
	app     *Application
	owner   *operationsManager
	rules   []HistoryRule
	loadErr error
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
	sample  func(context.Context, string) (map[string]any, error)
	slots   chan struct{}
}

func newHistoryManager(a *Application, m *operationsManager) *historyManager {
	h := &historyManager{app: a, owner: m, rules: []HistoryRule{}, slots: make(chan struct{}, 1)}
	h.loadErr = operationsLoad(a.dir, "operations-history-rules.json", 64<<10, &h.rules)
	if h.loadErr == nil {
		if len(h.rules) > 32 {
			h.loadErr = errors.New("监控规则超过32项")
		} else {
			seen := map[string]bool{}
			for _, r := range h.rules {
				if err := validateHistoryRule(r); err != nil || seen[r.ID] || len(r.ID) != 32 {
					h.loadErr = errors.New("监控规则文件无效")
					break
				}
				seen[r.ID] = true
			}
		}
	}
	h.sample = func(ctx context.Context, id string) (map[string]any, error) {
		s, err := a.operationSession(id)
		if err != nil {
			return nil, err
		}
		result := remote.Run(ctx, remote.Options{StdoutLimit: 512 << 10, StderrLimit: 4096, Slots: h.slots, Busy: errors.New("上次历史采样通道尚未结束")}, func(c context.Context, out, stderr io.Writer) error {
			return remote.Execute(c, s.client, metricsProbe, out, stderr, func() bool { v, ok := a.sessions.Load(id); return ok && v == s && !s.ended.Load() }, 0, nil)
		})
		if result.Err != nil || result.Cause != nil {
			return nil, errors.New("采样失败或超时")
		}
		return parseMetrics(string(result.Stdout))
	}
	return h
}
func validateHistoryRule(r HistoryRule) error {
	if r.IntervalSeconds != 30 && r.IntervalSeconds != 60 && r.IntervalSeconds != 300 {
		return errors.New("采样周期仅支持30/60/300秒")
	}
	if r.RetentionDays != 7 && r.RetentionDays != 30 && r.RetentionDays != 90 {
		return errors.New("保留天数仅支持7/30/90天")
	}
	if r.Target.SessionID == "" || len(r.Target.SessionID) > 256 || r.Target.ServerID == "" || len(r.Target.ServerID) > 256 || len(r.Target.Name) > 512 || len(r.Target.Host) > 512 || len(r.Target.User) > 256 || r.Target.Port < 1 || r.Target.Port > 65535 {
		return errors.New("监控目标无效")
	}
	return nil
}
func (a *Application) HistoryRules() ([]HistoryRule, error) {
	h := a.operations().history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.loadErr != nil {
		return nil, h.loadErr
	}
	h.startLocked()
	return append([]HistoryRule{}, h.rules...), nil
}
func (h *historyManager) startLocked() {
	if h.running || h.owner.ctx.Err() != nil || h.loadErr != nil {
		return
	}
	ctx, cancel := context.WithCancel(h.owner.ctx)
	h.cancel = cancel
	h.running = true
	h.done = make(chan struct{})
	go h.loop(ctx)
}
func (a *Application) SaveHistoryRule(r HistoryRule) (HistoryRule, error) {
	if err := validateHistoryRule(r); err != nil {
		return r, err
	}
	h := a.operations().history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.loadErr != nil {
		return r, h.loadErr
	}
	if h.owner.ctx.Err() != nil {
		return r, errors.New("应用正在退出")
	}
	if r.Enabled {
		if _, err := a.operationSession(r.Target.SessionID); err != nil {
			return r, err
		}
		servers, err := a.Servers()
		if err != nil {
			return r, err
		}
		valid := false
		for _, s := range servers {
			if s.ID == r.Target.ServerID && s.Host == r.Target.Host && s.Name == r.Target.Name && s.User == r.Target.User && s.Port == r.Target.Port {
				valid = true
			}
		}
		if !valid {
			return r, errors.New("服务器配置已变更")
		}
	}
	next := append([]HistoryRule{}, h.rules...)
	found := false
	if r.ID == "" {
		if len(next) >= 32 {
			return r, errors.New("最多32条监控规则")
		}
		r.ID = operationID()
		next = append(next, r)
		found = true
	} else {
		for i := range next {
			if next[i].ID == r.ID {
				next[i] = r
				found = true
			}
		}
	}
	if !found {
		return r, errors.New("规则不存在")
	}
	if err := a.save("operations-history-rules.json", next); err != nil {
		return r, err
	}
	h.rules = next
	h.startLocked()
	return r, nil
}
func (a *Application) DeleteHistoryRule(id string) error {
	h := a.operations().history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.loadErr != nil {
		return h.loadErr
	}
	for i, r := range h.rules {
		if r.ID == id {
			next := append([]HistoryRule{}, h.rules[:i]...)
			next = append(next, h.rules[i+1:]...)
			if err := a.save("operations-history-rules.json", next); err != nil {
				return err
			}
			h.rules = next
			return h.pruneLocked(time.Now())
		}
	}
	return errors.New("规则不存在")
}
func (h *historyManager) stop() {
	h.mu.Lock()
	cancel, done := h.cancel, h.done
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}
func (h *historyManager) loop(ctx context.Context) {
	defer close(h.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	due := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			h.mu.Lock()
			rules := append([]HistoryRule{}, h.rules...)
			h.mu.Unlock()
			active := map[string]bool{}
			for _, r := range rules {
				active[r.ID] = true
				if !r.Enabled || now.Before(due[r.ID]) {
					continue
				}
				due[r.ID] = now.Add(time.Duration(r.IntervalSeconds) * time.Second)
				if ctx.Err() != nil {
					return
				}
				h.collect(ctx, r, now)
			}
			for id := range due {
				if !active[id] {
					delete(due, id)
				}
			}
		}
	}
}
func (h *historyManager) collect(ctx context.Context, r HistoryRule, now time.Time) {
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	data, err := h.sample(c, r.Target.SessionID)
	p := HistoryPoint{RuleID: r.ID, At: now.UnixMilli()}
	if err != nil {
		p.Missing = "会话离线或采样失败"
	} else {
		p.Load, _ = data["load"].([]float64)
		p.MemoryTotal, _ = data["MemTotal"].(uint64)
		p.MemoryAvailable, _ = data["MemAvailable"].(uint64)
		p.Disk, _ = data["disk"].([]uint64)
		p.CPU, _ = data["cpu"].([]uint64)
		if len(p.Load) == 0 && p.MemoryTotal == 0 && len(p.CPU) == 0 {
			p.Missing = "未获取有效指标"
		}
	}
	if ctx.Err() != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, current := range h.rules {
		if current == r && current.Enabled {
			if err := h.appendLocked(p, now); err != nil {
				h.loadErr = fmt.Errorf("历史写入失败: %w", err)
			}
			return
		}
	}
}
func historyFile(t time.Time) string {
	return "operations-history-" + t.UTC().Format("2006-01-02") + ".json"
}
func (h *historyManager) appendLocked(p HistoryPoint, now time.Time) error {
	if err := h.pruneLocked(now); err != nil {
		return err
	}
	rows := []HistoryPoint{}
	if err := operationsLoad(h.app.dir, historyFile(now), historyDayLimit, &rows); err != nil {
		return err
	}
	rows = append(rows, p)
	if len(rows) > historyDayRows {
		rows = rows[len(rows)-historyDayRows:]
	}
	for len(rows) > 0 {
		encoded, err := json.MarshalIndent(rows, "", "  ")
		if err != nil {
			return err
		}
		if len(encoded) <= historyDayLimit {
			break
		}
		rows = rows[1:]
	}
	return h.app.save(historyFile(now), rows)
}
func (h *historyManager) pruneLocked(now time.Time) error {
	entries, err := os.ReadDir(h.app.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	retention := map[string]int{}
	for _, r := range h.rules {
		retention[r.ID] = r.RetentionDays
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "operations-history-") || e.Name() == "operations-history-rules.json" || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		date, err := time.Parse("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(e.Name(), "operations-history-"), ".json"))
		if err != nil {
			continue
		}
		path := filepath.Join(h.app.dir, e.Name())
		if date.Before(now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -89)) || date.After(now.UTC().Truncate(24*time.Hour)) {
			if err := os.Remove(path); err != nil {
				return err
			}
			continue
		}
		rows := []HistoryPoint{}
		if err := operationsLoad(h.app.dir, e.Name(), historyDayLimit, &rows); err != nil {
			return err
		}
		kept := rows[:0]
		for _, p := range rows {
			days := retention[p.RuleID]
			if days > 0 && p.At >= now.AddDate(0, 0, -days).UnixMilli() {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			if err := os.Remove(path); err != nil {
				return err
			}
		} else if len(kept) != len(rows) {
			if err := h.app.save(e.Name(), kept); err != nil {
				return err
			}
		}
	}
	return nil
}
func (a *Application) ReadHistory(ruleID string, before int64, limit int) (HistoryPage, error) {
	page := HistoryPage{Points: []HistoryPoint{}, Notice: "按日保留最多1500条，全局最多90日（约45MiB）；容量轮转可能早于保留期限。缺失未插值。"}
	if limit < 1 || limit > 500 || before < 0 {
		return page, errors.New("查询条数须为1至500，游标不得为负")
	}
	h := a.operations().history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.loadErr != nil {
		return page, h.loadErr
	}
	var rule *HistoryRule
	for i := range h.rules {
		if h.rules[i].ID == ruleID {
			rule = &h.rules[i]
			break
		}
	}
	if rule == nil {
		return page, errors.New("规则不存在")
	}
	now := time.Now()
	if err := h.pruneLocked(now); err != nil {
		return page, err
	}
	if before == 0 {
		before = now.UnixMilli() + 1
	}
	for day := 0; day < rule.RetentionDays; day++ {
		rows := []HistoryPoint{}
		if err := operationsLoad(a.dir, historyFile(now.AddDate(0, 0, -day)), historyDayLimit, &rows); err != nil {
			return page, err
		}
		for _, p := range rows {
			if p.RuleID == ruleID && p.At < before && p.At >= now.AddDate(0, 0, -rule.RetentionDays).UnixMilli() {
				page.Points = append(page.Points, p)
			}
		}
		if len(page.Points) > limit {
			break
		}
	}
	sort.Slice(page.Points, func(i, j int) bool { return page.Points[i].At > page.Points[j].At })
	if len(page.Points) > limit {
		page.HasMore = true
		page.Points = page.Points[:limit]
	}
	if len(page.Points) > 0 {
		page.Before = page.Points[len(page.Points)-1].At
	}
	return page, nil
}

// StartOperations resumes saved explicit monitoring rules after Startup sets up the application.
// It never creates SSH connections; stale session IDs produce missing samples.
func (a *Application) StartOperations() error { _, err := a.HistoryRules(); return err }
