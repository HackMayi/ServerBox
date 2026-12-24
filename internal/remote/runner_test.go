package remote

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

func TestBoundedBufferRejectsWholeWrite(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	overflow := errors.New("business limit")
	b := &BoundedBuffer{Limit: 3, Cancel: cancel, Overflow: overflow}
	if n, err := b.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := b.Write([]byte("d")); n != 0 || err != overflow {
		t.Fatal(n, err)
	}
	if b.String() != "abc" || context.Cause(ctx) != overflow {
		t.Fatal(b.String(), context.Cause(ctx))
	}
	snapshot := b.Bytes()
	snapshot[0] = 'z'
	if b.String() != "abc" {
		t.Fatal("mutable snapshot")
	}
}

func TestRunTimeoutRetainsQuotaUntilWorkerReturns(t *testing.T) {
	slots := make(chan struct{}, 1)
	release := make(chan struct{})
	finished := make(chan struct{})
	busy := errors.New("busy")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	result := Run(ctx, Options{Slots: slots, Busy: busy, Finished: func() { close(finished) }}, func(context.Context, io.Writer, io.Writer) error { <-release; return nil })
	if result.Cause != context.DeadlineExceeded {
		t.Fatal(result)
	}
	if r := Run(context.Background(), Options{Slots: slots, Busy: busy}, nil); r.Err != busy {
		t.Fatal(r)
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("worker retained")
	}
	// Finished runs before the worker publishes completion; quota is released by its defer.
	deadline := time.Now().Add(time.Second)
	for len(slots) != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(slots) != 0 {
		t.Fatal("quota leaked")
	}
}

func TestRunCapturesErrorsAndOverflow(t *testing.T) {
	commandErr := errors.New("exit")
	r := Run(context.Background(), Options{StdoutLimit: 3, StderrLimit: 3}, func(_ context.Context, out, stderr io.Writer) error {
		out.Write([]byte("out"))
		stderr.Write([]byte("err"))
		return commandErr
	})
	if string(r.Stdout) != "out" || string(r.Stderr) != "err" || r.Err != commandErr || r.Cause != nil {
		t.Fatal(r)
	}
	r = Run(context.Background(), Options{StdoutLimit: 1}, func(_ context.Context, out, _ io.Writer) error { _, err := out.Write([]byte("xx")); return err })
	if r.Cause != ErrOverflow {
		t.Fatal(r)
	}
}
