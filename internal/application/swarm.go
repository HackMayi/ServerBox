package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type SwarmRow struct {
	ID, Name, Image, Mode, Replicas, Ports, Stack                          string
	State, Desired, Node, Role, Availability, Status, Text, Kind, Revision string
}

const (
	swarmInfo     = `docker info --format '{{.Swarm.LocalNodeState}} {{.Swarm.ControlAvailable}}'`
	swarmServices = `docker service ls --format '{"ID":{{json .ID}},"Name":{{json .Name}},"Image":{{json .Image}},"Mode":{{json .Mode}},"Replicas":{{json .Replicas}},"Ports":{{json .Ports}}}'`
	swarmLabels   = `docker service inspect --format '{"ID":{{json .ID}},"Name":{{json .Spec.Name}},"Mode":"{{if ne .Spec.Mode.Replicated nil}}replicated{{else if ne .Spec.Mode.Global nil}}global{{else}}job{{end}}","Stack":{{with .Spec.Labels}}{{json (index . "com.docker.stack.namespace")}}{{else}}""{{end}}}' `
	swarmNodes    = `docker node ls --format '{"ID":{{json .ID}},"Name":{{json .Hostname}},"Status":{{json .Status}},"Availability":{{json .Availability}},"Role":{{json .ManagerStatus}}}'`
	swarmStacks   = `docker stack ls --format '{"Name":{{json .Name}},"Replicas":"{{.Services}}"}'`
	swarmTasks    = `docker service ps --no-trunc --format '{"ID":{{json .ID}},"Name":{{json .Name}},"Image":{{json .Image}},"Node":{{json .Node}},"Desired":{{json .DesiredState}},"State":{{json .CurrentState}}}' `
)

var (
	swarmShortID = regexp.MustCompile(`^[a-z0-9]{12}$`)
	swarmID      = regexp.MustCompile(`^[a-z0-9]{25}$`)
	swarmName    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)
	swarmCount   = regexp.MustCompile(`^[0-9]{1,10}$`)
	swarmInvalid = errors.New("Swarm 参数无效或服务模式不支持该操作")
	swarmChanged = errors.New("Swarm 资源不存在或已变化，请刷新后重新确认")
)

type swarmCLI func(string, time.Duration) ([]byte, error)

func (a *Application) swarm(id string) swarmCLI {
	return func(cmd string, timeout time.Duration) ([]byte, error) {
		return a.dockerRun(id, cmd, timeout)
	}
}

func (a *Application) DockerSwarmRole(id string) (string, error) {
	return a.swarm(id).role()
}

func (a *Application) DockerSwarmList(id, kind, target string) ([]SwarmRow, error) {
	return a.swarm(id).list(kind, target)
}

func (a *Application) DockerSwarmAction(id, action, target, name, value string) error {
	return a.swarm(id).action(action, target, name, value)
}

func (run swarmCLI) role() (string, error) {
	data, err := run(swarmInfo, 15*time.Second)
	if err != nil {
		return "", err
	}
	switch strings.TrimSpace(string(data)) {
	case "active true":
		return "manager", nil
	case "active false":
		return "worker", nil
	case "inactive false", "pending false", "locked false", "error false":
		return "inactive", nil
	default:
		return "", errors.New("无法确认 Swarm 节点角色")
	}
}

func (run swarmCLI) manager() error {
	role, err := run.role()
	if err != nil {
		return err
	}
	if role != "manager" {
		return errors.New("仅 Swarm 管理节点可执行该操作")
	}
	return nil
}

func (run swarmCLI) rows(cmd string) ([]SwarmRow, error) {
	data, err := run(cmd, 15*time.Second)
	if err != nil {
		return nil, err
	}
	return dockerRows[SwarmRow](data)
}

func (run swarmCLI) list(kind, target string) ([]SwarmRow, error) {
	switch kind {
	case "services", "nodes", "stacks":
		if target != "" {
			return nil, swarmInvalid
		}
	case "tasks", "logs":
		if !swarmID.MatchString(target) {
			return nil, swarmInvalid
		}
	case "resources":
		if !swarmName.MatchString(target) {
			return nil, swarmInvalid
		}
	default:
		return nil, swarmInvalid
	}
	if err := run.manager(); err != nil {
		return nil, err
	}
	switch kind {
	case "services":
		return run.services()
	case "nodes":
		rows, err := run.rows(swarmNodes)
		for i := range rows {
			if rows[i].Role == "" {
				rows[i].Role = "worker"
			} else {
				rows[i].Role = "manager"
			}
		}
		return rows, err
	case "stacks":
		return run.rows(swarmStacks)
	case "resources":
		rows, _, err := run.resources(target, "")
		return rows, err
	default:
		if _, err := run.lookup(swarmServices, target, ""); err != nil {
			return nil, err
		}
		if kind == "tasks" {
			return run.rows(swarmTasks + target)
		}
		data, err := run("docker service logs --tail 100 "+target+" 2>&1", 20*time.Second)
		if err != nil {
			return nil, err
		}
		rows := make([]SwarmRow, 0, 100)
		// Docker can apply --tail per task. Bound the merged streams as well.
		for line := range strings.Lines(string(data)) {
			rows = append(rows, SwarmRow{Text: strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")})
			if len(rows) > 100 {
				rows = rows[1:]
			}
		}
		return rows, nil
	}
}

func (run swarmCLI) services() ([]SwarmRow, error) {
	rows, err := run.rows(swarmServices)
	if err != nil {
		return nil, err
	}
	return run.expandServices(rows)
}

// service ls truncates IDs even with a custom format and has no --no-trunc.
func (run swarmCLI) expandServices(rows []SwarmRow) ([]SwarmRow, error) {
	for batch := rows; len(batch) > 0; {
		n := min(100, len(batch))
		names := make([]string, n)
		pending := make(map[string]int, n)
		for i, row := range batch[:n] {
			if !swarmName.MatchString(row.Name) || !(swarmID.MatchString(row.ID) || swarmShortID.MatchString(row.ID)) {
				return nil, swarmChanged
			}
			names[i], pending[row.Name] = row.Name, i
		}
		labels, err := run.rows(swarmLabels + strings.Join(names, " "))
		if err != nil {
			return nil, err
		}
		if len(labels) != n {
			return nil, swarmChanged
		}
		for _, label := range labels {
			i, ok := pending[label.Name]
			if !ok || !swarmID.MatchString(label.ID) || !strings.HasPrefix(label.ID, batch[i].ID) || batch[i].Stack != "" && label.Stack != batch[i].Stack {
				return nil, swarmChanged
			}
			batch[i].ID, batch[i].Stack = label.ID, label.Stack
			delete(pending, label.Name)
		}
		batch = batch[n:]
	}
	return rows, nil
}

func (run swarmCLI) resources(stack, count string) ([]SwarmRow, string, error) {
	if !swarmName.MatchString(stack) {
		return nil, "", swarmInvalid
	}
	var cmds []string
	for _, kind := range []string{"service", "network", "config", "secret"} {
		cmd := "docker " + kind + " ls"
		if kind == "network" {
			cmd += " --no-trunc"
		}
		cmds = append(cmds, cmd+` --filter label=com.docker.stack.namespace=`+stack+` --format '{"Kind":"`+kind+`","ID":{{json .ID}},"Name":{{json .Name}}}'`)
	}
	rows, err := run.rows(strings.Join(cmds, " && "))
	if err != nil {
		return nil, "", err
	}
	services := 0
	for services < len(rows) && rows[services].Kind == "service" {
		rows[services].Stack = stack
		services++
	}
	if services == 0 || count != "" && strconv.Itoa(services) != count {
		return nil, "", swarmChanged
	}
	if _, err := run.expandServices(rows[:services]); err != nil {
		return nil, "", err
	}
	keys := make([][3]string, len(rows))
	for i, row := range rows {
		if row.Name == "" || !swarmID.MatchString(row.ID) && !(row.Kind == "network" && dockerID.MatchString(row.ID)) {
			return nil, "", swarmChanged
		}
		switch row.Kind {
		case "service":
			if i >= services {
				return nil, "", swarmChanged
			}
		case "network", "config", "secret":
		default:
			return nil, "", swarmChanged
		}
		keys[i] = [3]string{row.Kind, row.ID, row.Name}
	}
	sort.Slice(keys, func(i, j int) bool {
		for k := range keys[i] {
			if keys[i][k] != keys[j][k] {
				return keys[i][k] < keys[j][k]
			}
		}
		return false
	})
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(stack)
	_ = enc.Encode(keys)
	rev := hex.EncodeToString(h.Sum(nil))
	for i := range rows {
		rows[i].Stack, rows[i].Revision = stack, rev
	}
	return rows, rev, nil
}

func (run swarmCLI) lookup(cmd, target, name string) (SwarmRow, error) {
	query := cmd + " --filter id=" + target
	if cmd == swarmServices {
		query = swarmLabels + target
	}
	rows, err := run.rows(query)
	if err != nil {
		return SwarmRow{}, err
	}
	if len(rows) != 1 || rows[0].ID != target || name != "" && rows[0].Name != name {
		return SwarmRow{}, swarmChanged
	}
	return rows[0], nil
}

func (run swarmCLI) action(action, target, name, value string) error {
	if !swarmName.MatchString(name) || action != "removeStack" && !swarmID.MatchString(target) {
		return swarmInvalid
	}
	var cmd string
	switch action {
	case "removeStack":
		if target != name || !dockerID.MatchString(value) {
			return swarmInvalid
		}
		cmd = "docker stack rm " + target
	case "availability":
		if value != "active" && value != "pause" && value != "drain" {
			return swarmInvalid
		}
		cmd = "docker node update --availability " + value + " " + target
	case "scale":
		if !swarmCount.MatchString(value) {
			return swarmInvalid
		}
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return swarmInvalid
		}
		cmd = "docker service scale --detach " + target + "=" + strconv.FormatUint(n, 10)
	case "redeploy", "removeService":
		if value != "" {
			return swarmInvalid
		}
		cmd = "docker service rm " + target
		if action == "redeploy" {
			cmd = "docker service update --detach --force " + target
		}
	default:
		return swarmInvalid
	}
	if err := run.manager(); err != nil {
		return err
	}
	switch action {
	case "removeStack":
		stacks, err := run.rows(swarmStacks)
		if err != nil {
			return err
		}
		count := ""
		for _, stack := range stacks {
			if stack.Name == target {
				count = stack.Replicas
			}
		}
		if count == "" {
			return swarmChanged
		}
		_, rev, err := run.resources(target, count)
		if err != nil {
			return err
		}
		if rev != value {
			return swarmChanged
		}
	case "availability":
		if _, err := run.lookup(swarmNodes, target, name); err != nil {
			return err
		}
	default:
		row, err := run.lookup(swarmServices, target, name)
		if err != nil {
			return err
		}
		if action == "scale" && row.Mode != "replicated" || action == "redeploy" && row.Mode != "replicated" && row.Mode != "global" {
			return swarmInvalid
		}
	}
	_, err := run(cmd, 45*time.Second)
	return err
}
