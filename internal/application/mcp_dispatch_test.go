package application

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestMCPDispatchRejectsBeforeSession(t *testing.T) {
	version := strings.Repeat("0", 64)
	for _, tc := range []struct {
		tool  string
		grant MCPGrant
		args  map[string]any
	}{
		{"restart_service", MCPGrant{Service: "web.service"}, map[string]any{"target": "ssh.service"}},
		{"tail_log", MCPGrant{Container: "web"}, map[string]any{"source": "service", "target": "web"}},
		{"list_containers", MCPGrant{Container: "web;id"}, nil},
		{"list_services", MCPGrant{}, nil},
		{"find_deployment", MCPGrant{Directory: "/srv/web"}, map[string]any{"target": "../"}},
		{"read_file", MCPGrant{File: "/srv/web/data/records.json"}, map[string]any{"target": "/etc/passwd"}},
		{"read_file", mcpFullGrant(), map[string]any{"target": "/etc/passwd"}},
		{"list_dir", mcpFullGrant(), map[string]any{"target": "/etc"}},
		{"restart_service", mcpFullGrant(), map[string]any{"target": "ssh.service"}},
		{"list_containers", mcpFullGrant(), map[string]any{"target": "web;id"}},
		{"run_runbook", MCPGrant{Runbook: "reload-nginx"}, map[string]any{"target": "runbook"}},
		{"run_runbook", MCPGrant{Runbook: "id"}, map[string]any{"target": "id"}},
		{"run_runbook", MCPGrant{Runbook: "reload-nginx"}, map[string]any{"target": "reload-nginx", "command": "id"}},
		{"update_file", MCPGrant{File: "/etc/nginx/data/records.json"}, map[string]any{"target": "file", "text": "{}", "version": version}},
		{"update_file", MCPGrant{File: "/srv/app/data/package.json"}, map[string]any{"target": "file", "text": "{}", "version": version}},
		{"update_file", MCPGrant{File: "/srv/app/data/records.json"}, map[string]any{"target": "file", "text": "{}", "version": ""}},
	} {
		if _, err := mcpDispatch(context.Background(), nil, "test", tc.tool, tc.args, tc.grant); !errors.Is(err, mcpDenied) {
			t.Errorf("%s: %v", tc.tool, err)
		}
	}
}

func TestMCPDispatchReadablePaths(t *testing.T) {
	for _, file := range []string{"/srv/web/credentials.json", "/srv/secrets/data/records.json", "/srv/web/.ssh/id.txt", "/srv/web/../web/data.json", "/etc/shadow"} {
		if mcpReadableFile(file) {
			t.Errorf("accepted %s", file)
		}
	}
}

func TestMCPDispatchLogBounds(t *testing.T) {
	for _, v := range []any{math.NaN(), math.Inf(1), 0.0, -1.0, 1.5, 201.0, "10", nil} {
		if _, err := mcpArguments("tail_log", map[string]any{"lines": v}); err == nil {
			t.Errorf("accepted %v", v)
		}
	}
	p, err := mcpArguments("tail_log", map[string]any{"lines": json.Number("200")})
	if err != nil || p.lines != 200 {
		t.Fatal(p, err)
	}
	rows, err := mcpLogs(func(_ string, n int) (string, error) {
		if n != 64<<10 {
			t.Fatal(n)
		}
		return "ERROR Authorization: Bearer secret\nprivate-key\nmore", nil
	}, "", 2, "")
	if err != nil || strings.Join(rows, "|") != "ERROR [正文已脱敏]|[正文已脱敏]" {
		t.Fatal(rows, err)
	}
}

func TestMCPDispatchLogDiagnostics(t *testing.T) {
	const cmd = "fixed command"
	run := func(got string, _ int) (string, error) {
		if got != cmd {
			t.Fatal(got)
		}
		return "2026-12-29T08:01:02.120000+0800 private-host svc[22]: ERROR connection refused ECONNREFUSED status=503 Authorization: Bearer private-value\n2026-12-29T00:03:00Z WARN timed out token=private-value\nERROR ENOSPC", nil
	}
	for keyword, want := range map[string]string{"econnrefused": "2026-12-29T00:01:02.12Z ERROR connection refused ECONNREFUSED HTTP 503 [正文已脱敏]", "timed OUT": "2026-12-29T00:03:00Z WARN timed out [正文已脱敏]", "private-value": "", "private-host": "", "$(id)": "", "ENOSPC": ""} {
		p, err := mcpArguments("tail_log", map[string]any{"keyword": keyword})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := mcpLogs(run, cmd, 2, p.keyword)
		if err != nil || strings.Join(rows, "|") != want {
			t.Errorf("%q: %v, %v", keyword, rows, err)
		}
	}
}

func TestMCPDispatchTemporarySession(t *testing.T) {
	a := new(Application)
	s := &session{temporary: true, client: new(ssh.Client)}
	const id = "operation-fixture"
	a.sessions.Store(id, s)
	if got, err := a.serviceSession(id); err != nil || got != s {
		t.Fatalf("temporary session: %p, %v", got, err)
	}
	s.ended.Store(true)
	if _, err := a.serviceSession(id); err != serviceDisconnected {
		t.Fatal(err)
	}
}

func TestMCPDispatchCanceledCauseIsPrivate(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(errors.New("private-value"))
	if _, err := mcpDispatch(ctx, nil, "fixture", "server_snapshot", nil, MCPGrant{}); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestMCPDispatchValidOfflineRequests(t *testing.T) {
	g := MCPGrant{Service: "web.service", Container: "web", Directory: "/srv/app", File: "/srv/app/data/records.json", Runbook: "reload-nginx"}
	for tool, args := range map[string]map[string]any{"server_snapshot": nil, "list_processes": nil, "list_ports": nil, "list_services": nil, "list_containers": nil, "tail_log": {"source": "container", "target": "web"}, "find_deployment": {"keyword": "web"}, "list_dir": nil, "read_file": {"target": "file"}, "restart_service": {"target": "web.service"}, "update_file": {"target": "file", "text": "[]", "version": strings.Repeat("a", 64)}, "run_runbook": {"target": "reload-nginx"}} {
		if _, err := mcpDispatch(context.Background(), nil, "", tool, args, g); !errors.Is(err, serviceDisconnected) {
			t.Errorf("%s: %v", tool, err)
		}
	}
}

func TestMCPDispatchFullAccess(t *testing.T) {
	g := mcpFullGrant()
	roots, err := mcpDispatch(context.Background(), nil, "", "list_dir", nil, g)
	if err != nil {
		t.Fatal(err)
	}
	if got := roots.([]map[string]any); len(got) != 3 || got[0]["name"] != "/srv" {
		t.Fatalf("roots = %#v", roots)
	}
	for tool, args := range map[string]map[string]any{
		"list_services":   nil,
		"list_containers": nil,
		"list_dir":        {"target": "/srv/app"},
		"find_deployment": {"target": "/opt/app"},
		"read_file":       {"target": "/srv/app/data/records.json"},
		"update_file":     {"target": "/srv/app/data/records.json", "text": "[]", "version": strings.Repeat("a", 64)},
		"restart_service": {"target": "web.service"},
		"tail_log":        {"source": "service", "target": "web.service"},
		"run_runbook":     {"target": "reload-nginx"},
	} {
		if _, err := mcpDispatch(context.Background(), nil, "", tool, args, g); !errors.Is(err, serviceDisconnected) {
			t.Errorf("%s: %v", tool, err)
		}
	}
}
