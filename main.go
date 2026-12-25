package main

import (
	"embed"
	"flag"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	windowsoptions "github.com/wailsapp/wails/v2/pkg/options/windows"
	"os"
	"path/filepath"
	"serverbox/internal/application"
)

//go:embed all:dist
var assets embed.FS

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	workspace := flag.String("workspace", "", "独立工作区 ID（独立进程，会话与配置不自动同步）")
	flag.Parse()
	root := filepath.Join(dir, application.ProductDataDirName())
	profile, release, err := application.OpenProductProfile(root, *workspace)
	if err != nil {
		panic(err)
	}
	defer release()
	a := &App{Application: application.New(profile)}
	application.ConfigureProduct(a.Application, root, *workspace)
	title := "ServerBox"
	webviewPath := ""
	if application.ProductDevelopment() {
		title += " · 开发"
		webviewPath = filepath.Join(profile, "webview")
	}
	if *workspace != "" {
		if webviewPath == "" {
			webviewPath = filepath.Join(profile, "webview")
		}
		title += " · 独立工作区 " + (*workspace)[:8]
	}
	err = wails.Run(&options.App{
		Title:            title,
		Windows:          &windowsoptions.Options{WebviewUserDataPath: webviewPath},
		Frameless:        true,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true},
		Width:            1440,
		Height:           860,
		MinWidth:         940,
		MinHeight:        600,
		BackgroundColour: options.NewRGB(13, 17, 23),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{a},
		OnStartup:        a.Startup,
		OnBeforeClose:    a.BeforeClose,
		OnShutdown:       a.Shutdown,
	})
	if err != nil {
		panic(err)
	}
}
