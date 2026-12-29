package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

type mcpServerInfo struct {
	ID    string   `json:"id"`
	Group string   `json:"group"`
	Name  string   `json:"name"`
	Scope MCPGrant `json:"scope"`
}

func mcpResolve(servers []Server, grants map[string]MCPGrant, query string) (Server, error) {
	var matches []Server
	var choices []string
	for _, s := range servers {
		if _, ok := grants[s.ID]; !ok {
			continue
		}
		if s.ID == query {
			return s, nil
		}
		label := s.Group + "/" + s.Name
		if strings.EqualFold(query, label) || strings.EqualFold(query, s.Name) {
			matches = append(matches, s)
			choices = append(choices, label+" ("+s.ID+")")
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return Server{}, fmt.Errorf("名称不唯一，请指定服务器：%s", strings.Join(choices, ", "))
	}
	return Server{}, errors.New("未找到已授权的服务器，请检查工作区和分组/名称")
}

func mcpAudit(a *Application, tool, id, state string) error {
	data, err := json.Marshal(map[string]string{"at": time.Now().UTC().Format(time.RFC3339Nano), "server": id, "tool": tool, "state": state})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(a.dir, "mcp-audit.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return errors.Join(err, f.Close())
}

func mcpConfirm(s Server, scope MCPGrant, tool string, args map[string]any) error {
	target, _ := args["target"].(string)
	if target == "" {
		target = scope.Service
		if tool == "run_runbook" {
			target = scope.Runbook
		}
		if tool == "update_file" {
			target = scope.File
		}
	}
	message := fmt.Sprintf("服务器 %s (%s@%s:%d)\n操作 %s\n目标 %s", strconv.QuoteToASCII(s.Group+"/"+s.Name), strconv.Quote(s.User), strconv.Quote(s.Host), s.Port, tool, strconv.Quote(target))
	if tool == "update_file" {
		text, _ := args["text"].(string)
		message += "\n待写入内容：\n" + strconv.QuoteToASCII(text)
		if len(message) > 14000 {
			return errors.New("变更过长，无法在确认框中完整预览，请在桌面编辑器处理")
		}
	}
	body, err := windows.UTF16PtrFromString(message + "\n\n允许本次操作？")
	if err != nil {
		return err
	}
	title, _ := windows.UTF16PtrFromString("ServerBox · AI 运维确认")
	answer, err := windows.MessageBox(0, body, title, windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
	if err != nil {
		return err
	}
	if answer != 6 {
		return errors.New("用户已取消操作")
	}
	return nil
}

func MCPCall(ctx context.Context, a *Application, tool string, args map[string]any) (any, error) {
	return mcpCall(ctx, a, tool, args, mcpConfirm)
}

func mcpCall(ctx context.Context, a *Application, tool string, args map[string]any, confirm func(Server, MCPGrant, string, map[string]any) error) (result any, err error) {
	var id string
	if err = mcpAudit(a, tool, id, "requested"); err != nil {
		return nil, err
	}
	defer func() {
		state := "success"
		if err != nil {
			state = "failed"
		}
		if e := mcpAudit(a, tool, id, state); e != nil {
			err = errors.Join(err, fmt.Errorf("未能记录调用结果，请核对状态后再试：%w", e))
		}
	}()
	grants, err := mcpGrants(a)
	if err != nil {
		return nil, err
	}
	servers, err := a.Servers()
	if err != nil {
		return nil, err
	}
	if tool == "list_servers" {
		out := []mcpServerInfo{}
		keyword, _ := args["keyword"].(string)
		for _, s := range servers {
			if g, ok := grants[s.ID]; ok && mcpMatch(keyword, s.Group+"/"+s.Name, s.ID) {
				out = append(out, mcpServerInfo{s.ID, s.Group, s.Name, g})
			}
		}
		return out, nil
	}
	query, _ := args["server"].(string)
	s, err := mcpResolve(servers, grants, query)
	if err != nil {
		return nil, err
	}
	id = s.ID
	g := grants[id]
	if tool == "resolve_server" {
		return mcpServerInfo{s.ID, s.Group, s.Name, g}, nil
	}
	if _, err = mcpArguments(tool, args); err != nil {
		return nil, err
	}
	write := tool == "restart_service" || tool == "update_file" || tool == "run_runbook"
	if write && !g.Write {
		return nil, errors.New("该服务器仅授权只读诊断")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	_, sid, temporary, err := a.openOperationSession(s)
	if err != nil {
		return nil, errors.New(operationConnectError(err))
	}
	if temporary {
		defer a.Close(sid)
	}
	if write {
		if err = confirm(s, g, tool, args); err != nil {
			return nil, err
		}
	}
	current, err := mcpGrants(a)
	if err != nil {
		return nil, err
	}
	if now, ok := current[id]; !ok || now != g {
		return nil, errors.New("授权已变更，请重新发起请求")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if write {
		if err = mcpAudit(a, tool, id, "approved"); err != nil {
			return nil, err
		}
	}
	return mcpDispatch(ctx, a, sid, tool, args, g)
}
