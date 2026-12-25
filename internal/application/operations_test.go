package application

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func operationTestApp(t *testing.T) *Application {
	t.Helper()
	a := &Application{dir: t.TempDir()}
	t.Cleanup(func() { a.stopOperations(); operationManagers.Delete(a) })
	return a
}
func TestOperationScriptsBoundedCRUD(t *testing.T) {
	a := operationTestApp(t)
	s, err := a.SaveOperationScript(OperationScript{Name: "检查", Body: "echo ok"})
	if err != nil {
		t.Fatal(err)
	}
	s.Body = "echo edited"
	if _, err = a.SaveOperationScript(s); err != nil {
		t.Fatal(err)
	}
	list, err := a.OperationScripts()
	if err != nil {
		t.Fatal(err)
	}
	var saved *OperationScript
	for i := range list {
		if list[i].ID == s.ID {
			saved = &list[i]
		}
	}
	if saved == nil || saved.Body != s.Body || saved.Builtin {
		t.Fatalf("%v %v", list, err)
	}
	if len(list) < 2 || !list[0].Builtin || list[0].Name != "磁盘空间分析" {
		t.Fatalf("missing builtin disk script: %v", list)
	}
	if _, err = a.SaveOperationScript(OperationScript{Name: "x", Body: strings.Repeat("a", operationsScriptLimit+1)}); err == nil {
		t.Fatal("accepted oversized script")
	}
	if err = a.DeleteOperationScript(s.ID); err != nil {
		t.Fatal(err)
	}
	if len(a.OperationTasks()) != 0 {
		t.Fatal("saving executed a task")
	}
}
func TestBuiltinDiskScriptProtected(t *testing.T) {
	a := operationTestApp(t)
	list, err := a.OperationScripts()
	if err != nil || len(list) != 1 || !list[0].Builtin || list[0].ID != builtinDiskScriptID {
		t.Fatalf("%v %v", list, err)
	}
	if err := operationText(list[0].Name, list[0].Body); err != nil {
		t.Fatal(err)
	}
	if _, err = a.SaveOperationScript(list[0]); err == nil {
		t.Fatal("builtin script overwritten")
	}
	if err = a.DeleteOperationScript(builtinDiskScriptID); err == nil {
		t.Fatal("builtin script deleted")
	}
}
func TestOperationValidation(t *testing.T) {
	a := operationTestApp(t)
	for _, r := range []OperationRequest{{Name: "x", Body: "true", TimeoutSeconds: 30}, {Name: "x", Body: "true", TimeoutSeconds: 601, Targets: []OperationTarget{{SessionID: "x"}}}, {Name: "x", Body: "\x00", TimeoutSeconds: 1, Targets: []OperationTarget{{SessionID: "x"}}}} {
		if _, err := a.PrepareOperation(r); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	a.sessions.Store("container", &session{shared: true, client: &ssh.Client{}})
	if _, err := a.operationSession("container"); err == nil {
		t.Fatal("container accepted")
	}
	if _, err := a.StartOperation("missing", false); err == nil {
		t.Fatal("unconfirmed task accepted")
	}
}
func TestOperationConcurrencyCancelAndOutput(t *testing.T) {
	a := operationTestApp(t)
	m := a.operations()
	var active, peak atomic.Int32
	gate := make(chan struct{})
	m.run = func(ctx context.Context, _ *session, _ string, out, stderr io.Writer, _ func() bool) error {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		select {
		case <-gate:
			_, err := io.WriteString(out, "ok")
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p := operationPlan{preview: OperationPreview{Name: "test", Body: "never executed", TimeoutSeconds: 10, ExpiresAt: time.Now().Add(time.Minute).UnixMilli()}}
	for range 10 {
		p.sessions = append(p.sessions, &session{})
		p.preview.Targets = append(p.preview.Targets, OperationTarget{SessionID: operationID()})
	}
	ctx, cancel := context.WithCancel(m.ctx)
	j := &operationJob{cancel: cancel, task: OperationTask{State: "running", Results: make([]OperationResult, 10)}}
	done := make(chan struct{})
	go func() { a.executeOperation(m, ctx, j, p); close(done) }()
	deadline := time.After(2 * time.Second)
	for peak.Load() < 3 {
		select {
		case <-deadline:
			t.Fatal("workers did not start")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancel blocked")
	}
	if peak.Load() > 3 {
		t.Fatal("exceeded concurrency")
	}
	for _, r := range j.task.Results {
		if r.State != "cancelled" {
			t.Fatalf("state %s", r.State)
		}
	}
	m.run = func(_ context.Context, _ *session, _ string, out, stderr io.Writer, _ func() bool) error {
		_, err := io.WriteString(out, strings.Repeat("x", operationsOutputLimit+1))
		return err
	}
	ctx, cancel = context.WithCancel(m.ctx)
	defer cancel()
	p.sessions = p.sessions[:1]
	p.preview.Targets = p.preview.Targets[:1]
	j = &operationJob{cancel: cancel, task: OperationTask{Results: make([]OperationResult, 1)}}
	a.executeOperation(m, ctx, j, p)
	if j.task.Results[0].State != "output_limit" {
		t.Fatalf("%+v", j.task.Results[0])
	}
}
func TestOperationSnapshotReplacementAndExpiry(t *testing.T) {
	a := operationTestApp(t)
	m := a.operations()
	s := &session{client: &ssh.Client{}}
	a.sessions.Store("s", s)
	p := OperationPreview{Token: "token", Targets: []OperationTarget{{SessionID: "s"}}, ExpiresAt: time.Now().Add(time.Minute).UnixMilli()}
	m.plans[p.Token] = operationPlan{preview: p, sessions: []*session{s}}
	a.sessions.Store("s", &session{client: &ssh.Client{}})
	if _, err := a.StartOperation("token", true); err == nil {
		t.Fatal("replaced session accepted")
	}
	p.ExpiresAt = 1
	m.plans[p.Token] = operationPlan{preview: p}
	if _, err := a.StartOperation("token", true); err == nil {
		t.Fatal("expired snapshot accepted")
	}
}
func TestPrepareOperationChecksOfflineHosts(t *testing.T) {
	a := operationTestApp(t)
	live := Server{ID: "live", Name: "live", Host: "127.0.0.1", User: "tester", Port: 22}
	offline := Server{ID: "offline", Name: "offline", Host: "bad host", User: "tester", Port: 22}
	if err := a.Save([]Server{live, offline}); err != nil {
		t.Fatal(err)
	}
	sess := &session{target: live, client: &ssh.Client{}}
	a.sessions.Store("live-session", sess)
	target := func(s Server, sessionID string) OperationTarget {
		return OperationTarget{SessionID: sessionID, ServerID: s.ID, Name: s.Name, Host: s.Host, User: s.User, Port: s.Port}
	}
	preview, err := a.PrepareOperation(OperationRequest{Name: "磁盘", Body: "df -h", TimeoutSeconds: 30, Targets: []OperationTarget{target(live, ""), target(offline, "")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Targets) != 1 || preview.Targets[0].SessionID != "live-session" || preview.Targets[0].ServerID != live.ID {
		t.Fatalf("live reuse failed: %+v", preview)
	}
	if len(preview.Failures) != 1 || preview.Failures[0].Target.ServerID != offline.ID || preview.Failures[0].Error == "" {
		t.Fatalf("offline failure missing: %+v", preview.Failures)
	}
	if _, err = a.PrepareOperation(OperationRequest{Name: "磁盘", Body: "df -h", TimeoutSeconds: 30, Targets: []OperationTarget{target(offline, "")}}); err == nil {
		t.Fatal("all offline hosts accepted")
	}
}
func TestOperationsStopPreventsRestart(t *testing.T) {
	a := operationTestApp(t)
	a.stopOperations()
	if _, err := a.SaveOperationScript(OperationScript{Name: "x", Body: "true"}); err == nil {
		t.Fatal("stopped manager restarted")
	}
	if _, err := a.StartOperation("x", true); err == nil {
		t.Fatal("stopped task accepted")
	}
	if !errors.Is(a.operations().ctx.Err(), context.Canceled) {
		t.Fatal("context remains live")
	}
}
