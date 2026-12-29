package application

import (
	"context"
	"encoding/json"
	"io"
	"serverbox/internal/remote"
	"strings"
	"testing"
	"text/template"
)

func TestDockerCommands(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, tc := range [][3]string{{"start", id, "docker container start "}, {"restart", id, "docker container restart "}, {"stop", id, "docker container stop "}, {"pull", "registry.example.org:5000/team/api:v1.2", "docker image pull "}, {"pull", "nginx@sha256:" + id, "docker image pull "}, {"remove", "sha256:" + id, "docker image rm "}} {
		cmd, err := dockerCommand(tc[0], tc[1])
		if err != nil || cmd != tc[2]+tc[1] {
			t.Fatal(cmd, err)
		}
	}
	for _, action := range []string{"start", "restart", "stop", "remove", "pull", "exec", "start;id"} {
		for _, bad := range []string{"", "-f", "--help", "a;id", "a$(id)", "a`id`", "a\n", "a|b", "a b", "a'", "a&b", "../etc", id + "\nwhoami", strings.Repeat("x", 256)} {
			if cmd, err := dockerCommand(action, bad); cmd != "" || err != dockerInvalid {
				t.Fatal(action, bad)
			}
		}
	}
	for _, tc := range [][2]string{{"exec", id}, {"stop", id[:12]}, {"remove", id}, {"start", "nginx"}} {
		if _, err := dockerCommand(tc[0], tc[1]); err == nil {
			t.Fatal(tc)
		}
	}
	var a Application
	if _, err := a.DockerInspect("x", "-f"); err != dockerInvalid {
		t.Fatal(err)
	}
	if _, err := a.DockerContainers("missing"); err == nil {
		t.Fatal("missing session")
	}
}

func TestDockerLimits(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	b := &remote.BoundedBuffer{Overflow: dockerOverflow, Limit: 4, Cancel: cancel}
	if _, err := io.Copy(b, io.LimitReader(strings.NewReader("abcd"), 4)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(b, io.LimitReader(strings.NewReader("ef"), 2)); err != dockerOverflow || context.Cause(ctx) != dockerOverflow || b.String() != "abcd" {
		t.Fatal(err)
	}
	if _, err := dockerRows[DockerContainer]([]byte("{}\ninvalid")); err == nil {
		t.Fatal("accepted invalid output")
	}
	err := dockerFailure("Permission denied SECRET")
	if strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "无权") {
		t.Fatal(err)
	}
}

type dockerLabelFixture struct{ ID, Name, Names, Image, State, Status, Ports string }

func (dockerLabelFixture) Label(key string) string { return key }

func TestDockerProjection(t *testing.T) {
	for _, cmd := range []string{dockerPS, dockerUsage, dockerImages, dockerInspect, taskInspectCommand} {
		if strings.Contains(cmd, "sudo") || strings.Contains(cmd, ".Config") || strings.Contains(cmd, ".Env") || strings.Contains(cmd, ".Command") {
			t.Fatal(cmd)
		}
		format := strings.Split(cmd, "'")[1]
		tpl, err := template.New("format").Funcs(template.FuncMap{"json": func(v any) string { data, _ := json.Marshal(v); return string(data) }}).Parse(format)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if cmd == dockerPS {
			if err := tpl.Execute(&out, dockerLabelFixture{}); err != nil {
				t.Fatal(err)
			}
			var c DockerContainer
			if json.Unmarshal([]byte(out.String()), &c) != nil || c.SwarmID != "com.docker.swarm.service.id" || c.SwarmName != "com.docker.swarm.service.name" || c.TaskID != "com.docker.swarm.task.id" || c.Stack != "com.docker.stack.namespace" {
				t.Fatal(out.String())
			}
		}
		if cmd == taskInspectCommand {
			task := map[string]any{
				"ID": "task", "ServiceID": "service", "DesiredState": "shutdown",
				"Status": map[string]any{"State": "failed", "ContainerStatus": map[string]string{"ContainerID": "container"}},
			}
			if err := tpl.Execute(&out, task); err != nil || out.String() != `{"ID":"task","ServiceID":"service","Desired":"shutdown","State":"failed","ContainerID":"container"}` {
				t.Fatal(out.String(), err)
			}
		}
		if cmd != dockerInspect {
			continue
		}
		err = tpl.Execute(&out, map[string]any{"Config": map[string]any{"Env": "SECRET"}, "Mounts": []map[string]any{{"Source": "/a\"b", "RW": true, "Extra": "SECRET"}, {"Destination": "/data"}}})
		if err != nil || strings.Contains(out.String(), "SECRET") {
			t.Fatal(err)
		}
		rows, err := dockerRows[DockerDetail]([]byte(out.String() + "\n"))
		if err != nil || len(rows) != 1 || len(rows[0].Mounts) != 2 || rows[0].Mounts[0].Source != "/a\"b" {
			t.Fatal(rows, err)
		}
	}
}
