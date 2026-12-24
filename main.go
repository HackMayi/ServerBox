package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:dist
var assets embed.FS

type Server struct {
	ID, Name, Group, Host, User, Key string
	Port                             int
	Favorite                         bool
}
type App struct {
	tray     systemTray
	ctx      context.Context
	dir      string
	sessions sync.Map
	files    sync.Mutex
	trust    sync.Mutex
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	a := &App{dir: filepath.Join(dir, "ServerBox")}
	a.loadTrayPreference()
	a.tray.done = make(chan struct{})
	err = wails.Run(&options.App{
		Title:            "ServerBox",
		Frameless:        true,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true},
		Width:            1440,
		Height:           860,
		MinWidth:         940,
		MinHeight:        600,
		BackgroundColour: options.NewRGB(13, 17, 23),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{a},
		OnStartup:        func(ctx context.Context) { a.ctx = ctx; go a.tray.run(ctx); a.registerTransferDrop(ctx) },
		OnBeforeClose:    a.beforeClose,
		OnShutdown: func(context.Context) {
			a.tray.stop()
			a.sessions.Range(func(k, _ any) bool {
				a.Close(k.(string))
				return true
			})
		},
	})
	if err != nil {
		panic(err)
	}
}

func (a *App) beforeClose(ctx context.Context) bool {
	if !a.tray.closing.CompareAndSwap(false, true) {
		return true
	}
	defer a.tray.closing.Store(false)
	if a.tray.shouldHide() {
		runtime.WindowHide(ctx)
		return true
	}
	count := 0
	a.sessions.Range(func(_, _ any) bool {
		count++
		return true
	})
	if count == 0 {
		return false
	}
	answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "退出 ServerBox",
		Message:       fmt.Sprintf("当前有 %d 个活动 SSH 连接。确定断开所有连接并退出吗？", count),
		DefaultButton: "No",
	})
	return err != nil || answer != "Yes"
}

func (a *App) PickKey() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择 SSH 私钥"})
}
func (a *App) load(name string, target any) error {
	data, err := os.ReadFile(filepath.Join(a.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
func (a *App) save(name string, v any) error {
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(a.dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	ce := f.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(a.dir, name))
}
func (a *App) Servers() ([]Server, error) {
	a.files.Lock()
	defer a.files.Unlock()
	list := []Server{}
	err := a.load("servers.json", &list)
	return list, err
}
func (a *App) Save(list []Server) error {
	for _, s := range list {
		if err := validateKeySource(s); err != nil {
			return err
		}
	}
	a.files.Lock()
	defer a.files.Unlock()
	return a.save("servers.json", list)
}
