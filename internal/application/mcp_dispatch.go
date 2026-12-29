package application

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"serverbox/internal/remote"
)

//go:embed mcp_files.py
var mcpFiles string

var (
	mcpDenied         = errors.New("工具参数无效或目标未获授权")
	mcpFailed         = errors.New("文件操作失败，请核对路径、权限、大小及版本")
	mcpName           = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	mcpCredentialPath = regexp.MustCompile(`(?i)(credential|password|passwd|secret|token|private[-_]?key|api[-_]?key|(?:^|/)(?:auth|shadow|keyring)(?:[./_-]|$))`)
	mcpVersion        = regexp.MustCompile(`^[a-f0-9]{64}$`)
	mcpBusinessFile   = regexp.MustCompile(`^/srv/[A-Za-z0-9_-]+/data/(?:data|records|orders|products|inventory|catalog|settings|business-[a-z0-9][a-z0-9_-]{0,100})\.json$`)
	mcpLogLevel       = regexp.MustCompile(`(?i)^\s*\[?(debug|info|notice|warn|warning|error|critical|fatal)\b`)
)

const mcpFileLimit = 64 << 10

type mcpArgs struct {
	target, keyword, text, version, source string
	lines                                  int
}

func mcpArguments(tool string, args map[string]any) (mcpArgs, error) {
	fields, ok := map[string]string{"server_snapshot": "", "list_processes": "keyword", "list_ports": "keyword", "list_services": "target keyword", "list_containers": "target keyword", "tail_log": "target source lines keyword", "list_dir": "target", "find_deployment": "target keyword", "read_file": "target", "update_file": "target text version", "restart_service": "target", "run_runbook": "target"}[tool]
	p := mcpArgs{lines: 50}
	if !ok {
		return p, mcpDenied
	}
	for k, v := range args {
		if k == "server" {
			if _, ok := v.(string); !ok {
				return p, mcpDenied
			}
			continue
		}
		if k == "keyword" {
			if s, ok := v.(string); !ok || len(s) > 128 {
				return p, mcpDenied
			}
		}
		if !slices.Contains(strings.Fields(fields), k) {
			return p, mcpDenied
		}
		if k == "lines" {
			var n float64
			switch x := v.(type) {
			case float64:
				n = x
			case json.Number:
				var err error
				n, err = x.Float64()
				if err != nil {
					return p, mcpDenied
				}
			default:
				return p, mcpDenied
			}
			if !(n >= 1 && n <= 200 && math.Trunc(n) == n) {
				return p, mcpDenied
			}
			p.lines = int(n)
			continue
		}
		s, ok := v.(string)
		if !ok || !utf8.ValidString(s) || strings.ContainsRune(s, 0) || len(s) > mcpFileLimit {
			return p, mcpDenied
		}
		switch k {
		case "target":
			p.target = s
		case "keyword":
			p.keyword = s
		case "source":
			p.source = s
		case "text":
			p.text = s
		case "version":
			p.version = s
		}
	}
	return p, nil
}

func mcpMatch(keyword string, fields ...string) bool {
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func mcpBound(target, logical, bound string, implicit bool) bool {
	return bound != "" && (target == logical || target == bound || implicit && target == "")
}

func mcpPathTarget(target, logical, bound string) bool {
	return bound != "" && (target == logical || target == path.Base(bound))
}

func mcpReadableFile(file string) bool {
	if mcpCredentialPath.MatchString(file) || path.Clean(file) != file || !mcpDirectory(path.Dir(file)) || !mcpName.MatchString(path.Base(file)) {
		return false
	}
	name := strings.ToLower(path.Base(file))
	if slices.Contains([]string{"package.json", "package-lock.json", "npm-shrinkwrap.json", "composer.json", "deno.json", "angular.json", "tasks.json", "launch.json", "cmakepresets.json", "cmakeuserpresets.json", "requirements.txt", "cmakelists.txt"}, name) || strings.HasPrefix(name, "tsconfig.") || strings.HasSuffix(name, ".config.json") {
		return false
	}
	return slices.Contains([]string{".txt", ".md", ".json", ".csv"}, path.Ext(file))
}

func mcpDirectory(dir string) bool {
	if len(dir) > 1024 || path.Clean(dir) != dir || !(strings.HasPrefix(dir, "/srv/") || strings.HasPrefix(dir, "/opt/") || strings.HasPrefix(dir, "/var/www/")) {
		return false
	}
	for _, part := range strings.Split(dir[1:], "/") {
		if !mcpName.MatchString(part) {
			return false
		}
	}
	return true
}

func mcpFolder(dir string) bool {
	return dir == "/srv" || dir == "/opt" || dir == "/var/www" || mcpDirectory(dir)
}

func mcpContainerRef(name string) bool {
	return mcpName.MatchString(name) || dockerID.MatchString(name)
}

func mcpDispatch(ctx context.Context, a *Application, sessionID, tool string, args map[string]any, scope MCPGrant) (any, error) {
	p, err := mcpArguments(tool, args)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var s *session
	get := func() error {
		if s != nil {
			return nil
		}
		if a == nil {
			return serviceDisconnected
		}
		var err error
		s, err = a.serviceSession(sessionID)
		return err
	}
	run := func(cmd string, limit int) (string, error) {
		if err := get(); err != nil {
			return "", err
		}
		out, err := a.serviceRun(ctx, sessionID, s, cmd, nil, limit)
		// serviceRun maps stderr to fixed messages but may propagate a caller's cancellation cause.
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return out, err
	}
	switch tool {
	case "server_snapshot":
		out, err := run(metricsProbe, 512<<10)
		if err != nil {
			return nil, err
		}
		return parseMetrics(out)
	case "list_processes":
		out, err := run(processList, 2<<20)
		if err != nil {
			return nil, err
		}
		rows, err := parseProcesses([]byte(out))
		return slices.DeleteFunc(rows, func(r ProcessInfo) bool { return !mcpMatch(p.keyword, r.Name, strconv.Itoa(r.PID)) }), err
	case "list_ports":
		out, err := run(`LC_ALL=C ss -H -lntu`, 2<<20)
		if err != nil {
			return nil, err
		}
		rows, err := parsePorts([]byte(out))
		return slices.DeleteFunc(rows, func(r ListeningPort) bool { return !mcpMatch(p.keyword, r.Protocol, r.Address, strconv.Itoa(r.Port)) }), err
	case "list_dir", "find_deployment", "read_file", "update_file":
		request := map[string]string{"tool": tool}
		switch tool {
		case "list_dir", "find_deployment":
			dir := scope.Directory
			if scope.All {
				dir = p.target
				if dir == "" && tool == "list_dir" {
					return []map[string]any{{"name": "/srv", "directory": true}, {"name": "/opt", "directory": true}, {"name": "/var/www", "directory": true}}, nil
				}
				if !mcpFolder(dir) {
					return nil, mcpDenied
				}
			} else if !mcpDirectory(scope.Directory) || (p.target != "" && !mcpPathTarget(p.target, "directory", scope.Directory)) {
				return nil, mcpDenied
			}
			request["path"] = dir
			request["keyword"] = p.keyword
		default:
			file := scope.File
			if scope.All {
				file = p.target
			} else if !mcpPathTarget(p.target, "file", scope.File) {
				return nil, mcpDenied
			}
			if !mcpReadableFile(file) || (tool == "update_file" && !mcpBusinessFile.MatchString(file)) {
				return nil, mcpDenied
			}
			request["path"] = file
			if tool == "update_file" {
				if !json.Valid([]byte(p.text)) || !mcpVersion.MatchString(p.version) {
					return nil, mcpDenied
				}
				request["text"] = p.text
				request["version"] = p.version
			}
		}
		if err := get(); err != nil {
			return nil, err
		}
		return a.mcpFileRequest(ctx, sessionID, s, request)
	case "list_containers", "tail_log":
		if tool == "list_containers" || p.source == "container" {
			name := scope.Container
			if scope.All {
				if tool == "list_containers" && p.target == "" {
					out, err := run(dockerPS, 2<<20)
					if err != nil {
						return nil, err
					}
					rows, err := dockerRows[DockerContainer]([]byte(out))
					if err != nil {
						return nil, err
					}
					listed := []map[string]string{}
					for _, row := range rows {
						if mcpMatch(p.keyword, row.ID, row.Name, row.State, row.Status) {
							listed = append(listed, map[string]string{"id": row.ID, "name": row.Name, "state": row.State})
						}
					}
					return listed, nil
				}
				name = p.target
			} else if !mcpBound(p.target, "container", name, tool == "list_containers") {
				return nil, mcpDenied
			}
			if !mcpContainerRef(name) {
				return nil, mcpDenied
			}
			out, err := run(`docker container inspect --format '{{.Id}} {{.Name}} {{.State.Status}}' -- `+name, 1024)
			if err != nil {
				return nil, err
			}
			f := strings.Fields(out)
			if len(f) != 3 || !dockerID.MatchString(f[0]) || (name != f[0] && "/"+name != f[1]) {
				return nil, mcpDenied
			}
			if tool == "list_containers" {
				if !mcpMatch(p.keyword, f...) {
					return []map[string]string{}, nil
				}
				return []map[string]string{{"id": f[0], "name": strings.TrimPrefix(f[1], "/"), "state": f[2]}}, nil
			}
			return mcpLogs(run, `docker logs --timestamps --tail `+strconv.Itoa(p.lines)+` `+f[0]+` 2>&1`, p.lines, p.keyword)
		}
		if p.source != "service" {
			return nil, mcpDenied
		}
		fallthrough
	case "list_services", "restart_service", "run_runbook":
		name := scope.Service
		if tool == "run_runbook" {
			if p.target != "reload-nginx" || (!scope.All && scope.Runbook != "reload-nginx") {
				return nil, mcpDenied
			}
			name = "nginx.service"
		} else if scope.All {
			if tool == "list_services" && p.target == "" {
				out, err := run(serviceList, 2<<20)
				if err != nil {
					return nil, err
				}
				rows, err := parseServices(out)
				if err != nil {
					return nil, err
				}
				listed := []map[string]string{}
				for _, row := range rows {
					if mcpMatch(p.keyword, row.Name, row.State, row.Description) {
						listed = append(listed, map[string]string{"name": row.Name, "state": row.State})
					}
				}
				return listed, nil
			}
			name = p.target
		} else if !mcpBound(p.target, "service", name, tool == "list_services") {
			return nil, mcpDenied
		}
		if !validService(name) || strings.HasSuffix(name, "@.service") || (tool == "restart_service" && protectedService(name)) {
			return nil, mcpDenied
		}
		out, err := run(serviceCtl+"show --property=Id,Names,ActiveState -- "+name, 16<<10)
		if err != nil {
			return nil, err
		}
		var id, state string
		for line := range strings.Lines(out) {
			k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
			switch k {
			case "Id":
				id = v
			case "ActiveState":
				state = v
			}
		}
		if id != name {
			return nil, mcpDenied
		}
		switch tool {
		case "list_services":
			if !mcpMatch(p.keyword, id, state) {
				return []map[string]string{}, nil
			}
			return []map[string]string{{"name": id, "state": state}}, nil
		case "tail_log":
			return mcpLogs(run, fmt.Sprintf("journalctl --utc --no-pager -o short-iso-precise -n %d -u %s", p.lines, name), p.lines, p.keyword)
		}
		if err := checkServiceIdentity(name, out); err != nil {
			return nil, err
		}
		cmd := serviceCtl + "reload -- nginx.service"
		if tool == "restart_service" {
			cmd, err = serviceActionCommand(name, "restart")
			if err != nil {
				return nil, err
			}
		}
		_, err = run(cmd, 4096)
		return err == nil, err
	}
	return nil, mcpDenied
}

var (
	mcpLogTime       = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:?\d\d))\s+`)
	mcpJournalPrefix = regexp.MustCompile(`^\S+ [^\s:]{1,256}:\s+`)
	mcpDiagnostic    = regexp.MustCompile(`(?i)\b(connection refused|connection reset by peer|permission denied|no space left on device|out of memory|address already in use|no such file or directory|timed out|deadline exceeded|bad gateway|service unavailable|ECONNREFUSED|ECONNRESET|ETIMEDOUT|EACCES|ENOENT|ENOSPC|EADDRINUSE|ENOMEM)\b`)
	mcpHTTPStatus    = regexp.MustCompile(`(?i)\b(?:http(?:/\d(?:\.\d)?)?\s+|(?:http_status|status)[=: ]+)([45]\d\d)(?:\s|[,;]|$)`)
)

// Emit only parsed timestamps and recognized diagnostic vocabulary. Filtering the
// projection also prevents keyword matches from revealing hidden credentials.
func mcpLogSummary(line string) string {
	var fields []string
	if m := mcpLogTime.FindStringSubmatch(line); m != nil {
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z0700"} {
			if stamp, err := time.Parse(layout, m[1]); err == nil {
				fields = append(fields, stamp.UTC().Format(time.RFC3339Nano))
				break
			}
		}
		line = line[len(m[0]):]
		if !mcpLogLevel.MatchString(line) {
			line = mcpJournalPrefix.ReplaceAllString(line, "")
		}
	}
	if m := mcpLogLevel.FindStringSubmatch(line); m != nil {
		fields = append(fields, strings.ToUpper(m[1]))
	}
	for _, match := range mcpDiagnostic.FindAllString(line, 4) {
		term := strings.ToLower(match)
		if !strings.Contains(term, " ") {
			term = strings.ToUpper(term)
		}
		if !slices.Contains(fields, term) {
			fields = append(fields, term)
		}
	}
	if m := mcpHTTPStatus.FindStringSubmatch(line); m != nil {
		fields = append(fields, "HTTP "+m[1])
	}
	return strings.Join(append(fields, "[正文已脱敏]"), " ")
}

func mcpLogs(run func(string, int) (string, error), cmd string, limit int, keyword string) ([]string, error) {
	out, err := run(cmd, 64<<10)
	if err != nil {
		return nil, err
	}
	rows := []string{}
	for line := range strings.Lines(out) {
		if limit == 0 {
			break
		}
		limit--
		summary := mcpLogSummary(line)
		if mcpMatch(keyword, summary) {
			rows = append(rows, summary)
		}
	}
	return rows, nil
}

// File contents travel on stdin so that they never appear in the remote process arguments.
func (a *Application) mcpFileRequest(ctx context.Context, id string, s *session, request map[string]string) (any, error) {
	a.initialize()
	result := remote.Run(ctx, remote.Options{StdoutLimit: 512 << 10, StderrLimit: 4096, Slots: a.serviceSlots, Busy: mcpFailed}, func(ctx context.Context, out, stderr io.Writer) error {
		ch, err := s.client.NewSession()
		if err != nil {
			return err
		}
		defer ch.Close()
		current, _ := a.serviceSession(id)
		if current != s || ctx.Err() != nil {
			return serviceDisconnected
		}
		stop := context.AfterFunc(ctx, func() { ch.Close() })
		defer stop()
		payload, err := json.Marshal(request)
		if err != nil {
			return err
		}
		ch.Stdin = strings.NewReader(string(payload))
		ch.Stdout = out
		ch.Stderr = stderr
		return ch.Run("/usr/bin/python3 -IS -c '" + strings.ReplaceAll(mcpFiles, "'", `'\''`) + "'")
	})
	if result.Cause != nil || result.Err != nil {
		return nil, mcpFailed
	}
	var reply any
	if json.Unmarshal(result.Stdout, &reply) != nil {
		return nil, mcpFailed
	}
	return reply, nil
}
