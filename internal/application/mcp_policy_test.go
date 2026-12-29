package application

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMCPPolicyReload(t *testing.T) {
	dir := t.TempDir()
	gui, reader := New(dir), New(dir)
	full := mcpFullGrant()
	check := func(want map[string]MCPGrant) {
		t.Helper()
		got, err := mcpGrants(reader)
		if err != nil || len(got) != len(want) {
			t.Fatalf("grants %v, err %v", got, err)
		}
		for id, grant := range want {
			if got[id] != grant {
				t.Fatalf("grants %v, want %v", got, want)
			}
		}
	}
	check(nil)
	if err := gui.Save([]Server{{ID: "server-id"}, {ID: "unlisted"}}); err != nil {
		t.Fatal(err)
	}
	check(map[string]MCPGrant{"server-id": full, "unlisted": full})
	settings, err := gui.MCPSettings()
	if err != nil || !settings.Enabled || settings.Restricted {
		t.Fatalf("default settings %#v, %v", settings, err)
	}
	if err := gui.SetMCPSettings(MCPPolicy{Enabled: true, Disabled: []string{"unlisted"}}); err != nil {
		t.Fatal(err)
	}
	check(map[string]MCPGrant{"server-id": full})
	grant := MCPGrant{Service: "nginx.service", Runbook: "reload-nginx", Write: true}
	p := MCPPolicy{Enabled: true, Restricted: true, Grants: map[string]MCPGrant{"server-id": grant}}
	if err := gui.SetMCPSettings(p); err != nil {
		t.Fatal(err)
	}
	check(map[string]MCPGrant{"server-id": grant})
	other := New(t.TempDir())
	if got, err := mcpGrants(other); err != nil || len(got) != 0 {
		t.Fatal("grant escaped its workspace", got, err)
	}
	p.Enabled = false
	if err := gui.SetMCPSettings(p); err != nil {
		t.Fatal(err)
	}
	check(nil)
	p.Grants["server-id"] = MCPGrant{Runbook: "other"}
	if err := gui.SetMCPSettings(p); err == nil {
		t.Fatal("accepted unknown runbook")
	}
	check(nil)
	if err := os.WriteFile(filepath.Join(dir, mcpPolicyFile), []byte(`{"enabled":true,"grants":`), 0600); err != nil {
		t.Fatal(err)
	}
	if grants, err := mcpGrants(reader); err == nil || len(grants) != 0 {
		t.Fatal("corrupt policy granted access")
	}
}

func TestMCPPolicyFileScopes(t *testing.T) {
	for _, tc := range []struct {
		file        string
		read, write bool
	}{
		{"/opt/app/README.md", true, false}, {"/var/www/app/notes.txt", true, false},
		{"/srv/app/data/orders.csv", true, false}, {"/srv/app/release.json", true, false},
		{"/srv/app/data/settings.json", true, true}, {"/srv/app/data/business-pricing.json", true, true},
		{"/srv/app/data/package.json", false, false}, {"/srv/app/data/credentials.json", false, false},
		{"/srv/app/data/business-api-key.json", false, false}, {"/srv/app/data/setup.sh", false, false},
	} {
		for _, write := range []bool{false, true} {
			g := MCPGrant{File: tc.file, Write: write}
			policy := MCPPolicy{Grants: map[string]MCPGrant{"server": g}}
			if err := policy.validate(); (err == nil) != tc.read {
				t.Errorf("policy %s write=%t: %v", tc.file, write, err)
			}
		}
		args := map[string]any{"target": "file", "text": "{}", "version": strings.Repeat("0", 64)}
		_, err := mcpDispatch(context.Background(), nil, "", "update_file", args, MCPGrant{File: tc.file, Write: true})
		want := mcpDenied
		if tc.write {
			want = serviceDisconnected
		}
		if !errors.Is(err, want) {
			t.Errorf("update %s: %v", tc.file, err)
		}
	}
}

func TestMCPProfileAndCursorConfig(t *testing.T) {
	root := t.TempDir()
	id := strings.Repeat("b", 32)
	dir := filepath.Join(root, "workspaces", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"..", `..\outside`, strings.Repeat("a", 32)} {
		if _, err := MCPProfile(root, invalid); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
	for _, workspace := range []string{"", id} {
		expected := root
		args := []string{"--mcp"}
		if workspace != "" {
			expected = dir
			args = append(args, "--workspace="+workspace)
		}
		profile, err := MCPProfile(root, workspace)
		if err != nil || profile != expected {
			t.Fatalf("profile %q: %v", profile, err)
		}
		a := New(profile)
		ConfigureProduct(a, root, workspace)
		defer StopProduct(a)
		text, err := a.MCPCursorConfig()
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			MCPServers map[string]struct {
				Command string
				Args    []string
			}
		}
		if err := json.Unmarshal([]byte(text), &config); err != nil {
			t.Fatal(err)
		}
		cmd := config.MCPServers["serverbox"]
		exe, err := os.Executable()
		if err != nil || cmd.Command != exe || !slices.Equal(cmd.Args, args) {
			t.Fatalf("unexpected config %s", text)
		}
	}
}
