package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"serverbox/internal/application"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPExecutable(t *testing.T) {
	if testing.Short() {
		t.Skip("需要构建 ServerBox.exe")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "ServerBox.exe")
	build := exec.CommandContext(ctx, "go", "build", "-ldflags=-H=windowsgui", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("构建失败 %v\n%s", err, out)
	}
	const workspace = "0123456789abcdef0123456789abcdef"
	profile := filepath.Join(tmp, application.ProductDataDirName(), "workspaces", workspace)
	if err := os.MkdirAll(profile, 0700); err != nil {
		t.Fatal(err)
	}
	a := application.New(profile)
	if err := a.SetMCPSettings(application.MCPPolicy{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "--mcp", "--workspace", workspace)
	cmd.Env = append(os.Environ(), "APPDATA="+tmp)
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "entry-test", Version: "1"}, nil)
	s, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	tools, err := s.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 14 {
		t.Fatalf("tools/list = %+v, %v", tools, err)
	}
	result, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "list_servers", Arguments: map[string]any{}})
	if err != nil || result.IsError {
		t.Fatalf("空工作区 list_servers = %+v, %v", result, err)
	}
}
