package application

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *Application) GatewayRemove(uninstall bool) ([]Server, error) {
	return a.gatewayRemove(uninstall, GatewayDeployRequest{})
}

func (a *Application) GatewayRemoveDeploy(req GatewayDeployRequest) ([]Server, error) {
	return a.gatewayRemove(true, req)
}

func (a *Application) gatewayRemove(uninstall bool, req GatewayDeployRequest) ([]Server, error) {
	p, err := a.loadGateway()
	if err != nil {
		return nil, err
	}
	if p.URL == "" {
		return nil, errors.New("当前没有已配置的团队网关")
	}
	if p.Role == "admin" {
		if err := a.uninstallGateway(p, req); err != nil {
			return nil, err
		}
	} else if uninstall {
		return nil, errors.New("只有管理员可以卸载远程网关")
	}
	if p.Role == "member" {
		if err := a.dropGatewayServers(); err != nil {
			return nil, err
		}
	}
	if err := a.clearGateway(); err != nil {
		return nil, err
	}
	return a.Servers()
}

func (a *Application) uninstallGateway(p GatewayProfile, req GatewayDeployRequest) error {
	server, dir, err := a.gatewayDeployTarget(p)
	if err != nil {
		if strings.TrimSpace(req.Host) == "" || strings.TrimSpace(req.User) == "" {
			return err
		}
		server, err = a.resolveDeployTarget(req)
		if err != nil {
			return err
		}
		dir = validGatewayDir(p.DeployDir)
		if dir == "" {
			dir = gatewayEditionOf(p, p.DeployDir).Dir
		}
	}
	sess, sid, temp, err := a.openOperationSessionAuth(server, req.Secret)
	if err != nil {
		return err
	}
	if temp {
		defer a.Close(sid)
	}
	_, err = a.sessionExecTimeout(sess, gatewayRemoveScript(dir, gatewayEditionOf(p, dir)), 3*time.Minute)
	return err
}

func (a *Application) gatewayDeployTarget(p GatewayProfile) (Server, string, error) {
	dir := validGatewayDir(p.DeployDir)
	if dir == "" {
		dir = gatewayEditionOf(p, p.DeployDir).Dir
	}
	if p.DeployServerID != "" && p.DeployServerID != "deploy-manual" {
		server, ok, err := a.localServer(p.DeployServerID)
		if err != nil {
			return Server{}, "", err
		}
		if ok {
			return server, dir, nil
		}
	}
	host := gatewayHostName(p)
	if host == "" {
		return Server{}, "", errors.New("无法定位部署主机，无法删除服务器上的网关")
	}
	list, err := a.Servers()
	if err != nil {
		return Server{}, "", err
	}
	var matches []Server
	for _, s := range list {
		if !gatewayServer(s) && strings.EqualFold(s.Host, host) {
			matches = append(matches, s)
		}
	}
	if len(matches) == 1 {
		return matches[0], dir, nil
	}
	if len(matches) > 1 {
		return Server{}, "", errors.New("找到多台同地址服务器，请保留部署网关的那台后再删除")
	}
	return Server{}, "", errors.New("找不到部署主机，无法删除服务器上的网关。请先把该服务器加回列表")
}

func gatewayHostName(p GatewayProfile) string {
	if host := strings.TrimSpace(p.SSHHost); host != "" {
		return host
	}
	u, err := url.Parse(p.URL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func gatewayEditionOf(p GatewayProfile, dir string) gatewayEdition {
	if p.Channel != "" {
		return gatewayEditionFor(p.Channel)
	}
	if strings.Contains(dir, "serverbox-gateway-dev") {
		return gatewayEditionFor("dev")
	}
	if dir == "/opt/serverbox-gateway" {
		return gatewayEditionFor("release")
	}
	return gatewayEditionForApp()
}

func (a *Application) dropGatewayServers() error {
	list, err := a.Servers()
	if err != nil {
		return err
	}
	kept := make([]Server, 0, len(list))
	for _, s := range list {
		if !gatewayServer(s) {
			kept = append(kept, s)
		}
	}
	return a.Save(kept)
}

func (a *Application) clearGateway() error {
	path := filepath.Join(a.dir, "gateway.json")
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func gatewayRemoveScript(dir string, edition gatewayEdition) string {
	return `set -e
DIR=` + shellQuote(dir) + `
UNIT_NAME=` + shellQuote(edition.Unit) + `
MARKER=` + shellQuote(edition.Container) + `
CONTAINER=` + shellQuote(edition.Container) + `
as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1 && sudo -n true >/dev/null 2>&1; then
    sudo -n "$@"
  else
    return 127
  fi
}
if [ -d "$DIR" ]; then
  cd "$DIR"
  docker compose down --remove-orphans >/dev/null 2>&1 || docker-compose down --remove-orphans >/dev/null 2>&1 || true
fi
docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
if command -v systemctl >/dev/null 2>&1; then
  as_root systemctl disable --now "$UNIT_NAME" >/dev/null 2>&1 || true
  as_root rm -f "/etc/systemd/system/$UNIT_NAME" >/dev/null 2>&1 || true
  as_root systemctl daemon-reload >/dev/null 2>&1 || true
fi
if command -v crontab >/dev/null 2>&1; then
  crontab -l 2>/dev/null | grep -v " # $MARKER$" | crontab - || true
fi
if [ -d "$DIR" ]; then
  rm -rf "$DIR"
fi
echo removed
`
}
