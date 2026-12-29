package application

import (
	"encoding/json"
	"strings"
	"testing"
	"text/template"
	"time"
)

const (
	testSwarmID      = "e216jshn25ckzbvmwlnh5jr3g"
	testSwarmService = `{"ID":"` + testSwarmID + `","Name":"demo_api","Mode":"replicated","Stack":"demo"}`
	testSwarmNode    = `{"ID":"` + testSwarmID + `","Name":"host","Role":"Leader","Status":"Ready"}`
)

func swarmScript(t *testing.T, steps ...[2]string) swarmCLI {
	t.Helper()
	t.Cleanup(func() {
		if len(steps) != 0 {
			t.Errorf("missing command %s", steps[0][0])
		}
	})
	return func(cmd string, timeout time.Duration) ([]byte, error) {
		t.Helper()
		if timeout <= 0 || len(steps) == 0 || cmd != steps[0][0] {
			t.Fatalf("unexpected command %s", cmd)
		}
		data := steps[0][1]
		steps = steps[1:]
		return []byte(data), nil
	}
}

func TestSwarmRoleAndAccess(t *testing.T) {
	for raw, want := range map[string]string{"active true\n": "manager", "active false": "worker", "inactive false": "inactive", "pending false": "inactive", "inactive true": "", "unknown SECRET": ""} {
		role, err := swarmScript(t, [2]string{swarmInfo, raw}).role()
		if role != want || (err != nil) != (want == "") || err != nil && strings.Contains(err.Error(), "SECRET") {
			t.Fatal(role, err)
		}
	}
	run := swarmScript(t, [2]string{swarmInfo, "active false"}, [2]string{swarmInfo, "inactive false"})
	if _, err := run.list("services", ""); err == nil {
		t.Fatal("worker")
	}
	if run.action("removeService", testSwarmID, "demo_api", "") == nil {
		t.Fatal("inactive")
	}
	var a Application
	if _, err := a.DockerSwarmRole("missing"); err == nil {
		t.Fatal("missing SSH session")
	}
	if _, err := a.DockerSwarmList("missing", "nodes", ""); err == nil {
		t.Fatal("missing SSH session")
	}
	if a.DockerSwarmAction("missing", "scale", testSwarmID, "demo_api", "1") == nil {
		t.Fatal("missing SSH session")
	}
}

func TestSwarmProjection(t *testing.T) {
	for _, cmd := range []string{swarmInfo, swarmServices, swarmLabels, swarmNodes, swarmStacks, swarmTasks} {
		for _, bad := range []string{".Env", ".Command", ".Data", "json .}}", "sudo", "service ls --no-trunc", "node ls --no-trunc", ".Label "} {
			if strings.Contains(cmd, bad) {
				t.Fatal(cmd)
			}
		}
		tpl, err := template.New("format").Funcs(template.FuncMap{"json": func(x any) string { b, _ := json.Marshal(x); return string(b) }}).Parse(strings.Split(cmd, "'")[1])
		if err != nil {
			t.Fatal(err)
		}
		if cmd != swarmLabels {
			continue
		}
		for _, mode := range []string{"Global", "Replicated", "ReplicatedJob"} {
			var out strings.Builder
			spec := map[string]any{"Name": "demo_api", "Mode": map[string]any{mode: map[string]any{}}, "Labels": map[string]string{"com.docker.stack.namespace": "demo", "other": "SECRET"}, "Env": "SECRET"}
			if err := tpl.Execute(&out, map[string]any{"ID": testSwarmID, "Spec": spec}); err != nil {
				t.Fatal(err)
			}
			rows, err := dockerRows[SwarmRow]([]byte(out.String()))
			want := strings.ToLower(mode)
			if mode == "ReplicatedJob" {
				want = "job"
			}
			if err != nil || len(rows) != 1 || rows[0].Stack != "demo" || rows[0].Mode != want || strings.Contains(out.String(), "SECRET") {
				t.Fatal(out.String(), err)
			}
		}
	}
}

func TestSwarmList(t *testing.T) {
	manager := [2]string{swarmInfo, "active true"}
	inspect := [2]string{swarmLabels + testSwarmID, testSwarmService}
	run := swarmScript(t, manager, [2]string{swarmServices, `{"ID":"e216jshn25ck","Name":"demo_api","Replicas":"2/2"}`}, [2]string{swarmLabels + "demo_api", testSwarmService}, manager, [2]string{swarmNodes, testSwarmNode + "\n" + `{"Name":"worker"}`}, manager, inspect, [2]string{swarmTasks + testSwarmID, `{"State":"Running","Desired":"Running","Node":"host"}`}, manager, inspect, [2]string{"docker service logs --tail 100 " + testSwarmID + " 2>&1", "old\n" + strings.Repeat("line\r\n", 98) + "\nstderr"})
	rows, err := run.list("services", "")
	if err != nil || len(rows) != 1 || rows[0].ID != testSwarmID || rows[0].Stack != "demo" || rows[0].Replicas != "2/2" {
		t.Fatal(rows, err)
	}
	rows, err = run.list("nodes", "")
	if err != nil || len(rows) != 2 || rows[0].Role != "manager" || rows[1].Role != "worker" {
		t.Fatal(rows, err)
	}
	rows, err = run.list("tasks", testSwarmID)
	if err != nil || len(rows) != 1 || rows[0].Desired != "Running" {
		t.Fatal(rows, err)
	}
	rows, err = run.list("logs", testSwarmID)
	if err != nil || len(rows) != 100 || rows[0].Text != "line" || rows[98].Text != "" || rows[99].Text != "stderr" {
		t.Fatal(rows, err)
	}
}

func TestSwarmActions(t *testing.T) {
	manager := [2]string{swarmInfo, "active true"}
	inspect := [2]string{swarmLabels + testSwarmID, testSwarmService}
	for _, tc := range [][3]string{{"scale", "0", "docker service scale --detach " + testSwarmID + "=0"}, {"redeploy", "", "docker service update --detach --force " + testSwarmID}, {"removeService", "", "docker service rm " + testSwarmID}} {
		run := swarmScript(t, manager, inspect, [2]string{tc[2], ""})
		if err := run.action(tc[0], testSwarmID, "demo_api", tc[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []string{"active", "pause", "drain"} {
		run := swarmScript(t, manager, [2]string{swarmNodes + " --filter id=" + testSwarmID, testSwarmNode}, [2]string{"docker node update --availability " + v + " " + testSwarmID, ""})
		if err := run.action("availability", testSwarmID, "host", v); err != nil {
			t.Fatal(err)
		}
	}
	for _, data := range []string{"", "invalid", strings.ReplaceAll(testSwarmService, "replicated", "global"), strings.ReplaceAll(testSwarmService, "replicated", "job"), strings.ReplaceAll(testSwarmService, "demo_api", "other"), strings.ReplaceAll(testSwarmService, testSwarmID, strings.Repeat("b", 25))} {
		run := swarmScript(t, manager, [2]string{inspect[0], data})
		if run.action("scale", testSwarmID, "demo_api", "2") == nil {
			t.Fatal(data)
		}
	}
}

func TestSwarmStackRevision(t *testing.T) {
	resources := []string{`{"Kind":"service","ID":"e216jshn25ck","Name":"demo_api"}`, `{"Kind":"network","ID":"aaaaaaaaaaaaaaaaaaaaaaaaa","Name":"net"}`, `{"Kind":"secret","ID":"bbbbbbbbbbbbbbbbbbbbbbbbb","Name":"key"}`, `{"Kind":"config","ID":"ccccccccccccccccccccccccc","Name":"cfg"}`}
	removed := 0
	run := swarmCLI(func(cmd string, _ time.Duration) ([]byte, error) {
		switch cmd {
		case swarmInfo:
			return []byte("active true"), nil
		case swarmStacks:
			return []byte(`{"Name":"demo","Replicas":"1"}`), nil
		case swarmLabels + "demo_api":
			return []byte(testSwarmService), nil
		case "docker stack rm demo":
			removed++
			return nil, nil
		default:
			if strings.Count(cmd, " --filter label=com.docker.stack.namespace=demo ") != 4 || strings.Count(cmd, " && ") != 3 || strings.Contains(cmd, "inspect") || strings.Contains(cmd, ".Data") {
				t.Fatal(cmd)
			}
			for _, kind := range []string{"service", "network", "config", "secret"} {
				if !strings.Contains(cmd, "docker "+kind+" ls ") {
					t.Fatal(cmd)
				}
			}
			return []byte(strings.Join(resources, "\n")), nil
		}
	})
	stacks, err := run.list("stacks", "")
	if err != nil || len(stacks) != 1 || stacks[0].Replicas != "1" || stacks[0].Revision != "" {
		t.Fatal(stacks, err)
	}
	preview, err := run.list("resources", "demo")
	if err != nil || len(preview) != 4 || !dockerID.MatchString(preview[0].Revision) {
		t.Fatal(preview, err)
	}
	rev := preview[0].Revision
	resources[1], resources[3] = resources[3], resources[1]
	rows, err := run.list("resources", "demo")
	if err != nil || len(rows) != 4 || rows[0].ID != testSwarmID || rows[1].Revision != rev {
		t.Fatal(rows, err)
	}
	if err := run.action("removeStack", "demo", "demo", rev); err != nil {
		t.Fatal(err)
	}
	resources[2] = strings.ReplaceAll(resources[2], "bbbb", "dddd")
	if run.action("removeStack", "demo", "demo", rev) != swarmChanged || removed != 1 {
		t.Fatal("stale revision accepted")
	}
}

func TestSwarmRejectsChangedIdentity(t *testing.T) {
	manager := [2]string{swarmInfo, "active true"}
	run := swarmScript(t, manager, [2]string{swarmServices, `{"ID":"e216jshn25ck","Name":"api;id"}`},
		manager, [2]string{swarmNodes + " --filter id=" + testSwarmID, testSwarmNode},
		manager, [2]string{swarmLabels + testSwarmID, strings.ReplaceAll(testSwarmService, testSwarmID, strings.Repeat("c", 25))})
	if _, err := run.list("services", ""); err != swarmChanged {
		t.Fatal(err)
	}
	if err := run.action("availability", testSwarmID, "other", "drain"); err != swarmChanged {
		t.Fatal(err)
	}
	if _, err := run.list("logs", testSwarmID); err != swarmChanged {
		t.Fatal(err)
	}
}

func TestSwarmRejectsUnsafeInput(t *testing.T) {
	run := swarmScript(t)
	for _, bad := range []string{"", "--help", "x;id", "x$(id)", "a\nb", "a b", "x'", "a|b", "`id`", "../x"} {
		if _, err := run.list("resources", bad); err == nil {
			t.Fatal(bad)
		}
		if run.action("removeStack", bad, bad, strings.Repeat("a", 64)) == nil || run.action("removeService", testSwarmID, bad, "") == nil {
			t.Fatal(bad)
		}
	}
	for _, tc := range [][2]string{{"services", "x"}, {"logs", testSwarmID[:12]}, {"tasks", testSwarmID + ";id"}, {"leave", ""}} {
		if _, err := run.list(tc[0], tc[1]); err == nil {
			t.Fatal(tc)
		}
	}
	for _, tc := range [][2]string{{"scale", "-1"}, {"scale", "4294967296"}, {"scale", "1;id"}, {"availability", "drain;id"}, {"redeploy", "x"}, {"removeService", "x"}, {"leave", ""}} {
		if run.action(tc[0], testSwarmID, "demo_api", tc[1]) == nil {
			t.Fatal(tc)
		}
	}
	if run.action("removeService", testSwarmID[:12], "demo_api", "") == nil {
		t.Fatal("short ID")
	}
}
