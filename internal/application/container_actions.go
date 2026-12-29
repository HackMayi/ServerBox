package application

import (
	"encoding/json"
	"errors"
	"time"
)

const taskInspectCommand = `docker inspect --type task --format '{"ID":{{json .ID}},"ServiceID":{{json .ServiceID}},"Desired":{{json .DesiredState}},"State":{{json .Status.State}},"ContainerID":{{json .Status.ContainerStatus.ContainerID}}}' `

type containerRunner func(string, string, time.Duration) ([]byte, error)

func containerAction(id, action, target string, run containerRunner, role func(string) (string, error)) error {
	operation := action
	switch action {
	case "stopRemove", "cleanupTask":
		operation = "removeContainer"
	case "start", "stop", "restart", "removeContainer":
	default:
		return dockerInvalid
	}
	cmd, err := dockerCommand(operation, target)
	if err != nil {
		return err
	}

	data, err := run(id, dockerPS+" --filter id="+target, 15*time.Second)
	if err != nil {
		return err
	}
	var c DockerContainer
	if json.Unmarshal(data, &c) != nil || c.ID != target || c.State == "" {
		return errors.New("无法确认容器身份或状态，请刷新列表")
	}
	if action != "cleanupTask" && (c.SwarmID != "" || c.SwarmName != "" || c.TaskID != "" || c.Stack != "") {
		return errors.New("请通过 Swarm 服务管理任务容器")
	}
	switch action {
	case "removeContainer":
		if c.State != "created" && c.State != "exited" && c.State != "dead" {
			return errors.New("仅可删除已创建、已退出或已失效的容器")
		}
	case "stopRemove":
		if c.State != "running" {
			return errors.New("仅可停止并删除运行中的容器")
		}
		if _, err := run(id, "docker container stop "+target, 45*time.Second); err != nil {
			return err
		}
	case "cleanupTask":
		if err := verifyHistoricalTask(id, c, run, role); err != nil {
			return err
		}
	}
	_, err = run(id, cmd, 45*time.Second)
	return err
}

func verifyHistoricalTask(id string, c DockerContainer, run containerRunner, role func(string) (string, error)) error {
	unconfirmed := errors.New("无法确认容器属于已失效的 Swarm 历史任务，已取消清理")
	if (c.State != "exited" && c.State != "dead") || !swarmID.MatchString(c.TaskID) || !swarmID.MatchString(c.SwarmID) {
		return unconfirmed
	}
	r, err := role(id)
	if err != nil {
		return err
	}
	if r != "manager" {
		return errors.New("仅 Swarm 管理节点可清理历史任务容器")
	}
	data, err := run(id, taskInspectCommand+c.TaskID, 15*time.Second)
	if err != nil {
		return err
	}
	var task struct{ ID, ServiceID, Desired, State, ContainerID string }
	if json.Unmarshal(data, &task) != nil || task.ID != c.TaskID || task.ServiceID != c.SwarmID || task.ContainerID != c.ID {
		return unconfirmed
	}
	if task.Desired != "shutdown" && task.Desired != "remove" {
		return unconfirmed
	}
	switch task.State {
	case "complete", "shutdown", "failed", "rejected", "remove", "orphaned":
		return nil
	default:
		return unconfirmed
	}
}
