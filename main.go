package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"serverbox/internal/application"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	windowsoptions "github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:dist
var assets embed.FS

func runMCP(root, workspace string) error {
	profile, err := application.MCPProfile(root, workspace)
	if err != nil {
		return err
	}
	a := application.New(profile)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	defer a.Shutdown(context.Background())
	s := newMCPServer(func(ctx context.Context, tool string, args map[string]any) (any, error) {
		return application.MCPCall(ctx, a, tool, args)
	})
	return s.Run(ctx, &mcp.StdioTransport{})
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	workspace := flag.String("workspace", "", "独立工作区 ID（独立进程，会话与配置不自动同步）")
	mcpMode := flag.Bool("mcp", false, "通过标准输入输出运行 MCP 服务")
	flag.Parse()
	root := filepath.Join(dir, application.ProductDataDirName())
	if *mcpMode {
		if err := runMCP(root, *workspace); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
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
