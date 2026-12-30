package application

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ProductVersion is supplied by the release builder.
var ProductVersion = "1.9.10"

type ProductPreferences struct {
	AutoCheckUpdates bool `json:"autoCheckUpdates"`
}
type ProductStatus struct {
	Version     string             `json:"version"`
	Workspace   string             `json:"workspace"`
	Independent bool               `json:"independent"`
	Development bool               `json:"development"`
	DataDir     string             `json:"dataDir"`
	Preferences ProductPreferences `json:"preferences"`
	ActiveSSH   int                `json:"activeSSH"`
	Pending     *ProductPending    `json:"pending,omitempty"`
}
type productState struct {
	sync.Mutex
	root, workspace string
	release         *productRelease
	download        string
	installerHash   [32]byte
	busy            bool
	cancel          context.CancelFunc
}

var products sync.Map

func (a *Application) product() *productState {
	p, _ := products.LoadOrStore(a, &productState{root: a.dir})
	return p.(*productState)
}
func (a *Application) ProductSettings() (ProductStatus, error) {
	pending := a.restoreProductPending()
	p := a.product()
	p.Lock()
	defer p.Unlock()
	preferences := ProductPreferences{AutoCheckUpdates: true}
	a.files.Lock()
	err := a.load("product-settings.json", &preferences)
	a.files.Unlock()
	count := 0
	a.sessions.Range(func(_, _ any) bool { count++; return true })
	return ProductStatus{ProductVersion, p.workspace, p.workspace != "", ProductDevelopment(), ProductDataDirName(), preferences, count, pending}, err
}
func (a *Application) SetProductSettings(preferences ProductPreferences) error {
	a.files.Lock()
	defer a.files.Unlock()
	return a.save("product-settings.json", preferences)
}

// ConfigureProduct is called before Wails starts; it never opens a connection.
func ConfigureProduct(a *Application, root, workspace string) {
	p := a.product()
	p.root = root
	p.workspace = workspace
}
func StartProduct(a *Application, ctx context.Context) {
	p := a.product()
	work, cancel := context.WithCancel(ctx)
	p.Lock()
	p.cancel = cancel
	p.Unlock()
	go func() {
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case <-work.Done():
			return
		case <-timer.C:
		}
		status, err := a.ProductSettings()
		if err != nil || !status.Preferences.AutoCheckUpdates {
			return
		}
		result, err := a.checkProductUpdate(work)
		if work.Err() != nil {
			return
		}
		message := ""
		if err != nil {
			message = err.Error()
		}
		runtime.EventsEmit(ctx, "product:update", map[string]any{"update": result, "error": message})
	}()
}
func StopProduct(a *Application) {
	if value, ok := products.LoadAndDelete(a); ok {
		p := value.(*productState)
		p.Lock()
		if p.cancel != nil {
			p.cancel()
		}
		p.Unlock()
	}
}
func (a *Application) CloseProductSSH() {
	var ids []string
	a.sessions.Range(func(k, v any) bool {
		ids = append(ids, k.(string))
		return true
	})
	for _, id := range ids {
		v, ok := a.sessions.Load(id)
		if !ok {
			continue
		}
		if s, ok := v.(*session); ok && s != nil {
			a.Close(id)
			continue
		}
		a.sessions.Delete(id)
	}
}
func (a *Application) OpenUpdateDownload() error {
	status, err := a.ProductSettings()
	if err != nil {
		return err
	}
	if status.ActiveSSH > 0 {
		return errors.New("请先断开当前工作区的活动 SSH 连接，再打开更新目录；其他工作区也须手动退出")
	}
	p := a.product()
	p.Lock()
	file := p.download
	p.Unlock()
	if file == "" {
		return errors.New("请先确认下载并完成校验")
	}
	if err := productSafeDirectory(filepath.Dir(file)); err != nil {
		return err
	}
	// Only opens the directory. The user explicitly runs setup after closing all workspaces.
	return exec.Command("explorer.exe", filepath.Dir(file)).Start()
}
