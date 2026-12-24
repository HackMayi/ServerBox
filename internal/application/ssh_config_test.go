package application

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSSHConfigParsing(t *testing.T) {
	data := []byte("Host *\n User = default\n Port=2200\nHost bastion\n HostName jump.example\nHost app alias\n HostName app.example # comment\n User later\n IdentityFile \"C:\\keys\\with space\\id\"\n ProxyJump bastion\nHost blocked\n ProxyCommand echo unsafe\nHost wild*\n HostName ignored.example\n")
	hosts, err := parseSSHConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 4 {
		t.Fatal(hosts)
	}
	app := hosts[1]
	if app.Server.User != "default" || app.Server.Port != 2200 || app.Server.Host != "app.example" || app.Server.Key != `C:\keys\with space\id` || app.Server.JumpID != hosts[0].Server.ID || len(app.Issues) > 0 {
		t.Fatal(app)
	}
	if len(hosts[3].Issues) == 0 {
		t.Fatal("ProxyCommand accepted")
	}
	for _, input := range []string{"Host a\nUser u\nInclude other", "Host a\nUser u\nMatch exec anything\nPort 20", "Host a\nUser u\nProxyJump b\nHost b\nUser u\nProxyJump a", "Host a\nUser u\nProxyJump root@host:22", "Host a\nUser u\nIdentityFile %d/key"} {
		h, err := parseSSHConfig([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		if len(h) == 0 || len(h[0].Issues) == 0 {
			t.Fatal("unsafe accepted", input)
		}
	}
	if _, err := parseSSHConfig([]byte("Host a\nUser \"unterminated")); err == nil {
		t.Fatal("quotes accepted")
	}
}
func TestSSHConfigCommitGuards(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	data := []byte("Host jump\nUser u\nHost app\nUser u\nProxyJump jump\nHost bad\nUser u\nInclude other")
	p, err := a.sshConfigPrepare("test", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{nil, {"missing"}, {"bad"}, {"app", "app"}} {
		if _, err := a.SSHConfigImport(p.Token, names); err == nil {
			t.Fatal("accepted", names)
		}
	}
	if _, err := a.SSHConfigImport("fake", []string{"app"}); err == nil {
		t.Fatal("token")
	}
	other := &Application{dir: t.TempDir()}
	if _, err := other.SSHConfigImport(p.Token, []string{"app"}); err == nil {
		t.Fatal("application scope")
	}
	out, err := a.SSHConfigImport(p.Token, []string{"app"})
	if err != nil || len(out) != 2 || out[1].JumpID != out[0].ID {
		t.Fatal(out, err)
	}
	if _, err := a.SSHConfigImport(p.Token, []string{"app"}); err == nil {
		t.Fatal("replay")
	}
	p, err = a.sshConfigPrepare("test", data)
	if err != nil {
		t.Fatal(err)
	}
	sshConfigPlans.Lock()
	plan := sshConfigPlans.items[a]
	plan.expires = time.Now().Add(-time.Second)
	sshConfigPlans.items[a] = plan
	sshConfigPlans.Unlock()
	if _, err := a.SSHConfigImport(p.Token, []string{"app"}); err == nil {
		t.Fatal("expiration")
	}
	p, _ = a.sshConfigPrepare("test", data)
	a.Save(nil)
	if _, err := a.SSHConfigImport(p.Token, []string{"app"}); err == nil {
		t.Fatal("stale")
	}
}
func TestJumpChainValidation(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	jump := Server{ID: "jump", Host: "jump.example", User: "u", Port: 22}
	target := Server{ID: "target", JumpID: "jump"}
	if err := a.Save([]Server{jump}); err != nil {
		t.Fatal(err)
	}
	chain, err := a.jumpChain(target)
	if err != nil || !slices.Equal(chain, []Server{jump}) {
		t.Fatal(chain, err)
	}
	target.JumpID = "missing"
	if _, err := a.jumpChain(target); err == nil {
		t.Fatal("missing")
	}
	target.JumpID = "jump"
	jump.JumpID = "target"
	a.Save([]Server{jump, target})
	if _, err := a.jumpChain(target); err == nil {
		t.Fatal("loop")
	}
	jump.JumpID = ""
	a.Save([]Server{jump})
	err = a.Open("", Server{ID: "target", Host: "target.example", User: "u", Port: 22, JumpID: "jump"}, "final-secret", false)
	if err == nil || !strings.HasPrefix(err.Error(), "JUMP_AUTH:") || !strings.Contains(err.Error(), "jump.example") || strings.Contains(err.Error(), "final-secret") {
		t.Fatal(err)
	}
}
func TestBackupV2AuthJump(t *testing.T) {
	state := BackupResult{Servers: []Server{{ID: "j", Name: "jump", Host: "jump.example", User: "u", Port: 22, AuthMode: "agent"}, {ID: "t", Name: "target", Host: "target.example", User: "u", Port: 22, AuthMode: "key", Key: pastedKeyPrefix + "cipher", JumpID: "j"}}, Commands: []string{}}
	data, err := backupEncode(state)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "cipher") || strings.Contains(string(data), pastedKeyPrefix) {
		t.Fatal("cipher leaked")
	}
	doc, err := backupDecode(data)
	if err != nil || doc.Version != 2 {
		t.Fatal(doc, err)
	}
	doc.Servers[1].KeyPath = `C:\keys\foreign-key`
	out, _, _ := backupCombine(BackupResult{}, doc, false)
	legacy := doc
	legacy.Version = 1
	for i := range legacy.Servers {
		legacy.Servers[i].AuthMode = ""
		legacy.Servers[i].JumpID = ""
		legacy.Servers[i].Ref = ""
	}
	legacy.Servers[0].KeyPath = `C:\keys\id`
	restored, _, _ := backupCombine(BackupResult{}, legacy, false)
	if restored.Servers[0].AuthMode != "key" || restored.Servers[0].Key != "" {
		t.Fatal("legacy key mode lost", restored)
	}
	if out.Servers[0].AuthMode != "agent" || out.Servers[1].AuthMode != "key" || out.Servers[1].JumpID != out.Servers[0].ID || out.Servers[1].Key != "" {
		t.Fatal(out)
	}
}
