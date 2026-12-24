package application

import (
	"context"
	"io"
	"net"
	"testing"
)

func TestCloseSessionCleansOwnedResourcesOnly(t *testing.T) {
	a := New(t.TempDir())
	b := New(t.TempDir())
	s := &session{}
	other := &session{}
	a.sessions.Store("tab", s)
	b.sessions.Store("tab", other)
	run := func(ctx context.Context, _ io.Writer) error { <-ctx.Done(); return ctx.Err() }
	key, err := a.openSessionLogStream(s, run)
	if err != nil {
		t.Fatal(err)
	}
	journal, err := a.openSessionServiceJournal(s, run)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := b.openSessionLogStream(other, run)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown(context.Background())
	cancelled := false
	q := &transferQueue{jobs: []*transferJob{{cancel: func() { cancelled = true }}}}
	a.transferQueues.Store(s, q)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	tunnel := &localTunnel{Listener: listener, registry: &a.tunnels, ctx: ctx, cancel: cancel, clients: make(map[net.Conn]bool)}
	a.tunnels.sets[s] = &tunnelSet{app: a, runs: map[int]*localTunnel{1: tunnel}}
	a.Close("tab")
	if _, ok := a.logStreams.Load(key); ok {
		t.Fatal("log retained")
	}
	if _, ok := a.serviceJournals.Load(journal); ok {
		t.Fatal("journal retained")
	}
	if _, ok := a.transferQueues.Load(s); ok || !cancelled || !q.closed {
		t.Fatal("queue retained")
	}
	if len(a.tunnels.sets) != 0 || ctx.Err() == nil {
		t.Fatal("tunnel retained")
	}
	if _, ok := b.logStreams.Load(foreign); !ok || other.ended.Load() {
		t.Fatal("cross-instance cleanup")
	}
	if _, ok := b.sessions.Load("tab"); !ok {
		t.Fatal("foreign session removed")
	}
}

func TestShutdownClearsApplicationStateAndIsIdempotent(t *testing.T) {
	a := New(t.TempDir())
	a.sessions.Store("tab", &session{})
	token := a.issueTransferDrop([]string{"local.txt"})
	a.backupPending.plan = &backupPlan{app: a}
	a.Shutdown(context.Background())
	a.Shutdown(context.Background())
	if _, ok := a.sessions.Load("tab"); ok {
		t.Fatal("session retained")
	}
	if _, err := a.takeTransferDrop(token); err == nil {
		t.Fatal("drop retained")
	}
	if a.backupPending.plan != nil {
		t.Fatal("preview retained")
	}
}
