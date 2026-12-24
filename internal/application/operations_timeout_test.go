package application

import (
	"context"
	"io"
	"testing"
	"time"
)

func TestOperationTimeoutPreservesOutput(t *testing.T) {
	a := operationTestApp(t)
	m := a.operations()
	m.run = func(ctx context.Context, _ *session, _ string, out, stderr io.Writer, _ func() bool) error {
		if _, err := io.WriteString(out, "partial output"); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	defer cancel()
	p := operationPlan{preview: OperationPreview{Body: "not run remotely", TimeoutSeconds: 1, Targets: []OperationTarget{{SessionID: "fake"}}}, sessions: []*session{{}}}
	j := &operationJob{cancel: cancel, task: OperationTask{Results: make([]OperationResult, 1)}}
	a.executeOperation(m, ctx, j, p)
	if j.task.Results[0].State != "timed_out" || j.task.Results[0].Output != "partial output" {
		t.Fatalf("%+v", j.task.Results[0])
	}
}

func TestOperationPendingQuotaRetainedUntilWorkerReturns(t *testing.T) {
	a := operationTestApp(t)
	m := a.operations()
	gate := make(chan struct{})
	started := make(chan struct{}, 3)
	m.run = func(context.Context, *session, string, io.Writer, io.Writer, func() bool) error {
		started <- struct{}{}
		<-gate
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	p := operationPlan{preview: OperationPreview{TimeoutSeconds: 10, Targets: make([]OperationTarget, 3)}, sessions: []*session{{}, {}, {}}}
	j := &operationJob{cancel: cancel, task: OperationTask{Results: make([]OperationResult, 3)}}
	done := make(chan struct{})
	go func() { a.executeOperation(m, ctx, j, p); close(done) }()
	for range 3 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("worker did not start")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("snapshot blocked on worker")
	}
	if len(m.slots) != 3 {
		t.Fatal("cancel freed channel quota prematurely")
	}
	close(gate)
	deadline := time.Now().Add(time.Second)
	for len(m.slots) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(m.slots) != 0 {
		t.Fatal("worker quota leaked")
	}
}
