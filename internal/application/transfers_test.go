package application

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTransferDropGrant(t *testing.T) {
	a := new(Application)
	paths := []string{"original"}
	token := a.issueTransferDrop(paths)
	paths[0] = "changed"
	got, err := a.takeTransferDrop(token)
	if err != nil || len(got) != 1 || got[0] != "original" {
		t.Fatal(got, err)
	}
	if _, err = a.takeTransferDrop(token); err == nil {
		t.Fatal("token reused")
	}
	a.transferDrops.Store(token, transferDrop{a, paths, time.Now().Add(-time.Second)})
	if _, err = a.takeTransferDrop(token); err == nil {
		t.Fatal("expired token")
	}
	if _, err = a.takeTransferDrop(`C:\private.txt`); err == nil {
		t.Fatal("raw path accepted")
	}
	if _, err = newTransferJob("/", t.TempDir(), true); err == nil {
		t.Fatal("directory accepted")
	}
}

func TestTransferCancelCleanup(t *testing.T) {
	for _, short := range []bool{false, true} {
		f, err := os.CreateTemp(t.TempDir(), "partial")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		err = transferCopy(ctx, f, bytes.NewReader(make([]byte, 65536)), 65537, func(done, total int64) {
			if !short && done > 0 {
				cancel()
			}
		}, func() error { return os.Remove(f.Name()) })
		cancel()
		if err == nil || (!short && !errors.Is(err, context.Canceled)) {
			t.Fatal(err)
		}
		if _, err = os.Stat(f.Name()); !os.IsNotExist(err) {
			t.Fatal("partial file retained", err)
		}
	}
}

func TestTransferQueuedActions(t *testing.T) {
	s, _ := loopbackSFTP(t)
	a := new(Application)
	a.sessions.Store("tab", s)
	j := &transferJob{TransferTask: TransferTask{ID: "task", State: "queued"}}
	q := &transferQueue{jobs: []*transferJob{j}, pending: []*transferJob{j}}
	a.transferQueues.Store(s, q)
	t.Cleanup(func() { a.transferQueues.Delete(s) })
	checkSFTP(t, a.SFTPTaskAction("tab", j.ID, "cancel"))
	if j.State != "cancelled" {
		t.Fatal(j.State)
	}
	checkSFTP(t, a.SFTPTaskAction("tab", j.ID, "retry"))
	if j.State != "queued" || len(q.pending) != 1 {
		t.Fatal("retry duplicated queued job")
	}
	a.sessions.Store("tab", &session{client: s.client})
	if len(a.SFTPTasks("tab")) != 0 || a.SFTPTaskAction("tab", j.ID, "cancel") == nil {
		t.Fatal("replacement session inherited transfer access")
	}
}

func TestTransferBatch(t *testing.T) {
	s, _ := loopbackSFTP(t)
	a := new(Application)
	a.sessions.Store("tab", s)
	source, dest := t.TempDir(), t.TempDir()
	data := bytes.Repeat([]byte("abc"), 50000)
	files := []string{filepath.Join(source, "alpha"), filepath.Join(source, "empty")}
	output := []string{filepath.Join(dest, "alpha"), filepath.Join(dest, "empty")}
	checkSFTP(t, os.WriteFile(files[0], data, 0600))
	checkSFTP(t, os.WriteFile(files[1], nil, 0600))
	enqueue := func(paths []string, upload bool) {
		t.Helper()
		n, err := a.enqueueTransfers("tab", s, "/", paths, upload)
		checkSFTP(t, err)
		if n != len(paths) {
			t.Fatal(n)
		}
	}
	wait := func(index int, state string) TransferTask {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			task := a.SFTPTasks("tab")[index]
			if task.State == state {
				return task
			}
			if time.Now().After(deadline) || task.State == "failed" || task.State == "done" {
				t.Fatalf("want %s, got %+v", state, task)
			}
			time.Sleep(time.Millisecond * 10)
		}
	}
	enqueue(files, true)
	wait(0, "done")
	wait(1, "done")
	checkSFTP(t, os.WriteFile(files[0], []byte("changed"), 0600))
	enqueue(files[:1], true)
	wait(2, "failed")
	checkSFTP(t, os.WriteFile(output[0], []byte("keep"), 0600))
	enqueue(output, false)
	failed := wait(3, "failed")
	wait(4, "done")
	got, err := os.ReadFile(output[0])
	checkSFTP(t, err)
	if string(got) != "keep" {
		t.Fatal("overwritten")
	}
	checkSFTP(t, os.Remove(output[0]))
	checkSFTP(t, a.SFTPTaskAction("tab", failed.ID, "retry"))
	if task := wait(3, "done"); task.Done != int64(len(data)) || task.Total != task.Done {
		t.Fatal(task)
	}
	got, err = os.ReadFile(output[0])
	checkSFTP(t, err)
	if !bytes.Equal(got, data) {
		t.Fatal("content mismatch")
	}
	checkSFTP(t, a.SFTPTaskAction("tab", "", "clear"))
	if len(a.SFTPTasks("tab")) != 0 {
		t.Fatal("history retained")
	}
}
