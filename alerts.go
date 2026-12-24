package main

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"

	wails "github.com/wailsapp/wails/v2/pkg/runtime"
)

var alertDesktop struct {
	sync.Mutex
	ready bool
}

func alertBody(text string) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}), " ")
	r := []rune(text)
	return string(r[:min(240, len(r))])
}

func (a *App) AlertDesktop(text string) error {
	body := alertBody(text)
	if body == "" || runtime.GOOS != "windows" || a.ctx == nil {
		return errors.New("Windows 桌面通知不可用")
	}
	alertDesktop.Lock()
	defer alertDesktop.Unlock()
	if !alertDesktop.ready {
		if err := wails.InitializeNotifications(a.ctx); err != nil {
			return errors.New("Windows 通知初始化失败")
		}
		alertDesktop.ready = true
	}
	return wails.SendNotification(a.ctx, wails.NotificationOptions{
		ID: fmt.Sprintf("alert-%d", time.Now().UnixNano()), Title: "ServerBox", Body: body,
	})
}

const alertDocker = `LC_ALL=C docker container ls -a --filter status=exited --limit 50 --format '{{.Names}} {{.Status}}'`

// Preserve systemctl failure across the pipeline, including on hosts without pipefail.
const alertSystemd = `(LC_ALL=C systemctl list-units --type=service --state=failed --no-legend --no-pager --plain && printf '\nOK\n') | awk '$0 == "OK" {ok=1; next} NF && n++ < 50 {print $1} END {if (!ok) exit 1}'`

var alertExit = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) Exited \(([0-9]+)\)`)
var alertUnit = regexp.MustCompile(`^[a-zA-Z0-9_@.:\\-]+\.service$`)

func alertFailures(kind string, data []byte) ([]string, error) {
	items := []string{}
	invalid := errors.New("检查结果格式异常")
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		if kind == "docker" {
			m := alertExit.FindStringSubmatch(line)
			if m == nil {
				return nil, invalid
			}
			if m[2] == "0" {
				continue
			}
			line = m[1] + " (" + m[2] + ")"
		} else if !alertUnit.MatchString(line) {
			return nil, invalid
		}
		if len(line) > 280 {
			return nil, invalid
		}
		items = append(items, line)
		if len(items) == 50 {
			break
		}
	}
	return items, nil
}

func (a *App) AlertCheck(id, kind string) ([]string, error) {
	var cmd string
	switch kind {
	case "docker":
		cmd = alertDocker
	case "systemd":
		cmd = alertSystemd
	default:
		return nil, errors.New("未知检查类型")
	}
	data, err := a.dockerRun(id, cmd, 8*time.Second)
	if err != nil {
		return nil, errors.New("检查失败，请确认连接、工具和访问权限")
	}
	return alertFailures(kind, data)
}
