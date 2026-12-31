package application

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGatewayRemoveClearsMemberProfile(t *testing.T) {
	dir := t.TempDir()
	a := New(dir)
	if err := a.saveGateway(GatewayProfile{Role: "member", URL: "https://127.0.0.1:8443", Name: "gw"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GatewayRemove(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "gateway.json")); !os.IsNotExist(err) {
		t.Fatal("gateway.json should be removed")
	}
	status, err := a.GatewayStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.Configured {
		t.Fatal("expected unconfigured status")
	}
}

func TestGatewayRemoveAdminRequiresDeployHost(t *testing.T) {
	dir := t.TempDir()
	a := New(dir)
	if err := a.saveGateway(GatewayProfile{Role: "admin", URL: "https://192.0.2.8:8444", SSHHost: "192.0.2.8", Name: "gw"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GatewayRemove(true); err == nil {
		t.Fatal("expected missing deploy host to fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "gateway.json")); err != nil {
		t.Fatal("local profile should remain if remote uninstall fails")
	}
}

func TestGatewayDeployTargetMatchesHost(t *testing.T) {
	a := New(t.TempDir())
	if err := a.Save([]Server{{ID: "host-1", Name: "gw", Host: "192.0.2.8", User: "root", Port: 22, AuthMode: "key"}}); err != nil {
		t.Fatal(err)
	}
	server, dir, err := a.gatewayDeployTarget(GatewayProfile{Role: "admin", URL: "https://192.0.2.8:8444", SSHHost: "192.0.2.8", DeployServerID: "deploy-manual", Channel: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if server.ID != "host-1" || dir != "/opt/serverbox-gateway-dev" {
		t.Fatalf("got %s %s", server.ID, dir)
	}
}

func TestRememberManualDeploySavesHost(t *testing.T) {
	a := New(t.TempDir())
	saved, err := a.rememberManualDeploy(Server{ID: "deploy-manual", Name: "192.0.2.8", Host: "192.0.2.8", User: "root", Port: 22, AuthMode: "key", Key: "/tmp/id"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.ID == "deploy-manual" {
		t.Fatalf("expected persisted server id, got %q", saved.ID)
	}
	server, _, err := a.gatewayDeployTarget(GatewayProfile{Role: "admin", URL: "https://192.0.2.8:8444", SSHHost: "192.0.2.8", DeployServerID: saved.ID, Channel: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if server.ID != saved.ID {
		t.Fatalf("got %s", server.ID)
	}
}

func TestGatewayRemoveDeployUsesProvidedHost(t *testing.T) {
	dir := t.TempDir()
	a := New(dir)
	if err := a.saveGateway(GatewayProfile{Role: "admin", URL: "https://192.0.2.8:8444", SSHHost: "192.0.2.8", Name: "gw", DeployDir: "/opt/serverbox-gateway-dev"}); err != nil {
		t.Fatal(err)
	}
	_, err := a.GatewayRemoveDeploy(GatewayDeployRequest{Host: "192.0.2.8", Port: 22, User: "root", AuthMode: "agent"})
	if err == nil || strings.Contains(err.Error(), "找不到部署主机") {
		t.Fatalf("expected SSH failure after accepting deploy host, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "gateway.json")); statErr != nil {
		t.Fatal("local profile should remain if remote uninstall fails")
	}
}

func TestGatewayRemoveScriptUsesEdition(t *testing.T) {
	script := gatewayRemoveScript("/opt/serverbox-gateway-dev", gatewayEditionFor("dev"))
	for _, want := range []string{"/opt/serverbox-gateway-dev", "serverbox-gateway-dev.service", "serverbox-gateway-dev", "docker compose down", "docker rm -f"} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %q in %s", want, script)
		}
	}
}
