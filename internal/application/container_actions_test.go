package application

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDockerContainerActions(t *testing.T) {
	id := strings.Repeat("a", 64)
	service := strings.Repeat("s", 25)
	task := strings.Repeat("t", 25)
	list := dockerPS + " --filter id=" + id
	inspect := taskInspectCommand + task
	stop := "docker container stop " + id
	rm := "docker container rm " + id
	standalone := DockerContainer{ID: id, State: "running"}
	history := DockerContainer{ID: id, State: "exited", SwarmID: service, TaskID: task}
	status := map[string]string{"ID": task, "ServiceID": service, "ContainerID": id, "Desired": "shutdown", "State": "failed"}
	role := "manager"
	failure := errors.New("模拟失败")
	check := func(c DockerContainer, action, failAt string, success bool, expected ...string) {
		t.Helper()
		next := func(call string) error {
			t.Helper()
			if len(expected) == 0 || expected[0] != call {
				t.Fatalf("%s %s: unexpected %q, remaining %v", action, c.State, call, expected)
			}
			expected = expected[1:]
			if call == failAt {
				return failure
			}
			return nil
		}
		run := func(_ string, cmd string, _ time.Duration) ([]byte, error) {
			if err := next(cmd); err != nil {
				return nil, err
			}
			switch cmd {
			case list:
				return json.Marshal(c)
			case inspect:
				return json.Marshal(status)
			}
			return nil, nil
		}
		err := containerAction("session", action, id, run, func(string) (string, error) { return role, next("role") })
		if (err == nil) != success || len(expected) != 0 || (failAt != "" && err != failure) {
			t.Fatalf("%s %+v: err=%v, remaining=%v", action, c, err, expected)
		}
	}
	for _, action := range []string{"start", "stop", "restart", "removeContainer", "stopRemove", "cleanupTask"} {
		for _, bad := range []string{id[:12], id + ";id", "--force", ""} {
			if err := new(Application).DockerAction("session", action, bad); err != dockerInvalid {
				t.Fatal(action, bad, err)
			}
		}
		if action == "cleanupTask" {
			continue
		}
		c := standalone
		if action == "start" || action == "removeContainer" {
			c.State = "exited"
		}
		for _, label := range []*string{&c.SwarmID, &c.SwarmName, &c.TaskID, &c.Stack} {
			*label = "partial"
			check(c, action, "", false, list)
			*label = ""
		}
		if action != "removeContainer" && action != "stopRemove" {
			check(c, action, "", true, list, "docker container "+action+" "+id)
		}
	}
	check(standalone, "stopRemove", "", true, list, stop, rm)
	check(standalone, "stopRemove", stop, false, list, stop)
	check(standalone, "stopRemove", rm, false, list, stop, rm)
	check(standalone, "stop", list, false, list)
	check(DockerContainer{ID: "other", State: "running"}, "stop", "", false, list)
	for _, state := range []string{"created", "exited", "dead", "running", "paused", "restarting", "removing", "unknown"} {
		c := standalone
		c.State = state
		if state == "created" || state == "exited" || state == "dead" {
			check(c, "removeContainer", "", true, list, rm)
		} else {
			check(c, "removeContainer", "", false, list)
		}
		if state != "running" {
			check(c, "stopRemove", "", false, list)
		}
		c = history
		c.State = state
		if state == "exited" || state == "dead" {
			check(c, "cleanupTask", "", true, list, "role", inspect, rm)
		} else {
			check(c, "cleanupTask", "", false, list)
		}
	}
	for _, bad := range []string{"", "$(id)", task + ";id", task[:12]} {
		c := history
		c.TaskID = bad
		check(c, "cleanupTask", "", false, list)
		c.TaskID, c.SwarmID = task, bad
		check(c, "cleanupTask", "", false, list)
	}
	for _, role = range []string{"worker", "inactive", ""} {
		check(history, "cleanupTask", "", false, list, "role")
	}
	role = "manager"
	check(history, "cleanupTask", "role", false, list, "role")
	check(history, "cleanupTask", inspect, false, list, "role", inspect)
	for key, original := range status {
		for _, bad := range []string{"", "running", "pending", strings.Repeat("b", len(original))} {
			status[key] = bad
			check(history, "cleanupTask", "", false, list, "role", inspect)
		}
		status[key] = original
	}
	status["Desired"], status["State"] = "remove", "shutdown"
	check(history, "cleanupTask", "", true, list, "role", inspect, rm)
}
