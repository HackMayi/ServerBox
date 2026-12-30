package application

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const backupLimit = 4 << 20

// References preserve jump relationships without exporting local IDs or encrypted credentials.
type BackupEntry struct {
	Name, Group, Host, User, KeyPath string
	Port                             int
	Favorite                         bool
	AuthMode                         string `json:",omitempty"`
	JumpID                           string `json:",omitempty"`
	Ref                              string `json:",omitempty"`
}
type BackupDocument struct {
	Format    string
	Version   int
	CreatedAt string
	Servers   []BackupEntry
	Commands  []string
}
type BackupPreview struct {
	Token, Source                                                          string
	Data                                                                   BackupDocument
	DuplicateServers, DuplicateCommands, ExistingServers, ExistingCommands int
}
type BackupResult struct {
	Servers  []Server
	Commands []string
}

type backupPlan struct {
	app       *Application
	before    BackupResult
	preview   BackupPreview
	expires   time.Time
	protected map[string]backupProtected
}

// Only the latest preview can commit. Never accept a file path or edited preview from JS.
var backupHistoryName = regexp.MustCompile(`^\d{8}T\d{6}\.\d{9}Z-[A-Z2-7a-z0-9]{26}\.json$`)
var backupHostLabel = regexp.MustCompile(`^[a-zA-Z0-9_](?:[a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?$`)
var backupFilters = []runtime.FileFilter{{DisplayName: "ServerBox JSON (*.json)", Pattern: "*.json"}}

func backupText(s string, limit int) bool {
	if len(s) > limit || !utf8.ValidString(s) || strings.Contains(strings.ToUpper(s), "PRIVATE KEY") {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}
func backupHost(s string) bool {
	if net.ParseIP(s) != nil {
		return true
	}
	if len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(s, "."), ".") {
		if !backupHostLabel.MatchString(label) {
			return false
		}
	}
	return true
}
func (d BackupDocument) validate() error {
	if d.Format != "ServerBox" || (d.Version != 1 && d.Version != 2) {
		return errors.New("仅支持 ServerBox JSON 格式 v1 / v2")
	}
	if _, err := time.Parse(time.RFC3339Nano, d.CreatedAt); err != nil {
		return errors.New("备份时间无效")
	}
	if d.Servers == nil || d.Commands == nil || len(d.Servers) > 5000 || len(d.Commands) > 5000 {
		return errors.New("服务器和命令必须是数组，各限 5000 项")
	}
	for i, s := range d.Servers {
		if !backupText(s.Name, 256) || strings.TrimSpace(s.Name) == "" || !backupText(s.Group, 256) || !backupText(s.KeyPath, 4096) || !backupHost(s.Host) || s.Port < 1 || s.Port > 65535 || !backupText(s.User, 256) || s.User == "" || strings.ContainsAny(s.User, "@/ ") {
			return fmt.Errorf("第 %d 台服务器的名称、分组、地址、端口、用户名或路径无效", i+1)
		}
	}
	refs := map[string]BackupEntry{}
	for _, s := range d.Servers {
		if d.Version == 2 && (s.Ref == "" || s.AuthMode == "") {
			return errors.New("v2 备份缺少认证方式或主机引用")
		}
		if strings.HasPrefix(s.KeyPath, "serverbox:") {
			return errors.New("备份不得包含加密私钥")
		}
		if s.AuthMode != "" && s.AuthMode != "key" && s.AuthMode != "agent" && s.AuthMode != "gateway" && s.AuthMode != "pass"+"word" {
			return errors.New("备份认证方式无效")
		}
		if d.Version == 1 && (s.Ref != "" || s.JumpID != "" || s.AuthMode != "") {
			return errors.New("v1 不支持认证和跳板字段")
		}
		if s.Ref != "" {
			if !backupText(s.Ref, 128) {
				return errors.New("备份引用无效")
			}
			if _, ok := refs[s.Ref]; ok {
				return errors.New("备份引用重复")
			}
			refs[s.Ref] = s
		}
	}
	for _, s := range d.Servers {
		seen := map[string]bool{}
		id := s.JumpID
		for depth := 0; id != ""; depth++ {
			if seen[id] || depth >= 8 {
				return errors.New("备份跳板循环或过长")
			}
			seen[id] = true
			j, ok := refs[id]
			if !ok {
				return errors.New("备份跳板缺失")
			}
			id = j.JumpID
		}
	}
	for i, c := range d.Commands {
		if strings.TrimSpace(c) == "" || !backupText(c, 16384) {
			return fmt.Errorf("第 %d 条命令为空、过长或包含控制字符或私钥标记", i+1)
		}
	}
	return nil
}
func backupEncode(state BackupResult) ([]byte, error) {
	d := BackupDocument{Format: "ServerBox", Version: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Servers: []BackupEntry{}, Commands: append([]string{}, state.Commands...)}
	refs := map[string]string{}
	for i, s := range state.Servers {
		if s.ID != "" {
			refs[s.ID] = strconv.Itoa(i + 1)
		}
		if s.AuthMode != "" || s.JumpID != "" || strings.HasPrefix(s.Key, pastedKeyPrefix) {
			d.Version = 2
		}
	}
	for _, s := range state.Servers {
		mode := s.AuthMode
		if d.Version == 2 {
			mode = authMode(s)
		}
		if strings.HasPrefix(s.Key, pastedKeyPrefix) {
			s.Key = ""
		}
		entry := BackupEntry{Name: s.Name, Group: s.Group, Host: s.Host, User: s.User, Port: s.Port, Favorite: s.Favorite, KeyPath: s.Key, AuthMode: mode}
		if d.Version == 2 {
			entry.Ref = refs[s.ID]
			entry.JumpID = refs[s.JumpID]
			if s.JumpID != "" && entry.JumpID == "" {
				return nil, errors.New("跳板缺失，无法创建完整备份")
			}
		}
		d.Servers = append(d.Servers, entry)
	}
	if err := d.validate(); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if len(data) > backupLimit {
		return nil, errors.New("备份超过 4 MiB")
	}
	return data, err
}

// encoding/json normally accepts duplicate and case-insensitive keys and null scalars.
func backupShape(dec *json.Decoder, depth int) bool {
	if depth > 3 {
		return false
	}
	tok, err := dec.Token()
	if err != nil || tok == nil {
		return false
	}
	switch tok {
	case json.Delim('{'):
		fields := []string{"Format", "Version", "CreatedAt", "Servers", "Commands"}
		if depth == 2 {
			fields = []string{"Name", "Group", "Host", "User", "KeyPath", "Port", "Favorite"}
		} else if depth != 0 {
			return false
		}
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			key, ok := k.(string)
			if err != nil || !ok || !slices.Contains(append(slices.Clone(fields), "AuthMode", "JumpID", "Ref"), key) || seen[key] || !backupShape(dec, depth+1) {
				return false
			}
			seen[key] = true
		}
		for _, field := range fields {
			if !seen[field] {
				return false
			}
		}
		if depth != 2 && (seen["AuthMode"] || seen["JumpID"] || seen["Ref"]) {
			return false
		}
	case json.Delim('['):
		if depth != 1 {
			return false
		}
		for dec.More() {
			if !backupShape(dec, depth+1) {
				return false
			}
		}
	default:
		return true
	}
	_, err = dec.Token()
	return err == nil
}
func backupDecode(data []byte) (BackupDocument, error) {
	var d BackupDocument
	if len(data) > backupLimit || !utf8.Valid(data) || !backupShape(json.NewDecoder(bytes.NewReader(data)), 0) || json.Unmarshal(data, &d) != nil {
		return BackupDocument{}, errors.New("备份格式错误、字段缺失或重复，或超过 4 MiB")
	}
	return d, d.validate()
}
func backupRead(path string) (BackupDocument, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return BackupDocument{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > backupLimit || !strings.EqualFold(filepath.Ext(path), ".json") {
		return BackupDocument{}, errors.New("请选择不超过 4 MiB 的普通 JSON 文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return BackupDocument{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, backupLimit+1))
	if err != nil {
		return BackupDocument{}, err
	}
	return backupDecode(b)
}
func backupWrite(path string, data []byte) error {
	if !strings.EqualFold(filepath.Ext(path), ".json") || strings.Contains(filepath.Base(path), ":") {
		return errors.New("请使用 .json 文件名")
	}
	return backupWriteNew(path, data)
}
func backupWriteNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("为保护已有文件，请使用新文件名")
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

// backupSelection includes jump dependencies so exported routes remain usable.
func backupSelection(list []Server, ids []string) ([]Server, error) {
	byID := make(map[string]Server, len(list))
	for _, s := range list {
		byID[s.ID] = s
	}
	selected := make(map[string]bool)
	var include func(string) error
	include = func(id string) error {
		if selected[id] {
			return nil
		}
		s, ok := byID[id]
		if !ok {
			return errors.New("所选服务器或跳板已不存在，请刷新后重新选择")
		}
		selected[id] = true
		if s.JumpID != "" {
			return include(s.JumpID)
		}
		return nil
	}
	for _, id := range ids {
		if err := include(id); err != nil {
			return nil, err
		}
	}
	out := make([]Server, 0, len(selected))
	for _, s := range list {
		if selected[s.ID] {
			out = append(out, s)
		}
	}
	return out, nil
}
func (a *Application) BackupExport(commands []string, serverIDs []string) (bool, error) {
	list, err := a.Servers()
	if err != nil {
		return false, err
	}
	list, err = backupSelection(list, serverIDs)
	if err != nil {
		return false, err
	}
	data, err := backupEncode(BackupResult{list, commands})
	if err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出备份（使用新文件名）", DefaultFilename: "ServerBox-" + time.Now().Format("20060102-150405") + ".json", Filters: backupFilters})
	if err != nil || path == "" {
		return false, err
	}
	err = backupWrite(path, data)
	return err == nil, err
}
func (a *Application) backupDir() string { return filepath.Join(a.dir, "backups") }
func (a *Application) BackupHistory() ([]string, error) {
	a.files.Lock()
	defer a.files.Unlock()
	names := []string{}
	items, err := os.ReadDir(a.backupDir())
	if errors.Is(err, os.ErrNotExist) {
		return names, nil
	}
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.Type().IsRegular() && backupHistoryName.MatchString(item.Name()) {
			names = append(names, item.Name())
		}
	}
	slices.Reverse(names)
	return names, nil
}
func (a *Application) BackupOpen(history string, commands []string) (*BackupPreview, error) {
	var path string
	if history == "" {
		var err error
		path, err = runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择 ServerBox 备份", Filters: backupFilters})
		if err != nil || path == "" {
			return nil, err
		}
	} else {
		if !backupHistoryName.MatchString(history) {
			return nil, errors.New("无效快照名")
		}
		path = filepath.Join(a.backupDir(), history)
	}
	d, err := backupRead(path)
	if err != nil {
		return nil, err
	}
	return a.backupPrepare(filepath.Base(path), d, commands)
}

type backupEndpoint struct {
	host, user string
	port       int
}

func backupIdentity(host, user string, port int) backupEndpoint {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	return backupEndpoint{host, user, port}
}
func backupCombine(old BackupResult, d BackupDocument, merge bool) (BackupResult, int, int) {
	return backupCombineProtected(old, d, merge, nil)
}
func backupCombineProtected(old BackupResult, d BackupDocument, merge bool, protected map[string]backupProtected) (BackupResult, int, int) {
	out := BackupResult{[]Server{}, []string{}}
	endpoints := map[backupEndpoint]bool{}
	commands := map[string]bool{}
	if merge {
		out.Servers = append(out.Servers, old.Servers...)
		out.Commands = append(out.Commands, old.Commands...)
	}
	for _, s := range out.Servers {
		endpoints[backupIdentity(s.Host, s.User, s.Port)] = true
	}
	for _, c := range out.Commands {
		commands[c] = true
	}
	ds, dc := 0, 0
	refs := map[string]string{}
	endpointIDs := map[backupEndpoint]string{}
	for _, s := range out.Servers {
		endpointIDs[backupIdentity(s.Host, s.User, s.Port)] = s.ID
	}
	for _, s := range d.Servers {
		k := backupIdentity(s.Host, s.User, s.Port)
		id := endpointIDs[k]
		if id == "" {
			id = protected[s.Ref].id
			if id == "" {
				id = rand.Text()
			}
			endpointIDs[k] = id
		}
		if s.Ref != "" {
			refs[s.Ref] = id
		}
	}
	for _, s := range d.Servers {
		k := backupIdentity(s.Host, s.User, s.Port)
		if endpoints[k] {
			ds++
			continue
		}
		endpoints[k] = true
		key := ""
		mode := s.AuthMode
		if d.Version == 2 {
			// Paths from another machine are hints only. Only reprotected keys can be activated.
			key = protected[s.Ref].key
		} else if s.KeyPath != "" {
			mode = "key"
		}
		out.Servers = append(out.Servers, Server{ID: endpointIDs[k], Name: s.Name, Group: s.Group, Host: s.Host, User: s.User, Port: s.Port, Favorite: s.Favorite, Key: key, AuthMode: mode, JumpID: refs[s.JumpID]})
	}
	for _, c := range d.Commands {
		if commands[c] {
			dc++
			continue
		}
		commands[c] = true
		out.Commands = append(out.Commands, c)
	}
	return out, ds, dc
}
func (a *Application) backupPrepare(source string, d BackupDocument, commands []string) (*BackupPreview, error) {
	return a.backupPrepareProtected(source, d, commands, nil)
}
func (a *Application) backupPrepareProtected(source string, d BackupDocument, commands []string, protected map[string]backupProtected) (*BackupPreview, error) {
	list, err := a.Servers()
	if err != nil {
		return nil, err
	}
	old := BackupResult{list, slices.Clone(commands)}
	if _, err = backupEncode(old); err != nil {
		return nil, fmt.Errorf("当前配置无法创建快照：%w", err)
	}
	_, ds, dc := backupCombine(old, d, false)
	_, ms, mc := backupCombine(old, d, true)
	p := BackupPreview{rand.Text(), source, d, ds, dc, ms - ds, mc - dc}
	a.backupPending.Lock()
	defer a.backupPending.Unlock()
	a.backupPending.plan = &backupPlan{app: a, before: old, preview: p, expires: time.Now().Add(15 * time.Minute), protected: protected}
	p.Data.Servers = slices.Clone(d.Servers)
	p.Data.Commands = slices.Clone(d.Commands)
	return &p, nil
}
func (a *Application) BackupRestore(token, mode string, commands []string) (BackupResult, error) {
	a.backupPending.Lock()
	defer a.backupPending.Unlock()
	p := a.backupPending.plan
	if p == nil || p.app != a || p.preview.Token != token || time.Now().After(p.expires) || (mode != "merge" && mode != "replace") {
		return BackupResult{}, errors.New("预览已失效或模式错误，请重新预览")
	}
	a.files.Lock()
	defer a.files.Unlock()
	var current []Server
	if err := a.load("servers.json", &current); err != nil {
		return BackupResult{}, err
	}
	if !slices.Equal(current, p.before.Servers) || !slices.Equal(commands, p.before.Commands) {
		return BackupResult{}, errors.New("本地配置已更改，请重新预览")
	}
	out, _, _ := backupCombineProtected(p.before, p.preview.Data, mode == "merge", p.protected)
	if _, err := backupEncode(out); err != nil {
		return BackupResult{}, err
	}
	data, err := backupEncode(p.before)
	if err != nil {
		return BackupResult{}, err
	}
	if err = os.MkdirAll(a.backupDir(), 0700); err != nil {
		return BackupResult{}, err
	}
	name := time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + rand.Text() + ".json"
	if err = backupWrite(filepath.Join(a.backupDir(), name), data); err != nil {
		return BackupResult{}, fmt.Errorf("快照失败，已停止恢复：%w", err)
	}
	if err = a.backupCommit(out.Servers, p.protected); err != nil {
		return BackupResult{}, err
	}
	a.backupPending.plan = nil
	return out, nil
}
