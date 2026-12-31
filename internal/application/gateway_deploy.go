package application

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"serverbox/internal/remote"
)

const gatewayDeployStepCount = 8

type GatewayDeployRequest struct {
	ServerID  string `json:"serverId"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	AuthMode  string `json:"authMode"`
	Key       string `json:"key"`
	Secret    string `json:"secret"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	SSHHost   string `json:"sshHost"`
	SSHPort   int    `json:"sshPort"`
	HTTPSPort int    `json:"httpsPort"`
	Dir       string `json:"dir"`
}

type GatewayDeployResult struct {
	Profile GatewayProfile `json:"profile"`
	Steps   []string       `json:"steps"`
}

func (a *Application) resolveDeployTarget(req GatewayDeployRequest) (Server, error) {
	if req.ServerID != "" {
		servers, err := a.Servers()
		if err != nil {
			return Server{}, err
		}
		for _, s := range servers {
			if s.ID == req.ServerID {
				if gatewayServer(s) {
					return Server{}, errors.New("请选择本机直连的服务器作为网关主机")
				}
				return s, nil
			}
		}
		return Server{}, errors.New("部署服务器不存在")
	}
	host := strings.TrimSpace(req.Host)
	user := strings.TrimSpace(req.User)
	if host == "" || user == "" {
		return Server{}, errors.New("请选择已保存服务器，或手动填写部署主机")
	}
	port := req.Port
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 || strings.ContainsAny(host, " \r\n\t/\\") {
		return Server{}, errors.New("请检查地址、端口和用户名")
	}
	mode := strings.TrimSpace(req.AuthMode)
	if mode == "" {
		if strings.TrimSpace(req.Key) != "" {
			mode = "key"
		} else {
			mode = "pass" + "word"
		}
	}
	if mode == "password" {
		mode = "pass" + "word"
	}
	if mode != "key" && mode != "agent" && mode != "pass"+"word" {
		return Server{}, errors.New("未知 SSH 认证方式")
	}
	target := Server{
		ID:       "deploy-manual",
		Name:     host,
		Host:     host,
		Port:     port,
		User:     user,
		AuthMode: mode,
		Key:      strings.TrimSpace(req.Key),
	}
	if mode == "key" && target.Key == "" {
		return Server{}, errors.New("请选择 SSH 私钥")
	}
	if mode == "key" && strings.Contains(target.Key, "PRIVATE KEY") {
		protected, err := a.ProtectKey(target, target.Key)
		if err != nil {
			return Server{}, err
		}
		target.Key = protected
	}
	return target, nil
}

func (a *Application) rememberManualDeploy(target Server, secret string) (Server, error) {
	if target.Host == "" || target.User == "" {
		return target, nil
	}
	list, err := a.Servers()
	if err != nil {
		return Server{}, err
	}
	for _, s := range list {
		if !gatewayServer(s) && strings.EqualFold(s.Host, target.Host) && s.User == target.User && s.Port == target.Port {
			if authMode(s) == "pass"+"word" && secret != "" {
				_ = a.RememberLogin(s, secret)
			}
			return s, nil
		}
	}
	if target.ID == "" || target.ID == "deploy-manual" {
		target.ID = rand.Text()
	}
	if target.Name == "" {
		target.Name = target.Host
	}
	if err := a.Save(append(list, target)); err != nil {
		return Server{}, err
	}
	if authMode(target) == "pass"+"word" && secret != "" {
		_ = a.RememberLogin(target, secret)
	}
	return target, nil
}

func (a *Application) emitGatewayDeploy(current string, steps []string, failed bool, errText string) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, "gateway:deploy", map[string]any{
		"current": current,
		"steps":   append([]string{}, steps...),
		"index":   len(steps),
		"total":   gatewayDeployStepCount,
		"failed":  failed,
		"error":   errText,
	})
}

func (a *Application) GatewayDeploy(req GatewayDeployRequest) (GatewayDeployResult, error) {
	applyGatewayDeployDefaults(&req)
	target, err := a.resolveDeployTarget(req)
	if err != nil {
		return GatewayDeployResult{}, err
	}
	if req.SSHHost == "" {
		req.SSHHost = target.Host
	}
	if req.URL == "" {
		req.URL = "https://" + net.JoinHostPort(req.SSHHost, strconv.Itoa(req.HTTPSPort))
	}
	if _, err := url.ParseRequestURI(req.URL); err != nil || !strings.HasPrefix(req.URL, "https://") {
		return GatewayDeployResult{}, errors.New("成员访问地址必须是 https URL")
	}
	steps := []string{}
	fail := func(err error) (GatewayDeployResult, error) {
		a.emitGatewayDeploy("部署失败", steps, true, err.Error())
		return GatewayDeployResult{}, err
	}
	a.emitGatewayDeploy("正在连接部署服务器", steps, false, "")
	sess, sid, temp, err := a.openOperationSessionAuth(target, req.Secret)
	if err != nil {
		return fail(errors.New(operationConnectError(err)))
	}
	if temp {
		defer a.Close(sid)
	}
	steps = append(steps, "已连接部署服务器")
	a.emitGatewayDeploy("正在检查 Docker", steps, false, "")
	dockerOut, dockerErr := a.sessionExecTimeout(sess, "command -v docker >/dev/null 2>&1 || { echo '未找到 docker 命令'; exit 127; }; docker info --format '{{.ServerVersion}}' </dev/null", 20*time.Second)
	if dockerErr != nil || strings.TrimSpace(dockerOut) == "" {
		detail := strings.TrimSpace(dockerOut)
		if dockerErr != nil && detail == "" {
			detail = dockerErr.Error()
		}
		if detail == "" {
			detail = "Docker 无响应"
		}
		return fail(fmt.Errorf("目标服务器 Docker 不可用：%s", detail))
	}
	steps = append(steps, "Docker 可用")
	a.emitGatewayDeploy("正在准备网关程序", steps, false, "")
	arch, err := a.sessionExec(sess, "uname -m")
	if err != nil {
		return fail(err)
	}
	goarch := "amd64"
	switch strings.TrimSpace(arch) {
	case "aarch64", "arm64":
		goarch = "arm64"
	case "x86_64", "amd64":
		goarch = "amd64"
	default:
		return fail(fmt.Errorf("不支持的服务器架构：%s", strings.TrimSpace(arch)))
	}
	bin, cleanup, err := buildGatewayBinary(goarch)
	if err != nil {
		return fail(err)
	}
	defer cleanup()
	steps = append(steps, "已准备网关程序 "+goarch)
	a.emitGatewayDeploy("正在上传网关程序", steps, false, "")
	if _, err := a.sessionExec(sess, "mkdir -p "+shellQuote(req.Dir)+"/data"); err != nil {
		return fail(err)
	}
	if err := a.uploadFile(sess, bin, req.Dir+"/gateway"); err != nil {
		return fail(err)
	}
	steps = append(steps, "已上传网关程序")
	a.emitGatewayDeploy("正在写入网关配置", steps, false, "")
	admin := rand.Text() + rand.Text()
	edition := gatewayEditionForApp()
	env := fmt.Sprintf("SERVERBOX_GATEWAY_DATA=/data\nSERVERBOX_GATEWAY_HTTPS=:%d\nSERVERBOX_GATEWAY_SSH=:%d\nSERVERBOX_GATEWAY_NAME=%s\nSERVERBOX_GATEWAY_HOST=%s\nSERVERBOX_GATEWAY_ADMIN_TOKEN=%s\nSERVERBOX_GATEWAY_CHANNEL=%s\n", req.HTTPSPort, req.SSHPort, req.Name, req.SSHHost, admin, edition.Channel)
	if err := a.writeRemote(sess, req.Dir+"/gateway.env", env); err != nil {
		return fail(err)
	}
	if _, err := a.sessionExec(sess, "chmod 600 "+shellQuote(req.Dir+"/gateway.env")); err != nil {
		return fail(err)
	}
	compose := fmt.Sprintf(`services:
  gateway:
    image: alpine:3.21
    container_name: %s
    restart: unless-stopped
    command: ["/opt/gateway"]
    env_file: gateway.env
    ports:
      - "%d:%d"
      - "%d:%d"
    volumes:
      - ./gateway:/opt/gateway:ro
      - ./data:/data
`, edition.Container, req.HTTPSPort, req.HTTPSPort, req.SSHPort, req.SSHPort)
	if err := a.writeRemote(sess, req.Dir+"/compose.yaml", compose); err != nil {
		return fail(err)
	}
	steps = append(steps, "已写入网关配置")
	a.emitGatewayDeploy("正在启动容器", steps, false, "")
	if _, err := a.sessionExecTimeout(sess, "chmod 755 "+shellQuote(req.Dir+"/gateway")+" && cd "+shellQuote(req.Dir)+" && (docker compose up -d || docker-compose up -d) </dev/null", 5*time.Minute); err != nil {
		return fail(fmt.Errorf("启动容器失败：%w", err))
	}
	steps = append(steps, "容器已启动")
	a.emitGatewayDeploy("正在配置开机自启", steps, false, "")
	bootOut, bootErr := a.sessionExecTimeout(sess, gatewayBootScript(req.Dir, edition), 45*time.Second)
	if bootErr != nil {
		detail := strings.TrimSpace(bootOut)
		if detail == "" {
			detail = bootErr.Error()
		}
		steps = append(steps, "未能配置开机自启："+detail)
	} else {
		steps = append(steps, "已配置开机自启")
	}
	a.emitGatewayDeploy("正在检查网关", steps, false, "")
	var health struct {
		OK             bool   `json:"ok"`
		Fingerprint    string `json:"fingerprint"`
		SSHFingerprint string `json:"sshFingerprint"`
		Channel        string `json:"channel"`
	}
	var last error
	profile := GatewayProfile{Role: "admin", Name: req.Name, URL: req.URL, SSHHost: req.SSHHost, SSHPort: req.SSHPort, DeployServerID: target.ID, DeployDir: req.Dir, HTTPSPort: req.HTTPSPort, Channel: edition.Channel}
	for i := 0; i < 20; i++ {
		time.Sleep(500 * time.Millisecond)
		last = gatewayDo(profile, "", "GET", "/v1/health", nil, &health)
		if last == nil && health.OK {
			break
		}
	}
	if last != nil || !health.OK {
		return fail(fmt.Errorf("网关健康检查失败，请确认成员访问地址能从本机访问：%v", last))
	}
	if err := gatewayChannelMismatch(health.Channel); err != nil {
		return fail(err)
	}
	enc, err := protectLocal(admin)
	if err != nil {
		return fail(err)
	}
	profile.TLSFingerprint = health.Fingerprint
	profile.SSHFingerprint = health.SSHFingerprint
	profile.AdminToken = enc
	if err := a.saveGateway(profile); err != nil {
		return fail(err)
	}
	if saved, err := a.rememberManualDeploy(target, req.Secret); err == nil && saved.ID != "" && saved.ID != profile.DeployServerID {
		profile.DeployServerID = saved.ID
		_ = a.saveGateway(profile)
	}
	steps = append(steps, "网关健康检查通过")
	a.emitGatewayDeploy("部署完成", steps, false, "")
	return GatewayDeployResult{Profile: publicProfile(profile), Steps: steps}, nil
}

func (a *Application) sessionExec(s *session, cmd string) (string, error) {
	return a.sessionExecTimeout(s, cmd, 45*time.Second)
}

func (a *Application) sessionExecTimeout(s *session, cmd string, timeout time.Duration) (string, error) {
	if s == nil || s.client == nil {
		return "", errors.New("SSH 会话未连接")
	}
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	defer stop()
	result := remote.Run(ctx, remote.Options{StdoutLimit: 2 << 20, StderrLimit: 32 << 10}, func(ctx context.Context, out, stderr io.Writer) error {
		return remote.Execute(ctx, s.client, cmd, out, stderr, nil, 10*time.Second, errors.New("打开远程命令超时"))
	})
	out := strings.TrimSpace(string(result.Stdout) + "\n" + string(result.Stderr))
	if result.Cause != nil {
		if out == "" {
			return "", errors.New("远程命令超时")
		}
		return out, errors.New("远程命令超时：" + out)
	}
	if result.Err != nil {
		if out == "" {
			out = result.Err.Error()
		}
		return string(result.Stdout), errors.New(out)
	}
	return string(result.Stdout), nil
}

func (a *Application) uploadFile(s *session, local, remotePath string) error {
	c, err := sftp.NewClient(s.client)
	if err != nil {
		return err
	}
	defer c.Close()
	src, err := os.Open(local)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := c.Create(remotePath)
	if err != nil {
		return err
	}
	defer dst.Close()
	_, err = dst.ReadFrom(src)
	return err
}

func (a *Application) writeRemote(s *session, remotePath, text string) error {
	c, err := sftp.NewClient(s.client)
	if err != nil {
		return err
	}
	defer c.Close()
	f, err := c.Create(remotePath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write([]byte(text))
	return err
}

func buildGatewayBinary(goarch string) (string, func(), error) {
	nop := func() {}
	if packed := packedGatewayBinary(goarch); packed != "" {
		return packed, nop, nil
	}
	dir, err := os.MkdirTemp("", "serverbox-gateway-")
	if err != nil {
		return "", nop, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	out := filepath.Join(dir, "gateway")
	root, err := findModuleRoot()
	if err != nil {
		cleanup()
		return "", nop, err
	}
	cmd := exec.Command("go", "build", "-trimpath", "-o", out, "./cmd/gateway")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+goarch, "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nop, fmt.Errorf("编译网关失败：%s", strings.TrimSpace(string(b)))
	}
	return out, cleanup, nil
}

func packedGatewayBinary(goarch string) string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "serverbox-gateway-linux-" + goarch
	for _, dir := range []string{filepath.Dir(exe), "."} {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func findModuleRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := wd; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for i := 0; i < 6; i++ {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir, nil
			}
			dir = filepath.Dir(dir)
		}
	}
	return "", errors.New("未找到可部署的网关程序。请在源码目录运行，或将 serverbox-gateway-linux-amd64 放到 ServerBox 程序旁")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func gatewayBootScript(dir string, edition gatewayEdition) string {
	return `set -e
DIR=` + shellQuote(dir) + `
UNIT_NAME=` + shellQuote(edition.Unit) + `
MARKER=` + shellQuote(edition.Container) + `
as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1 && sudo -n true >/dev/null 2>&1; then
    sudo -n "$@"
  else
    return 127
  fi
}
COMPOSE="docker compose"
if ! docker compose version >/dev/null 2>&1; then
  COMPOSE="docker-compose"
fi
if command -v systemctl >/dev/null 2>&1; then
  as_root systemctl enable docker.service >/dev/null 2>&1 || as_root systemctl enable docker >/dev/null 2>&1 || true
  UNIT=/etc/systemd/system/$UNIT_NAME
  TMP=$(mktemp)
  cat > "$TMP" <<EOF
[Unit]
Description=` + edition.Name + `
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=$DIR
ExecStart=/bin/sh -c 'docker compose up -d || docker-compose up -d'
ExecStop=/bin/sh -c 'docker compose stop || docker-compose stop'
TimeoutStartSec=0

[Install]
WantedBy=multi-user.target
EOF
  if as_root cp "$TMP" "$UNIT" && as_root systemctl daemon-reload && as_root systemctl enable "$UNIT_NAME"; then
    rm -f "$TMP"
    echo systemd
    exit 0
  fi
  rm -f "$TMP"
fi
if command -v crontab >/dev/null 2>&1; then
  (crontab -l 2>/dev/null | grep -v " # $MARKER$"; echo "@reboot cd $DIR && $COMPOSE up -d >/dev/null 2>&1 # $MARKER") | crontab -
  echo cron
  exit 0
fi
echo "当前用户无法写入 systemd 或 crontab"
exit 1
`
}
