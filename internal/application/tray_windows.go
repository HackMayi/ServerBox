package application

import (
	"context"
	"os"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/lxn/win"
	wails "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

const trayEvent = win.WM_APP + 41
const traySetting = "close-to-tray.json"

type systemTray struct {
	enabled, ready, exit, closing atomic.Bool
	window                        atomic.Uintptr
	done                          chan struct{}
}

func (a *Application) loadTrayPreference() {
	enabled := true
	if a.load(traySetting, &enabled) != nil {
		enabled = true
	}
	a.tray.enabled.Store(enabled)
}
func (a *Application) CloseToTray() bool { return a.tray.enabled.Load() }
func (a *Application) SetCloseToTray(enabled bool) error {
	a.files.Lock()
	defer a.files.Unlock()
	if err := a.save(traySetting, enabled); err != nil {
		return err
	}
	a.tray.enabled.Store(enabled)
	return nil
}
func (t *systemTray) shouldHide() bool {
	return !t.exit.Swap(false) && t.enabled.Load() && t.ready.Load()
}
func (t *systemTray) stop() {
	if h := t.window.Load(); h != 0 {
		win.PostMessage(win.HWND(h), win.WM_CLOSE, 0, 0)
		select {
		case <-t.done:
		case <-time.After(time.Second):
		}
	}
}
func trayString(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func trayMenu(h win.HWND) uint32 {
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return 0
	}
	defer win.DestroyMenu(menu)
	for i, label := range []string{"打开 ServerBox", "退出 ServerBox"} {
		item := win.MENUITEMINFO{FMask: win.MIIM_ID | win.MIIM_STRING, WID: uint32(i + 1), DwTypeData: trayString(label)}
		item.CbSize = uint32(unsafe.Sizeof(item))
		win.InsertMenuItem(menu, uint32(i), true, &item)
	}
	var p win.POINT
	win.GetCursorPos(&p)
	win.SetForegroundWindow(h)
	id := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON, p.X, p.Y, 0, h, nil)
	win.PostMessage(h, win.WM_NULL, 0, 0)
	return id
}

func (t *systemTray) run(ctx context.Context) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	instance := win.GetModuleHandle(nil)
	path, err := os.Executable()
	if err != nil {
		return
	}
	icon := win.ExtractIcon(instance, trayString(path), 0)
	if icon <= 1 {
		return
	}
	defer win.DestroyIcon(icon)
	data := win.NOTIFYICONDATA{UID: 1, UFlags: win.NIF_ICON | win.NIF_MESSAGE | win.NIF_TIP, HIcon: icon, UCallbackMessage: trayEvent}
	data.CbSize = uint32(unsafe.Sizeof(data))
	tipText := "ServerBox · 单击打开，右键退出"
	if ProductDevelopment() {
		tipText = "ServerBox 开发版 · 单击打开，右键退出"
	}
	tip, _ := windows.UTF16FromString(tipText)
	copy(data.SzTip[:], tip)
	restart := win.RegisterWindowMessage(trayString("TaskbarCreated"))
	add := func() {
		t.ready.Store(win.Shell_NotifyIcon(win.NIM_ADD, &data) || win.Shell_NotifyIcon(win.NIM_MODIFY, &data))
	}
	proc := windows.NewCallback(func(h win.HWND, msg uint32, w, l uintptr) uintptr {
		switch {
		case msg == trayEvent && w == 1:
			switch l {
			case win.WM_LBUTTONUP:
				go wails.WindowShow(ctx)
			case win.WM_RBUTTONUP:
				switch trayMenu(h) {
				case 1:
					go wails.WindowShow(ctx)
				case 2:
					go func() { wails.WindowShow(ctx); t.exit.Store(true); wails.Quit(ctx) }()
				}
			}
			return 0
		case restart != 0 && msg == restart && data.HWnd != 0:
			add()
			if !t.ready.Load() {
				go wails.WindowShow(ctx)
			}
			return 0
		case msg == win.WM_CLOSE:
			win.PostQuitMessage(0)
			return 0
		}
		return win.DefWindowProc(h, msg, w, l)
	})
	// A hidden top-level window receives Explorer's TaskbarCreated broadcast.
	cls := win.WNDCLASSEX{HInstance: instance, LpfnWndProc: proc, LpszClassName: trayString("ServerBox.Tray")}
	cls.CbSize = uint32(unsafe.Sizeof(cls))
	if win.RegisterClassEx(&cls) == 0 {
		return
	}
	h := win.CreateWindowEx(win.WS_EX_TOOLWINDOW, cls.LpszClassName, nil, win.WS_POPUP, 0, 0, 0, 0, 0, 0, instance, nil)
	if h == 0 {
		return
	}
	defer win.DestroyWindow(h)
	data.HWnd = h
	t.window.Store(uintptr(h))
	defer t.window.Store(0)
	add()
	defer win.Shell_NotifyIcon(win.NIM_DELETE, &data)
	defer t.ready.Store(false)
	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}
