package application

import (
	"context"
	"errors"
	"io"
	"serverbox/internal/remote"
	"strings"
	"testing"
	"time"
)

func TestServicesParse(t *testing.T) {
	rows, err := parseServices("sshd.service loaded active running Secure Shell\n● app@1.service loaded failed failed Worker 1\nmissing.service not-found inactive dead missing\n\n::files::\nsshd.service enabled enabled\napp@1.service static -\nold.service disabled enabled\nssh.service alias -\n")
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	if rows[0].State != "failed" || rows[0].Description != "Worker 1" || rows[1].State != "inactive" || rows[1].Boot != "disabled" || !rows[2].Protected || rows[2].Boot != "enabled" {
		t.Fatal(rows)
	}
	if _, err := parseServices("broken"); err == nil {
		t.Fatal("接受了残缺列表")
	}
}
func TestServicesCommands(t *testing.T) {
	a := new(Application)
	for _, name := range []string{"", ".service", "--help.service", "a.service\n", "a/b.service", "../a.service", "a;id.service", "a*.service", "$(id).service", "a.timer", "a b.service", strings.Repeat("a", 248) + ".service"} {
		if validService(name) {
			t.Errorf("接受了 %q", name)
		}
		if _, err := a.ServiceConfig("x", name); err == nil || err == serviceDisconnected {
			t.Fatal(name)
		}
		if _, err := a.StartServiceLogs("x", name); err == nil || err == serviceDisconnected {
			t.Fatal(name)
		}
	}
	for _, action := range []string{"start", "stop", "restart", "enable", "disable"} {
		cmd, err := serviceActionCommand("web@a-1.service", action)
		if err != nil || cmd != serviceCtl+action+" -- web@a-1.service" || strings.Contains(cmd, "sudo") || strings.Contains(cmd, "{{") {
			t.Fatal(cmd, err)
		}
		for _, name := range []string{"ssh.service", "sshd@1.service", "systemd-logind.service", "NetworkManager.service", "dbus.service", "firewalld.service"} {
			if err := a.ServiceAction("x", name, action); err != serviceProtected {
				t.Fatal(name, err)
			}
		}
	}
	for _, action := range []string{"kill", "restart;id", "enable --now", ""} {
		if _, err := serviceActionCommand("web.service", action); err == nil {
			t.Fatal(action)
		}
	}
	if err := checkServiceIdentity("web.service", "Id=web.service\nNames=web.service sshd.service"); err != serviceProtected {
		t.Fatal(err)
	}
	if err := checkServiceIdentity("web.service", "Id=other.service"); err == nil {
		t.Fatal("接受了别名")
	}
	if err := checkServiceIdentity("web.service", "Id=web.service\nNames=web.service"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ListServices("x"); err != serviceDisconnected {
		t.Fatal(err)
	}
}
func TestServicesOutputLimit(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	w := &remote.BoundedBuffer{Overflow: serviceOverflow, Cancel: cancel, Limit: 3}
	_, err := io.Copy(w, strings.NewReader("abcd"))
	if err != serviceOverflow || context.Cause(ctx) != serviceOverflow || w.Len() != 0 {
		t.Fatal(err)
	}
}
func TestServicesJournal(t *testing.T) {
	a, other := new(Application), new(Application)
	stopped := make(chan struct{})
	key, err := a.openServiceJournal(func(ctx context.Context, w io.Writer) error {
		defer close(stopped)
		if _, err := w.Write([]byte("log")); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopServiceLogs(key)
	other.StopServiceLogs(key)
	if _, err := other.ReadServiceLogs(key); err == nil {
		t.Fatal("跨应用读取")
	}
	if text, err := a.ReadServiceLogs(key); err != nil || text != "bG9n" {
		t.Fatal(text, err)
	}
	v, _ := a.serviceJournals.Load(key)
	v.(*serviceJournal).idle.Reset(time.Millisecond)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("失活未取消")
	}
	if _, err := a.ReadServiceLogs(key); err == nil {
		t.Fatal("未释放")
	}
}
func TestServicesJournalFailure(t *testing.T) {
	a := new(Application)
	failure := errors.New("模拟退出")
	key, err := a.openServiceJournal(func(ctx context.Context, w io.Writer) error { return failure })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ReadServiceLogs(key); err != failure {
		t.Fatal(err)
	}
	if _, ok := a.serviceJournals.Load(key); ok {
		t.Fatal("异常退出未释放")
	}
}
