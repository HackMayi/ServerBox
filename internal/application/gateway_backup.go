package application

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	gatewayBackupFormat = "ServerBoxGateway"
	gatewayBackupLimit  = 8 << 20
)

var gatewayBackupFilters = []runtime.FileFilter{{DisplayName: "ServerBox 网关备份 (*.sbgateway)", Pattern: "*.sbgateway"}}
var gatewayDataFiles = []string{"state.json", "tls.crt", "tls.key", "ssh_host_ed25519", "admin.token"}

type gatewayBackup struct {
	Format  string            `json:"format"`
	Version int               `json:"version"`
	Profile GatewayProfile    `json:"profile"`
	Data    map[string][]byte `json:"data,omitempty"`
}

func (a *Application) GatewayExport(passphrase string) (bool, error) {
	if err := migrationPassword(passphrase); err != nil {
		return false, err
	}
	pkg, err := a.buildGatewayBackup()
	if err != nil {
		return false, err
	}
	plain, err := json.Marshal(pkg)
	if err != nil {
		return false, err
	}
	defer clear(plain)
	sealed, err := migrationSeal(plain, passphrase)
	if err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出网关备份",
		DefaultFilename: "ServerBox-gateway-" + time.Now().Format("20060102-150405") + ".sbgateway",
		Filters:         gatewayBackupFilters,
	})
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".sbgateway") || strings.Contains(filepath.Base(path), ":") {
		return false, errors.New("请使用 .sbgateway 文件名")
	}
	err = backupWriteNew(path, sealed)
	return err == nil, err
}

func (a *Application) GatewayImport(passphrase string) ([]Server, error) {
	if err := migrationPassword(passphrase); err != nil {
		return nil, err
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "导入网关备份", Filters: gatewayBackupFilters})
	if err != nil || path == "" {
		return nil, err
	}
	data, err := migrationRead(path, migrationLimit)
	if err != nil {
		return nil, err
	}
	plain, err := migrationOpen(data, passphrase)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	pkg, err := decodeGatewayBackup(plain)
	if err != nil {
		return nil, err
	}
	if err := gatewayChannelMismatch(pkg.Profile.Channel); err != nil {
		return nil, err
	}
	current, _ := a.loadGateway()
	profile, err := protectGatewayProfile(pkg.Profile)
	if err != nil {
		return nil, err
	}
	if err := a.saveGateway(profile); err != nil {
		return nil, err
	}
	if pkg.Profile.Role == "admin" && len(pkg.Data) > 0 {
		if err := a.restoreGatewayData(current, pkg); err != nil {
			return nil, err
		}
	}
	if pkg.Profile.Role == "member" {
		return a.GatewaySyncServers()
	}
	return a.Servers()
}

func (a *Application) buildGatewayBackup() (gatewayBackup, error) {
	p, err := a.loadGateway()
	if err != nil {
		return gatewayBackup{}, err
	}
	if p.Role == "" || p.URL == "" {
		return gatewayBackup{}, errors.New("请先配置团队网关")
	}
	plain, err := unlockGatewayProfile(p)
	if err != nil {
		return gatewayBackup{}, err
	}
	pkg := gatewayBackup{Format: gatewayBackupFormat, Version: 1, Profile: plain}
	if plain.Role == "admin" {
		if data, err := a.pullGatewayData(plain); err == nil && len(data) > 0 {
			pkg.Data = data
		}
	}
	return pkg, nil
}

func decodeGatewayBackup(plain []byte) (gatewayBackup, error) {
	var pkg gatewayBackup
	if err := json.Unmarshal(plain, &pkg); err != nil {
		return gatewayBackup{}, errors.New("网关备份格式无效")
	}
	if pkg.Format != gatewayBackupFormat || pkg.Version != 1 {
		return gatewayBackup{}, errors.New("网关备份格式无效")
	}
	if err := validateGatewayProfile(pkg.Profile); err != nil {
		return gatewayBackup{}, err
	}
	for name, body := range pkg.Data {
		if !allowedGatewayDataFile(name) || len(body) == 0 || len(body) > gatewayBackupLimit {
			return gatewayBackup{}, errors.New("网关备份数据无效")
		}
	}
	return pkg, nil
}

func validateGatewayProfile(p GatewayProfile) error {
	if p.URL == "" || !strings.HasPrefix(p.URL, "https://") {
		return errors.New("网关备份缺少有效地址")
	}
	switch p.Role {
	case "admin":
		if strings.TrimSpace(p.AdminToken) == "" {
			return errors.New("网关备份缺少管理员令牌")
		}
	case "member":
		if strings.TrimSpace(p.DeviceToken) == "" || strings.TrimSpace(p.DeviceKey) == "" {
			return errors.New("网关备份缺少成员凭据")
		}
	default:
		return errors.New("网关备份角色无效")
	}
	return nil
}

func unlockGatewayProfile(p GatewayProfile) (GatewayProfile, error) {
	var err error
	if p.AdminToken, err = unlockLocal(p.AdminToken); err != nil {
		return GatewayProfile{}, err
	}
	if p.DeviceToken, err = unlockLocal(p.DeviceToken); err != nil {
		return GatewayProfile{}, err
	}
	if p.DeviceKey, err = unlockLocal(p.DeviceKey); err != nil {
		return GatewayProfile{}, err
	}
	return p, nil
}

func protectGatewayProfile(p GatewayProfile) (GatewayProfile, error) {
	var err error
	if p.AdminToken, err = protectLocal(p.AdminToken); err != nil {
		return GatewayProfile{}, err
	}
	if p.DeviceToken, err = protectLocal(p.DeviceToken); err != nil {
		return GatewayProfile{}, err
	}
	if p.DeviceKey, err = protectLocal(p.DeviceKey); err != nil {
		return GatewayProfile{}, err
	}
	return p, nil
}

func allowedGatewayDataFile(name string) bool {
	for _, item := range gatewayDataFiles {
		if item == name {
			return true
		}
	}
	return false
}

func validGatewayDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = gatewayEditionForApp().Dir
	}
	if !strings.HasPrefix(dir, "/") || strings.Contains(dir, "..") || strings.ContainsAny(dir, "\r\n\t") {
		return ""
	}
	return dir
}

func replaceGatewayEnvToken(env, token string) string {
	lines := strings.Split(strings.ReplaceAll(env, "\r\n", "\n"), "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, "SERVERBOX_GATEWAY_ADMIN_TOKEN=") {
			lines[i] = "SERVERBOX_GATEWAY_ADMIN_TOKEN=" + token
			found = true
		}
	}
	if !found {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines[len(lines)-1] = "SERVERBOX_GATEWAY_ADMIN_TOKEN=" + token
			lines = append(lines, "")
		} else {
			lines = append(lines, "SERVERBOX_GATEWAY_ADMIN_TOKEN="+token)
		}
	}
	return strings.Join(lines, "\n")
}

func restoreGatewayHost(current, packed GatewayProfile) (string, string) {
	if current.Role == "admin" && current.DeployServerID != "" && current.DeployServerID != "deploy-manual" {
		dir := current.DeployDir
		if dir == "" {
			dir = packed.DeployDir
		}
		return current.DeployServerID, validGatewayDir(dir)
	}
	if packed.DeployServerID != "" && packed.DeployServerID != "deploy-manual" {
		return packed.DeployServerID, validGatewayDir(packed.DeployDir)
	}
	return "", ""
}

func (a *Application) localServer(id string) (Server, bool, error) {
	if id == "" {
		return Server{}, false, nil
	}
	list, err := a.Servers()
	if err != nil {
		return Server{}, false, err
	}
	for _, s := range list {
		if s.ID == id && !gatewayServer(s) {
			return s, true, nil
		}
	}
	return Server{}, false, nil
}

func (a *Application) pullGatewayData(p GatewayProfile) (map[string][]byte, error) {
	id, dir := restoreGatewayHost(p, p)
	if id == "" || dir == "" {
		return nil, errors.New("无法读取网关数据")
	}
	server, ok, err := a.localServer(id)
	if err != nil || !ok {
		return nil, errors.New("部署主机不在本机服务器列表")
	}
	sess, sid, temp, err := a.openOperationSession(server)
	if err != nil {
		return nil, err
	}
	if temp {
		defer a.Close(sid)
	}
	out := map[string][]byte{}
	for _, name := range gatewayDataFiles {
		body, err := a.downloadFile(sess, dir+"/data/"+name)
		if err != nil {
			if name == "state.json" {
				return nil, err
			}
			continue
		}
		out[name] = body
	}
	if len(out["state.json"]) == 0 {
		return nil, errors.New("网关数据不完整")
	}
	return out, nil
}

func (a *Application) restoreGatewayData(current GatewayProfile, pkg gatewayBackup) error {
	id, dir := restoreGatewayHost(current, pkg.Profile)
	if id == "" || dir == "" {
		return nil
	}
	server, ok, err := a.localServer(id)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	sess, sid, temp, err := a.openOperationSession(server)
	if err != nil {
		return err
	}
	if temp {
		defer a.Close(sid)
	}
	if _, err := a.sessionExecTimeout(sess, "cd "+shellQuote(dir)+" && (docker compose stop || docker-compose stop || docker stop "+shellQuote(gatewayContainerName(pkg.Profile))+") </dev/null", 2*time.Minute); err != nil {
		return fmt.Errorf("停止网关失败：%w", err)
	}
	if _, err := a.sessionExec(sess, "mkdir -p "+shellQuote(dir+"/data")); err != nil {
		return err
	}
	for _, name := range gatewayDataFiles {
		body := pkg.Data[name]
		if len(body) == 0 {
			continue
		}
		if err := a.writeRemoteBytes(sess, dir+"/data/"+name, body); err != nil {
			return err
		}
	}
	env, err := a.downloadFile(sess, dir+"/gateway.env")
	if err != nil {
		channel := reportedGatewayChannel(pkg.Profile.Channel)
		if channel == "" {
			channel = gatewayEditionForApp().Channel
		}
		env = []byte(fmt.Sprintf("SERVERBOX_GATEWAY_DATA=/data\nSERVERBOX_GATEWAY_HTTPS=:%d\nSERVERBOX_GATEWAY_SSH=:%d\nSERVERBOX_GATEWAY_NAME=%s\nSERVERBOX_GATEWAY_HOST=%s\nSERVERBOX_GATEWAY_ADMIN_TOKEN=%s\nSERVERBOX_GATEWAY_CHANNEL=%s\n", pkg.Profile.HTTPSPort, pkg.Profile.SSHPort, pkg.Profile.Name, pkg.Profile.SSHHost, pkg.Profile.AdminToken, channel))
	} else {
		env = []byte(replaceGatewayEnvToken(string(env), pkg.Profile.AdminToken))
	}
	if err := a.writeRemoteBytes(sess, dir+"/gateway.env", env); err != nil {
		return err
	}
	if _, err := a.sessionExec(sess, "chmod 600 "+shellQuote(dir+"/gateway.env")+" "+shellQuote(dir+"/data")+"/* 2>/dev/null || true"); err != nil {
		return err
	}
	if _, err := a.sessionExecTimeout(sess, "cd "+shellQuote(dir)+" && (docker compose up -d || docker-compose up -d || docker start "+shellQuote(gatewayContainerName(pkg.Profile))+") </dev/null", 5*time.Minute); err != nil {
		return fmt.Errorf("启动网关失败：%w", err)
	}
	profile := pkg.Profile
	var health struct {
		OK bool `json:"ok"`
	}
	var last error
	for i := 0; i < 20; i++ {
		time.Sleep(500 * time.Millisecond)
		last = gatewayDo(profile, "", "GET", "/v1/health", nil, &health)
		if last == nil && health.OK {
			return nil
		}
	}
	if last != nil {
		return fmt.Errorf("网关恢复后健康检查失败：%w", last)
	}
	return errors.New("网关恢复后健康检查失败")
}

func (a *Application) downloadFile(s *session, remotePath string) ([]byte, error) {
	c, err := sftp.NewClient(s.client)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	f, err := c.Open(remotePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, gatewayBackupLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > gatewayBackupLimit {
		return nil, errors.New("远程文件无效")
	}
	return data, nil
}

func (a *Application) writeRemoteBytes(s *session, remotePath string, data []byte) error {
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
	_, err = f.Write(data)
	return err
}
