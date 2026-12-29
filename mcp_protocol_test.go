package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPStdioHelper(t *testing.T) {
	if os.Getenv("SERVERBOX_MCP_TEST_CHILD") != "1" {
		return
	}
	s := newMCPServer(func(_ context.Context, name string, args map[string]any) (any, error) {
		if name == "restart_service" {
			return nil, errors.New("未授权的服务")
		}
		return map[string]any{"name": name, "args": args}, nil
	})
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestMCPStdio(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMCPStdioHelper$")
	cmd.Env = append(os.Environ(), "SERVERBOX_MCP_TEST_CHILD=1")
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := []string{"find_deployment", "list_containers", "list_dir", "list_ports", "list_processes", "list_servers", "list_services", "read_file", "resolve_server", "restart_service", "run_runbook", "server_snapshot", "tail_log", "update_file"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools/list = %v", names)
	}
	validCalls := map[string]map[string]any{
		"list_servers":    {},
		"resolve_server":  {"server": "fixture"},
		"server_snapshot": {"server": "fixture"},
		"list_processes":  {"server": "fixture"},
		"list_ports":      {"server": "fixture"},
		"list_services":   {"server": "fixture", "target": "service"},
		"list_containers": {"server": "fixture", "target": "container"},
		"find_deployment": {"server": "fixture", "target": "/srv/app", "keyword": "api"},
		"list_dir":        {"server": "fixture"},
		"read_file":       {"server": "fixture", "target": "file"},
		"update_file":     {"server": "fixture", "target": "file", "version": strings.Repeat("0", 64), "text": "{}"},
		"run_runbook":     {"server": "fixture", "target": "reload-nginx"},
	}
	for name, args := range validCalls {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("%s = %+v, %v", name, result, err)
		}
	}
	args := map[string]any{"server": "fixture", "target": "web", "source": "container", "lines": float64(15), "keyword": "error"}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "tail_log", Arguments: args})
	if err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatalf("tail_log = %+v, %v", result, err)
	}
	var got struct {
		Name string
		Args map[string]any
	}
	if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "tail_log" || !reflect.DeepEqual(got.Args, args) {
		t.Fatalf("分发结果 = %+v", got)
	}
	denied, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "restart_service", Arguments: map[string]any{"server": "fixture", "target": "web"}})
	if err != nil || !denied.IsError {
		t.Fatalf("应用错误 = %+v, %v", denied, err)
	}
	for _, tc := range []mcp.CallToolParams{
		{Name: "exec", Arguments: map[string]any{}},
		{Name: "tail_log", Arguments: map[string]any{"server": "fixture", "target": "web", "source": "service", "lines": 201}},
		{Name: "update_file", Arguments: map[string]any{"server": "fixture", "target": "file", "text": "{}", "version": "invalid"}},
		{Name: "list_servers", Arguments: map[string]any{"command": "whoami"}},
		{Name: "read_file", Arguments: map[string]any{"server": "fixture"}},
		{Name: "tail_log", Arguments: map[string]any{"server": "fixture", "target": "web", "source": "shell"}},
		{Name: "tail_log", Arguments: map[string]any{"server": "fixture", "target": "web", "source": "service", "lines": 1.5}},
	} {
		result, err := session.CallTool(ctx, &tc)
		if err == nil && !result.IsError {
			t.Errorf("未拒绝 %+v", tc)
		}
	}
}
