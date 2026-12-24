package main

import (
	"context"
	"serverbox/internal/application"
)

// Wails reflects the method set of *main.App, including promoted methods.
type App struct{ *application.Application }

// Explicit lifecycle methods let Wails exempt the exact callback functions from JS bindings.
func (a *App) Startup(ctx context.Context) {
	a.Application.Startup(ctx)
	application.StartProduct(a.Application, ctx)
}
func (a *App) Shutdown(ctx context.Context) {
	application.StopProduct(a.Application)
	a.Application.Shutdown(ctx)
}
func (a *App) BeforeClose(ctx context.Context) bool { return a.Application.BeforeClose(ctx) }
