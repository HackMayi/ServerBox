package application

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGatewayBackupRoundTrip(t *testing.T) {
	pkg := gatewayBackup{
		Format:  gatewayBackupFormat,
		Version: 1,
		Profile: GatewayProfile{Role: "admin", URL: "https://192.168.0.151:8444", AdminToken: "admin-secret", DeployDir: "/opt/serverbox-gateway"},
		Data:    map[string][]byte{"state.json": []byte(`{"name":"gw"}`)},
	}
	plain, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := migrationSeal(plain, "backup-pass")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := migrationOpen(sealed, "backup-pass")
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeGatewayBackup(opened)
	if err != nil {
		t.Fatal(err)
	}
	if got.Profile.AdminToken != "admin-secret" || string(got.Data["state.json"]) != `{"name":"gw"}` {
		t.Fatalf("unexpected backup: %+v", got)
	}
	if _, err := migrationOpen(sealed, "wrong-pass"); err == nil {
		t.Fatal("expected wrong password to fail")
	}
}

func TestDecodeGatewayBackupRejectsAccessPackage(t *testing.T) {
	if _, err := decodeGatewayBackup([]byte(`{"format":"ServerBoxAccess","version":1}`)); err == nil {
		t.Fatal("expected access package to be rejected")
	}
}

func TestReplaceGatewayEnvToken(t *testing.T) {
	env := "SERVERBOX_GATEWAY_NAME=gw\nSERVERBOX_GATEWAY_ADMIN_TOKEN=old\n"
	got := replaceGatewayEnvToken(env, "new-token")
	if !strings.Contains(got, "SERVERBOX_GATEWAY_ADMIN_TOKEN=new-token") || strings.Contains(got, "old") {
		t.Fatalf("token not replaced: %s", got)
	}
	got = replaceGatewayEnvToken("SERVERBOX_GATEWAY_NAME=gw\n", "new-token")
	if !strings.Contains(got, "SERVERBOX_GATEWAY_ADMIN_TOKEN=new-token") {
		t.Fatalf("token not appended: %s", got)
	}
}

func TestRestoreGatewayHostPrefersCurrentDeploy(t *testing.T) {
	id, dir := restoreGatewayHost(
		GatewayProfile{Role: "admin", DeployServerID: "new-host", DeployDir: "/opt/new"},
		GatewayProfile{Role: "admin", DeployServerID: "old-host", DeployDir: "/opt/old"},
	)
	if id != "new-host" || dir != "/opt/new" {
		t.Fatalf("got %s %s", id, dir)
	}
	id, dir = restoreGatewayHost(GatewayProfile{}, GatewayProfile{DeployServerID: "old-host", DeployDir: "/opt/old"})
	if id != "old-host" || dir != "/opt/old" {
		t.Fatalf("got %s %s", id, dir)
	}
	if validGatewayDir("/opt/../etc") != "" {
		t.Fatal("expected invalid dir")
	}
}

func TestProtectGatewayProfileRoundTrip(t *testing.T) {
	in := GatewayProfile{Role: "admin", URL: "https://example:8443", AdminToken: "secret-token"}
	protected, err := protectGatewayProfile(in)
	if err != nil {
		t.Fatal(err)
	}
	if protected.AdminToken == "" || protected.AdminToken == in.AdminToken {
		t.Fatal("expected protected token")
	}
	out, err := unlockGatewayProfile(protected)
	if err != nil {
		t.Fatal(err)
	}
	if out.AdminToken != in.AdminToken {
		t.Fatalf("got %q", out.AdminToken)
	}
}
