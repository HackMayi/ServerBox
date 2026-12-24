package application

import (
	"context"
	"encoding/base64"
	"io"
	"strings"
	"testing"
	"time"
)

func TestLogCommand(t *testing.T) {
	for _, id := range []string{"", "abc", "abc123;id", "0123\n", "--help", "$(id)", strings.Repeat("a", 65)} {
		if _, err := logCommand(id, 100, false); err == nil {
			t.Fatalf("accepted %q", id)
		}
	}
	for _, n := range []int{-1, 2001} {
		if _, err := logCommand("abcd12345678", n, true); err == nil {
			t.Fatalf("accepted %d", n)
		}
	}
	cmd, err := logCommand("abcd12345678", 0, true)
	if err != nil || cmd != "exec docker logs --follow --tail 0 --timestamps abcd12345678 2>&1" {
		t.Fatal(cmd, err)
	}
	if cmd, err := logCommand(strings.Repeat("b", 64), 2000, false); err != nil || strings.Contains(cmd, "timestamps") {
		t.Fatal(cmd, err)
	}
	if _, err := new(Application).StartLogs("missing", "abcd", 50, false); err == nil {
		t.Fatal("accepted missing session")
	}
}

func TestLogStream(t *testing.T) {
	a := new(Application)
	want := strings.Repeat("日志内容\n", 6000)
	key, err := a.openLogStream(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, want)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopLogs(key)
	new(Application).StopLogs(key)
	var got strings.Builder
	for {
		chunk, err := a.ReadLogs(key)
		if err != nil {
			t.Fatal(err)
		}
		if chunk == "" {
			break
		}
		data, err := base64.StdEncoding.DecodeString(chunk)
		if err != nil || len(data) > 32768 {
			t.Fatal("invalid chunk")
		}
		got.Write(data)
	}
	if got.String() != want {
		t.Fatal("corrupt output")
	}
	if _, ok := a.logStreams.Load(key); ok {
		t.Fatal("stream retained after EOF")
	}
}

func TestLogLimitAndCancel(t *testing.T) {
	a := new(Application)
	done := make(chan struct{}, logMaxStreams)
	run := func(ctx context.Context, w io.Writer) error {
		<-ctx.Done()
		done <- struct{}{}
		return nil
	}
	until := time.Now().Add(time.Second)
	for len(a.logSlots) != 0 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	var keys []string
	for i := 0; i < logMaxStreams; i++ {
		key, err := a.openLogStream(run)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
		defer a.StopLogs(key)
	}
	if len(keys) == 0 {
		t.Fatal("no slot available")
	}
	if key, err := a.openLogStream(run); err == nil {
		a.StopLogs(key)
		t.Fatal("limit bypassed")
	}
	readDone := make(chan struct{})
	go func() { a.ReadLogs(keys[0]); close(readDone) }()
	for _, key := range keys {
		a.StopLogs(key)
		a.StopLogs(key)
	}
	deadline := time.After(2 * time.Second)
	for range keys {
		select {
		case <-done:
		case <-deadline:
			t.Fatal("worker not cancelled")
		}
	}
	select {
	case <-readDone:
	case <-deadline:
		t.Fatal("reader blocked")
	}
}
