package main

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpToolSpec struct {
	name, description  string
	required, optional string
}

var mcpTools = []mcpToolSpec{
	{"list_servers", "列出配置的服务器。", "", "keyword"},
	{"resolve_server", "按标识或名称解析服务器。", "server", ""},
	{"server_snapshot", "读取服务器状态快照。", "server", ""},
	{"list_processes", "列出服务器进程。", "server", "keyword"},
	{"list_ports", "列出监听端口。", "server", "keyword"},
	{"list_services", "列出系统服务。默认权限下可省略 target 以列出全部服务。", "server", "target keyword"},
	{"list_containers", "列出容器。默认权限下可省略 target 以列出全部容器。", "server", "target keyword"},
	{"tail_log", "读取指定服务或容器的最近日志。", "server source target", "lines keyword"},
	{"find_deployment", "按关键词在 /srv、/opt 或 /var/www 下查找部署。默认权限下需要目录路径。", "server", "target keyword"},
	{"list_dir", "列出目录内容。默认权限下省略 target 时返回可访问根目录。", "server", "target"},
	{"read_file", "读取允许的文本文件。默认权限下 target 为完整路径。", "server target", ""},
	{"restart_service", "重启命名服务。", "server target", ""},
	{"update_file", "按版本更新业务 JSON 文件。默认权限下 target 为完整路径。", "server target text version", ""},
	{"run_runbook", "运行命名的预置任务。", "server target", ""},
}

func (spec mcpToolSpec) inputSchema() map[string]any {
	required := strings.Fields(spec.required)
	properties := map[string]any{}
	for _, name := range strings.Fields(spec.required + " " + spec.optional) {
		switch name {
		case "lines":
			properties[name] = map[string]any{"type": "integer", "minimum": 1, "maximum": 200, "description": "最近日志行数，默认 50 行"}
		case "source":
			properties[name] = map[string]any{"type": "string", "enum": []string{"service", "container"}}
		case "version":
			properties[name] = map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$", "description": "read_file 返回的版本"}
		case "keyword":
			properties[name] = map[string]any{"type": "string", "maxLength": 128}
		case "text":
			properties[name] = map[string]any{"type": "string", "description": "完整的 JSON 文件内容，最多 64 KiB"}
		default:
			properties[name] = map[string]any{"type": "string", "minLength": 1}
		}
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func newMCPServer(call func(context.Context, string, map[string]any) (any, error)) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "ServerBox", Version: "1.0"}, nil)
	for _, spec := range mcpTools {
		tool := &mcp.Tool{Name: spec.name, Description: spec.description, InputSchema: spec.inputSchema()}
		mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, args map[string]any) (*mcp.CallToolResult, any, error) {
			out, err := call(ctx, spec.name, args)
			return nil, out, err
		})
	}
	return s
}
