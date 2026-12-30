package application

import (
	"context"
	"serverbox/internal/remote"
	"strings"
	"testing"
)

func TestProcessesSnapshot(t *testing.T) {
	const row = "321 12345 1 1000 demo 3.4 0.1 1234 67 Sl worker pool\n"
	ps, err := parseProcesses([]byte(row + "1 12 0 0 root 0.0 0.2 500 120 S systemd\n"))
	if err != nil || len(ps) != 2 || ps[0].Name != "worker pool" || ps[0].CPU != 3.4 || ps[0].Protected || !ps[1].Protected {
		t.Fatal(ps, err)
	}
	for _, pid := range []string{"-1", "0", "+2", "01", "3;id", "4194305", "1.5"} {
		if _, err := parseProcesses([]byte(pid + row[3:])); err == nil {
			t.Fatal(pid)
		}
	}
	if _, err := parseProcesses([]byte(strings.Repeat(row, 5001))); err != processLimit {
		t.Fatal(err)
	}
	if _, err := parseProcesses([]byte(strings.Replace(row, "3.4", "NaN", 1))); err == nil {
		t.Fatal("NaN")
	}
}

func TestProcessesSignalGuard(t *testing.T) {
	p := ProcessInfo{PID: 321, PPID: 1, UID: 1000, Name: "x';exit", Start: "456", State: "S"}
	for _, sig := range []string{"TERM", "KILL"} {
		cmd, err := processCommand(p, sig, true)
		if err != nil || strings.Contains(cmd, p.Name) || !strings.HasSuffix(cmd, " "+sig) || !strings.Contains(cmd, "pidfd_send_signal") || strings.Contains(cmd, "os.kill(") {
			t.Fatal(err)
		}
	}
	deny := func(p ProcessInfo, s string, confirmed bool) {
		t.Helper()
		if cmd, err := processCommand(p, s, confirmed); err == nil || cmd != "" {
			t.Fatalf("accepted %+v %s", p, s)
		}
	}
	deny(p, "TERM", false)
	deny(p, "HUP", true)
	deny(p, "TERM; id", true)
	for _, pid := range []int{-2, 0, 1, 2, maxProcessID + 1} {
		bad := p
		bad.PID = pid
		deny(bad, "TERM", true)
	}
	for _, name := range []string{"sshd", "sshd-session", "systemd", "init", "dropbear", "kthreadd"} {
		bad := p
		bad.Name = name
		deny(bad, "KILL", true)
	}
	for _, start := range []string{"", "0", "-2", "3;true", "123 4"} {
		bad := p
		bad.Start = start
		deny(bad, "TERM", true)
	}
}

func TestProcessesPorts(t *testing.T) {
	ports, err := parsePorts([]byte(`tcp LISTEN 0 128 [::]:443 [::]:* users:(("web",pid=5,fd=3),("web",pid=5,fd=4),("web",pid=6,fd=4))
udp UNCONN 12 0 127.0.0.53%lo:53 0.0.0.0:*
tcp LISTEN 0 4096 *:80 *:*
tcp LISTEN 0 128 [2001:db8::5]:22 [::]:*
`))
	if err != nil || len(ports) != 4 || ports[0].Host != "::1" || len(ports[0].Owners) != 2 || ports[0].Owners[1].PID != 6 || ports[1].Port != 53 || ports[1].Recv != 12 || len(ports[1].Owners) != 0 || ports[2].Host != "127.0.0.1" || ports[3].Host != "2001:db8::5" {
		t.Fatal(ports, err)
	}
	for _, endpoint := range []string{"*:0", "*:65536", "host:80", "*:80;id"} {
		if _, err := parsePorts([]byte("tcp LISTEN 0 0 " + endpoint + " *:*")); err == nil {
			t.Fatal(endpoint)
		}
	}
}
func TestProcessDetailParse(t *testing.T) {
	d, err := parseProcessDetail([]byte("exe=/usr/sbin/nginx\ncwd=/\ncgroup=/system.slice/nginx.service\nthreads=2\nnice=0\npriority=20\nfd=12\nvsz=12345\nswap=0\n"))
	if err != nil || d.Exe != "/usr/sbin/nginx" || d.Cwd != "/" || d.Threads != 2 || d.FD != 12 || d.VSZ != 12345 {
		t.Fatal(d, err)
	}
	for _, raw := range []string{"", "exe=/bin/sh\n", "exe=/bin/sh\ncwd=/\ncgroup=/\nthreads=1\nnice=0\npriority=20\nfd=1\nvsz=1\nswap=0\nextra=1\n", "exe=/bin/sh\ncwd=/\ncgroup=/\nthreads=-1\nnice=0\npriority=20\nfd=1\nvsz=1\nswap=0\n"} {
		if _, err := parseProcessDetail([]byte(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	if _, err := new(Application).ProcessDetail("missing", 12, "34"); err == nil {
		t.Fatal("missing session")
	}
	if _, err := new(Application).ProcessDetail("missing", 0, "34"); err == nil {
		t.Fatal("invalid pid")
	}
}

func TestProcessesLimits(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	b := remote.BoundedBuffer{Overflow: processLimit, Limit: 3, Cancel: cancel}
	b.Write([]byte("abc"))
	_, err := b.Write([]byte("x"))
	if err != processLimit || context.Cause(ctx) != processLimit || b.String() != "abc" {
		t.Fatal(err)
	}
	a := new(Application)
	if _, err := a.ListPorts("missing"); err == nil {
		t.Fatal("missing session")
	}
}
