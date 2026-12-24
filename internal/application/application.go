package application

import (
	"context"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"serverbox/internal/server"
	"serverbox/internal/storage"
	"sync"
	"sync/atomic"
)

type Server = server.Model

type Application struct {
	tray             systemTray
	ctx              context.Context
	dir              string
	serverRepository server.Repository
	sessions         sync.Map
	files            sync.Mutex
	trust            sync.Mutex
	initOnce         sync.Once
	shutdownOnce     sync.Once
	metricsBusy      sync.Map
	processSlots     chan struct{}
	serviceSlots     chan struct{}
	journalSlots     chan struct{}
	logSlots         chan struct{}
	logStreams       sync.Map
	logSequence      atomic.Uint64
	serviceJournals  sync.Map
	serviceJournalID atomic.Uint64
	transferDrops    sync.Map
	transferQueues   sync.Map
	tunnels          tunnelRegistry
	editorLocks      [64]sync.Mutex
	backupPending    struct {
		sync.Mutex
		plan *backupPlan
	}
	alertDesktop struct {
		sync.Mutex
		ready bool
	}
}

func New(dir string) *Application {
	return NewWithRepository(dir, nil)
}

func NewWithRepository(dir string, repository server.Repository) *Application {
	a := &Application{dir: dir, serverRepository: repository}
	a.initialize()
	a.loadTrayPreference()
	return a
}

func (a *Application) initialize() {
	a.initOnce.Do(func() {
		a.processSlots = make(chan struct{}, 8)
		a.serviceSlots = make(chan struct{}, 12)
		a.journalSlots = make(chan struct{}, 4)
		a.logSlots = make(chan struct{}, logMaxStreams)
		a.tunnels.sets = make(map[*session]*tunnelSet)
		a.tray.done = make(chan struct{})
	})
}

func (a *Application) Startup(ctx context.Context) {
	a.initialize()
	a.ctx = ctx
	go a.tray.run(ctx)
	a.registerTransferDrop(ctx)
	if err := a.StartOperations(); err != nil {
		runtime.EventsEmit(ctx, "operations:error", err.Error())
	}
}

func (a *Application) Shutdown(ctx context.Context) {
	a.shutdownOnce.Do(func() {
		a.stopOperations()
		a.logStreams.Range(func(k, _ any) bool { a.StopLogs(k.(string)); return true })
		a.serviceJournals.Range(func(k, _ any) bool { a.StopServiceLogs(k.(string)); return true })
		a.sessions.Range(func(k, _ any) bool { a.Close(k.(string)); return true })
		a.transferDrops.Clear()
		a.backupPending.Lock()
		a.backupPending.plan = nil
		a.backupPending.Unlock()
		a.tray.stop()
	})
}

func (a *Application) BeforeClose(ctx context.Context) bool {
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

func (a *Application) PickKey() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择 SSH 私钥"})
}
func (a *Application) load(name string, target any) error {
	return (storage.JSONStore{Dir: a.dir}).Load(name, target)
}
func (a *Application) save(name string, value any) error {
	return (storage.JSONStore{Dir: a.dir}).Save(name, value)
}
func (a *Application) Servers() ([]Server, error) {
	a.files.Lock()
	defer a.files.Unlock()
	return a.repository().Load()
}
func (a *Application) Save(list []Server) error {
	for _, s := range list {
		if err := validateKeySource(s); err != nil {
			return err
		}
	}
	a.files.Lock()
	defer a.files.Unlock()
	return a.repository().Save(list)
}

// repository is called while files is held, including lazy initialization.
func (a *Application) repository() server.Repository {
	if a.serverRepository == nil {
		a.serverRepository = server.JSONRepository{Store: storage.JSONStore{Dir: a.dir}}
	}
	return a.serverRepository
}

func (a *Application) closeSession(s *session) {
	if !s.shared && s.client != nil {
		a.sessions.Range(func(k, v any) bool {
			child := v.(*session)
			if child != s && child.shared && child.client == s.client && a.sessions.CompareAndDelete(k, child) {
				a.closeSession(child)
			}
			return true
		})
	}
	a.logStreams.Range(func(k, v any) bool {
		if v.(*logStream).session == s {
			a.StopLogs(k.(string))
		}
		return true
	})
	a.serviceJournals.Range(func(k, v any) bool {
		if v.(*serviceJournal).session == s {
			a.StopServiceLogs(k.(string))
		}
		return true
	})
	if v, ok := a.transferQueues.LoadAndDelete(s); ok {
		q := v.(*transferQueue)
		q.Lock()
		q.closed = true
		for _, j := range q.jobs {
			if j.cancel != nil {
				j.cancel()
			}
		}
		q.pending = nil
		q.Unlock()
	}
	a.tunnels.Lock()
	if set := a.tunnels.sets[s]; set != nil {
		for _, r := range set.runs {
			r.stop()
		}
		delete(a.tunnels.sets, s)
	}
	a.tunnels.Unlock()
	s.close()
}
