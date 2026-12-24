package application

import "testing"

func TestTrayClose(t *testing.T) {
	a := &Application{dir: t.TempDir()}
	a.loadTrayPreference()
	if !a.CloseToTray() || a.tray.shouldHide() {
		t.Fatal("default or missing icon fallback")
	}
	a.tray.ready.Store(true)
	if !a.tray.shouldHide() {
		t.Fatal("expected background")
	}
	a.tray.exit.Store(true)
	if a.tray.shouldHide() || !a.tray.shouldHide() {
		t.Fatal("exit must bypass hide once")
	}
	if err := a.SetCloseToTray(false); err != nil {
		t.Fatal(err)
	}
	b := &Application{dir: a.dir}
	b.loadTrayPreference()
	b.tray.ready.Store(true)
	if b.tray.shouldHide() || b.CloseToTray() {
		t.Fatal("preference lost after restart")
	}
	if err := b.SetCloseToTray(true); err != nil {
		t.Fatal(err)
	}
	a.loadTrayPreference()
	if !a.CloseToTray() {
		t.Fatal("reset")
	}
}
