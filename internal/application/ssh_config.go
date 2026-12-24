package application

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type SSHConfigHost struct {
	Alias  string
	Server Server
	Issues []string
}
type SSHConfigPreview struct {
	Token, Source string
	Hosts         []SSHConfigHost
}
type sshConfigPlan struct {
	preview SSHConfigPreview
	before  []Server
	expires time.Time
}

// Scoped to the application without adding fields to the shared application lifecycle.
var sshConfigPlans = struct {
	sync.Mutex
	items map[*Application]sshConfigPlan
}{items: map[*Application]sshConfigPlan{}}

type configDirective struct {
	key  string
	args []string
	line int
}
type configBlock struct {
	patterns   []string
	directives []configDirective
	match      bool
}

// OpenSSH configuration quoting does not invoke a shell. Preserve backslashes except
// when they escape a quote, backslash, whitespace, or comment delimiter.
func configWords(line string) ([]string, error) {
	words := []string{}
	var word strings.Builder
	quote := byte(0)
	active := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\\' && i+1 < len(line) && strings.ContainsRune("\\\"' \t#", rune(line[i+1])) {
			i++
			word.WriteByte(line[i])
			active = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
			active = true
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			active = true
			continue
		}
		if c == '#' {
			break
		}
		if c == ' ' || c == '\t' || c == '=' && (len(words) == 0 || len(words) == 1 && !active) {
			if active {
				words = append(words, word.String())
				word.Reset()
				active = false
			}
			continue
		}
		word.WriteByte(c)
		active = true
	}
	if quote != 0 {
		return nil, errors.New("引号未闭合")
	}
	if active {
		words = append(words, word.String())
	}
	return words, nil
}
func configMatches(patterns []string, alias string) bool {
	matched := false
	for _, p := range patterns {
		neg := strings.HasPrefix(p, "!")
		p = strings.TrimPrefix(p, "!")
		ok, err := path.Match(strings.ToLower(p), strings.ToLower(alias))
		if err != nil {
			continue
		}
		if ok && neg {
			return false
		}
		matched = matched || ok
	}
	return matched
}
func concreteAlias(s string) bool {
	return s != "" && !strings.ContainsAny(s, "*?![]%/\\:@ \t\r\n") && backupText(s, 256)
}
func parseSSHConfig(data []byte) ([]SSHConfigHost, error) {
	if len(data) > 1<<20 || !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return nil, errors.New("SSH Config 必须是 1 MiB 内的 UTF-8 文本")
	}
	blocks := []configBlock{{patterns: []string{"*"}}}
	aliases := []string{}
	seen := map[string]bool{}
	scan := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	scan.Buffer(make([]byte, 4096), 1<<20)
	line := 0
	for scan.Scan() {
		line++
		words, err := configWords(strings.TrimSuffix(scan.Text(), "\r"))
		if err != nil {
			return nil, fmt.Errorf("第 %d 行：%w", line, err)
		}
		if len(words) == 0 {
			continue
		}
		key := strings.ToLower(words[0])
		args := words[1:]
		if len(args) == 0 {
			return nil, fmt.Errorf("第 %d 行缺少参数", line)
		}
		if key == "host" {
			blocks = append(blocks, configBlock{patterns: args})
			for _, alias := range args {
				if concreteAlias(alias) && !seen[strings.ToLower(alias)] {
					seen[strings.ToLower(alias)] = true
					aliases = append(aliases, alias)
				}
			}
		} else if key == "match" {
			// Conditions cannot be evaluated safely; block every candidate rather than
			// accidentally treating conditional directives as unconditional defaults.
			blocks = append(blocks, configBlock{match: true, directives: []configDirective{{key, args, line}}})
		} else {
			i := len(blocks) - 1
			blocks[i].directives = append(blocks[i].directives, configDirective{key, args, line})
		}
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if len(aliases) > 5000 {
		return nil, errors.New("最多导入 5000 个具体 Host")
	}
	out := []SSHConfigHost{}
	for _, alias := range aliases {
		h := SSHConfigHost{Alias: alias, Server: Server{ID: rand.Text(), Name: alias, Group: "SSH Config", Host: alias, Port: 22}, Issues: []string{}}
		values := map[string]string{}
		for _, block := range blocks {
			if !block.match && !configMatches(block.patterns, alias) {
				continue
			}
			for _, d := range block.directives {
				supported := slices.Contains([]string{"hostname", "user", "port", "identityfile", "proxyjump"}, d.key)
				if block.match || !supported {
					h.Issues = append(h.Issues, fmt.Sprintf("第 %d 行：不支持 %s，已阻止导入", d.line, d.key))
					continue
				}
				if _, ok := values[d.key]; ok {
					continue
				}
				if len(d.args) != 1 {
					h.Issues = append(h.Issues, fmt.Sprintf("第 %d 行：%s 仅接受一个值", d.line, d.key))
					continue
				}
				values[d.key] = d.args[0]
			}
		}
		if v := values["hostname"]; v != "" {
			h.Server.Host = strings.ReplaceAll(strings.ReplaceAll(v, "%%", "\x00"), "%h", alias)
			h.Server.Host = strings.ReplaceAll(h.Server.Host, "\x00", "%")
		}
		h.Server.User = values["user"]
		if v := values["port"]; v != "" {
			h.Server.Port, _ = strconv.Atoi(v)
		}
		h.Server.Key = values["identityfile"]
		h.Server.AuthMode = "agent"
		if h.Server.Key != "" {
			h.Server.AuthMode = "key"
		}
		h.Server.JumpID = values["proxyjump"]
		if strings.EqualFold(h.Server.JumpID, "none") {
			h.Server.JumpID = ""
		}
		if !backupHost(h.Server.Host) || strings.Contains(h.Server.Host, "%") {
			h.Issues = append(h.Issues, "HostName 无效或包含不支持的替换标记")
		}
		if h.Server.User == "" || !backupText(h.Server.User, 256) || strings.ContainsAny(h.Server.User, " @/\\") {
			h.Issues = append(h.Issues, "请显式配置有效 User")
		}
		if h.Server.Port < 1 || h.Server.Port > 65535 {
			h.Issues = append(h.Issues, "Port 必须在 1–65535 之间")
		}
		if h.Server.Key != "" && ((!filepath.IsAbs(h.Server.Key) && !strings.HasPrefix(h.Server.Key, "~/") && !strings.HasPrefix(h.Server.Key, `~\`)) || !backupText(h.Server.Key, 4096) || strings.ContainsAny(h.Server.Key, "%$") || strings.EqualFold(h.Server.Key, "none") || strings.HasPrefix(h.Server.Key, "serverbox:")) {
			h.Issues = append(h.Issues, "IdentityFile 包含不支持的路径或替换标记")
		}
		out = append(out, h)
	}
	index := map[string]int{}
	for i, h := range out {
		index[strings.ToLower(h.Alias)] = i
	}
	for i := range out {
		h := &out[i]
		if h.Server.JumpID != "" {
			j, ok := index[strings.ToLower(h.Server.JumpID)]
			if !ok {
				h.Issues = append(h.Issues, "ProxyJump 必须引用本文件的具体 Host 别名；不支持内联地址或逗号链")
			} else {
				h.Server.JumpID = out[j].Server.ID
			}
		}
	}
	byID := map[string]int{}
	for i, h := range out {
		byID[h.Server.ID] = i
	}
	for i := range out {
		seen := map[string]bool{}
		id := out[i].Server.ID
		for depth := 0; id != ""; depth++ {
			if seen[id] || depth > 8 {
				out[i].Issues = append(out[i].Issues, "ProxyJump 存在循环或超过 8 跳")
				break
			}
			seen[id] = true
			j, ok := byID[id]
			if !ok {
				break
			}
			id = out[j].Server.JumpID
		}
	}
	// Propagate blocked dependency status independently of declaration order.
	for range len(out) {
		for i := range out {
			if id := out[i].Server.JumpID; id != "" {
				if j, ok := byID[id]; ok && len(out[j].Issues) > 0 && !slices.Contains(out[i].Issues, "跳板配置不可导入") {
					out[i].Issues = append(out[i].Issues, "跳板配置不可导入")
				}
			}
		}
	}
	return out, nil
}
func (a *Application) sshConfigPrepare(source string, data []byte) (*SSHConfigPreview, error) {
	sshConfigPlans.Lock()
	delete(sshConfigPlans.items, a)
	sshConfigPlans.Unlock()
	hosts, err := parseSSHConfig(data)
	if err != nil {
		return nil, err
	}
	before, err := a.Servers()
	if err != nil {
		return nil, err
	}
	p := SSHConfigPreview{Token: rand.Text(), Source: source, Hosts: hosts}
	sshConfigPlans.Lock()
	defer sshConfigPlans.Unlock()
	// Bound abandoned application instances and previews.
	for app, plan := range sshConfigPlans.items {
		if time.Now().After(plan.expires) {
			delete(sshConfigPlans.items, app)
		}
	}
	sshConfigPlans.items[a] = sshConfigPlan{p, slices.Clone(before), time.Now().Add(10 * time.Minute)}
	return &p, nil
}
func (a *Application) SSHConfigOpen() (*SSHConfigPreview, error) {
	sshConfigPlans.Lock()
	delete(sshConfigPlans.items, a)
	sshConfigPlans.Unlock()
	filename, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择 SSH Config（仅解析，不执行指令）"})
	if err != nil || filename == "" {
		return nil, err
	}
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, errors.New("请选择 1 MiB 内的普通 SSH Config 文件")
	}
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return nil, err
	}
	return a.sshConfigPrepare(filepath.Base(filename), data)
}
func (a *Application) SSHConfigImport(token string, aliases []string) ([]Server, error) {
	sshConfigPlans.Lock()
	defer sshConfigPlans.Unlock()
	plan, ok := sshConfigPlans.items[a]
	if !ok || token == "" || plan.preview.Token != token || time.Now().After(plan.expires) {
		return nil, errors.New("SSH Config 预览已失效，请重新选择文件")
	}
	if len(aliases) == 0 || len(aliases) > len(plan.preview.Hosts) {
		return nil, errors.New("请选择需要导入的主机")
	}
	selected := map[string]bool{}
	byAlias := map[string]SSHConfigHost{}
	byID := map[string]SSHConfigHost{}
	for _, h := range plan.preview.Hosts {
		byAlias[h.Alias] = h
		byID[h.Server.ID] = h
	}
	for _, alias := range aliases {
		h, ok := byAlias[alias]
		if !ok || selected[alias] || len(h.Issues) > 0 {
			return nil, errors.New("选择包含未知、重复或不支持的主机")
		}
		selected[alias] = true
	}
	var add func(SSHConfigHost) error
	added := map[string]bool{}
	newServers := []Server{}
	add = func(h SSHConfigHost) error {
		if added[h.Alias] {
			return nil
		}
		if len(h.Issues) > 0 {
			return errors.New("跳板配置不可导入")
		}
		added[h.Alias] = true
		if h.Server.JumpID != "" {
			j, ok := byID[h.Server.JumpID]
			if !ok {
				return errors.New("跳板配置无效")
			}
			if err := add(j); err != nil {
				return err
			}
		}
		newServers = append(newServers, h.Server)
		return nil
	}
	for _, h := range plan.preview.Hosts {
		if selected[h.Alias] {
			if err := add(h); err != nil {
				return nil, err
			}
		}
	}
	a.files.Lock()
	defer a.files.Unlock()
	current, err := a.repository().Load()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(current, plan.before) {
		return nil, errors.New("服务器列表已变化，请重新预览")
	}
	for _, s := range newServers {
		if err := validateKeySource(s); err != nil {
			return nil, err
		}
	}
	result := append(slices.Clone(current), newServers...)
	if err := a.repository().Save(result); err != nil {
		return nil, err
	}
	delete(sshConfigPlans.items, a)
	return result, nil
}
