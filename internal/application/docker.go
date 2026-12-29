package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"serverbox/internal/remote"
	"strings"
	"time"
)

// Project only the displayed fields on the host. Full inspect/ps data can include credentials.
const (
	dockerPS      = `docker container ls -a --no-trunc --format '{"ID":{{json .ID}},"Name":{{json .Names}},"Image":{{json .Image}},"State":{{json .State}},"Status":{{json .Status}},"Ports":{{json .Ports}},"Project":{{json (.Label "com.docker.compose.project")}},"Service":{{json (.Label "com.docker.compose.service")}},"SwarmID":{{json (.Label "com.docker.swarm.service.id")}},"SwarmName":{{json (.Label "com.docker.swarm.service.name")}},"TaskID":{{json (.Label "com.docker.swarm.task.id")}},"Stack":{{json (.Label "com.docker.stack.namespace")}}}'`
	dockerUsage   = `docker stats --no-stream --no-trunc --format '{"ID":{{json .ID}},"CPU":{{json .CPUPerc}},"Memory":{{json .MemUsage}},"MemPercent":{{json .MemPerc}}}'`
	dockerImages  = `docker image ls --no-trunc --format '{"ID":{{json .ID}},"Repository":{{json .Repository}},"Tag":{{json .Tag}},"Size":{{json .Size}},"Created":{{json .CreatedSince}}}'`
	dockerInspect = `docker container inspect --format '{"Created":{{json .Created}},"Started":{{json .State.StartedAt}},"ExitCode":{{json .State.ExitCode}},"RestartCount":{{json .RestartCount}},"Network":{{json .HostConfig.NetworkMode}},"RestartPolicy":{{json .HostConfig.RestartPolicy.Name}},"Mounts":[{{range $i,$m := .Mounts}}{{if $i}},{{end}}{"Type":{{json $m.Type}},"Source":{{json $m.Source}},"Destination":{{json $m.Destination}},"RW":{{json $m.RW}}}{{end}}]}' `
)

var (
	dockerID       = regexp.MustCompile(`^[a-f0-9]{64}$`)
	dockerRef      = regexp.MustCompile(`^(?:[a-z0-9]+(?:[.-][a-z0-9]+)*(?::[0-9]{1,5})?/)?[a-z0-9]+(?:(?:[._/]|__|-+)[a-z0-9]+)*(?::[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127})?(?:@sha256:[0-9a-f]{64})?$`)
	dockerInvalid  = errors.New("Docker 参数无效，请检查容器 ID 或镜像名称与标签")
	dockerOverflow = errors.New("Docker 输出超过上限，请缩小数据规模后重试")
)

type DockerContainer struct {
	ID, Name, Image, State, Status, Ports, Project, Service string
	SwarmID, SwarmName, TaskID, Stack                       string
}
type DockerStat struct{ ID, CPU, Memory, MemPercent string }
type DockerImage struct{ ID, Repository, Tag, Size, Created string }
type DockerMount struct {
	Type, Source, Destination string
	RW                        bool
}
type DockerDetail struct {
	Created, Started, Network, RestartPolicy string
	ExitCode, RestartCount                   int
	Mounts                                   []DockerMount
}

func dockerFailure(stderr string) error {
	text := strings.ToLower(stderr)
	switch {
	case strings.Contains(text, "permission denied"), strings.Contains(text, "operation not permitted"), strings.Contains(text, "access is denied"):
		return errors.New("当前 SSH 用户无权访问 Docker，请联系管理员授权。不会自动提权")
	case strings.Contains(text, "docker: not found"), strings.Contains(text, "docker: command not found"):
		return errors.New("未找到 Docker CLI，请检查安装和 PATH")
	case strings.Contains(text, "cannot connect"), strings.Contains(text, "connection refused"):
		return errors.New("无法连接 Docker，请检查守护进程和当前上下文")
	case strings.Contains(text, "conflict"), strings.Contains(text, "being used"):
		return errors.New("资源被占用或有多个标签，未强制删除")
	case strings.Contains(text, "unauthorized"), strings.Contains(text, "access denied"):
		return errors.New("镜像仓库拒绝访问，请检查名称和登录权限")
	case strings.Contains(text, "no such"):
		return errors.New("资源已不存在，请刷新列表")
	default:
		return errors.New("Docker 命令失败，请检查 SSH 连接、Docker 版本和资源状态")
	}
}

func (a *Application) dockerRun(id, cmd string, timeout time.Duration) ([]byte, error) {
	v, ok := a.sessions.Load(id)
	s, _ := v.(*session)
	if !ok || s == nil || s.client == nil {
		return nil, errors.New("SSH 会话未连接")
	}
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	defer stop()
	result := remote.Run(ctx, remote.Options{StdoutLimit: 2 << 20, StderrLimit: 32 << 10, Overflow: dockerOverflow}, func(ctx context.Context, out, stderr io.Writer) error {
		return remote.Execute(ctx, s.client, cmd, out, stderr, nil, 0, nil)
	})
	if result.Cause == dockerOverflow {
		return nil, dockerOverflow
	}
	if result.Cause != nil {
		return nil, errors.New("Docker 请求超时，远端操作可能仍在进行，请刷新核对")
	}
	if result.Err != nil {
		return nil, dockerFailure(string(result.Stderr))
	}
	return result.Stdout, nil
}

func dockerRows[T any](data []byte) ([]T, error) {
	rows := make([]T, 0)
	for line := range bytes.Lines(data) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row T
		if len(rows) >= 5000 {
			return nil, dockerOverflow
		}
		if json.Unmarshal(line, &row) != nil {
			return nil, errors.New("无法解析 Docker 输出，请检查 CLI 版本")
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (a *Application) DockerContainers(id string) ([]DockerContainer, error) {
	data, err := a.dockerRun(id, dockerPS, 15*time.Second)
	if err != nil {
		return nil, err
	}
	return dockerRows[DockerContainer](data)
}
func (a *Application) DockerStats(id string) ([]DockerStat, error) {
	data, err := a.dockerRun(id, dockerUsage, 12*time.Second)
	if err != nil {
		return nil, err
	}
	return dockerRows[DockerStat](data)
}
func (a *Application) DockerImages(id string) ([]DockerImage, error) {
	data, err := a.dockerRun(id, dockerImages, 15*time.Second)
	if err != nil {
		return nil, err
	}
	return dockerRows[DockerImage](data)
}
func (a *Application) DockerInspect(id, target string) (DockerDetail, error) {
	var detail DockerDetail
	if !dockerID.MatchString(target) {
		return detail, dockerInvalid
	}
	data, err := a.dockerRun(id, dockerInspect+target, 12*time.Second)
	if err != nil {
		return detail, err
	}
	if json.Unmarshal(data, &detail) != nil {
		return DockerDetail{}, errors.New("无法解析容器详情")
	}
	return detail, nil
}

func dockerCommand(action, target string) (string, error) {
	switch action {
	case "start", "stop", "restart":
		if dockerID.MatchString(target) {
			return "docker container " + action + " " + target, nil
		}
	case "removeContainer":
		if dockerID.MatchString(target) {
			return "docker container rm " + target, nil
		}
	case "pull":
		if len(target) <= 255 && dockerRef.MatchString(target) {
			return "docker image pull " + target, nil
		}
	case "remove":
		if strings.HasPrefix(target, "sha256:") && dockerID.MatchString(strings.TrimPrefix(target, "sha256:")) {
			return "docker image rm " + target, nil
		}
	}
	return "", dockerInvalid
}
func (a *Application) DockerAction(id, action, target string) error {
	if action != "pull" && action != "remove" {
		return containerAction(id, action, target, a.dockerRun, a.DockerSwarmRole)
	}
	cmd, err := dockerCommand(action, target)
	if err != nil {
		return err
	}
	timeout := 45 * time.Second
	if action == "pull" {
		timeout = 5 * time.Minute
	}
	_, err = a.dockerRun(id, cmd, timeout)
	return err
}
