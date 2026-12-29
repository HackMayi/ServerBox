package application

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const mcpPolicyFile = "mcp-policy.json"

type MCPGrant struct {
	Service   string `json:"service"`
	Container string `json:"container"`
	Directory string `json:"directory"`
	File      string `json:"file"`
	Runbook   string `json:"runbook"`
	Write     bool   `json:"write"`
	All       bool   `json:"all,omitempty"`
}

type MCPPolicy struct {
	Enabled    bool                `json:"enabled"`
	Restricted bool                `json:"restricted,omitempty"`
	Disabled   []string            `json:"disabled,omitempty"`
	Grants     map[string]MCPGrant `json:"grants"`
}

func mcpFullGrant() MCPGrant {
	return MCPGrant{All: true, Write: true, Runbook: "reload-nginx"}
}

// MCPProfile resolves an existing workspace without acquiring the GUI's exclusive lock.
func MCPProfile(root, workspace string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", errors.New("工作区根目录必须是绝对路径")
	}
	dir := filepath.Clean(root)
	if workspace != "" {
		if !productWorkspaceID.MatchString(workspace) {
			return "", errors.New("非法工作区 ID")
		}
		dir = filepath.Join(dir, "workspaces", workspace)
	}
	if err := productSafeDirectory(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func (p MCPPolicy) validate() error {
	for _, id := range p.Disabled {
		if strings.TrimSpace(id) == "" {
			return errors.New("服务器 ID 不能为空")
		}
	}
	for id, g := range p.Grants {
		if strings.TrimSpace(id) == "" {
			return errors.New("服务器 ID 不能为空")
		}
		if g.Runbook != "" && g.Runbook != "reload-nginx" {
			return errors.New("仅支持 reload-nginx 运行手册")
		}
		if g.Service != "" && (!validService(g.Service) || strings.HasSuffix(g.Service, "@.service")) {
			return errors.New("请输入具体的 systemd 服务名，例如 nginx.service")
		}
		if g.Container != "" && !mcpName.MatchString(g.Container) {
			return errors.New("容器名或 ID 格式无效")
		}
		if g.Directory != "" && !mcpDirectory(g.Directory) {
			return errors.New("授权目录须位于 /srv、/opt 或 /var/www 下")
		}
		if g.File != "" && !mcpReadableFile(g.File) {
			return errors.New("请选择部署目录中允许读取的 .txt、.md、.csv 或 .json 文件")
		}
	}
	return nil
}

func (a *Application) MCPSettings() (MCPPolicy, error) {
	a.files.Lock()
	defer a.files.Unlock()
	p := MCPPolicy{Enabled: true, Grants: map[string]MCPGrant{}}
	if err := productSafeDirectory(a.dir); err != nil {
		return MCPPolicy{}, err
	}
	data, err := productReadConfig(filepath.Join(a.dir, mcpPolicyFile))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return MCPPolicy{}, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return MCPPolicy{}, err
	}
	if err = p.validate(); err != nil {
		return MCPPolicy{}, err
	}
	if p.Grants == nil {
		p.Grants = map[string]MCPGrant{}
	}
	return p, nil
}

func (a *Application) SetMCPSettings(p MCPPolicy) error {
	a.files.Lock()
	defer a.files.Unlock()
	if err := productSafeDirectory(a.dir); err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	return a.save(mcpPolicyFile, p)
}

func mcpGrants(a *Application) (map[string]MCPGrant, error) {
	p, err := a.MCPSettings()
	if err != nil {
		return nil, err
	}
	if !p.Enabled {
		return map[string]MCPGrant{}, nil
	}
	var servers []struct{ ID string }
	if err := a.load("servers.json", &servers); err != nil {
		return nil, err
	}
	blocked := map[string]bool{}
	for _, id := range p.Disabled {
		blocked[id] = true
	}
	active := make(map[string]MCPGrant)
	for _, server := range servers {
		if blocked[server.ID] {
			continue
		}
		if !p.Restricted {
			active[server.ID] = mcpFullGrant()
			continue
		}
		if grant, ok := p.Grants[server.ID]; ok {
			active[server.ID] = grant
		}
	}
	return active, nil
}

func (a *Application) MCPCursorConfig() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	p := a.product()
	p.Lock()
	defer p.Unlock()
	args := []string{"--mcp"}
	if p.workspace != "" {
		args = append(args, "--workspace="+p.workspace)
	}
	config := map[string]any{"mcpServers": map[string]any{"serverbox": map[string]any{"command": exe, "args": args}}}
	data, err := json.MarshalIndent(config, "", "  ")
	return string(data), err
}
