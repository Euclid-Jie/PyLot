package main

import (
	"context"
	"embed"
	goruntime "runtime"

	"script-manager/internal/script"

	"fyne.io/systray"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon_free.ico
var trayIcon []byte

//go:embed build/windows/icon_busy.ico
var trayIconBusy []byte

func main() {
	// Wails 单实例锁会把后续启动请求转发给当前实例。
	app := NewApp()
	ctxReady := make(chan struct{})

	tray := newTray(app, ctxReady)
	script.OnRunningChange = tray.onRunningChange

	// systray 需要独占一个 OS 线程跑消息泵
	go func() {
		goruntime.LockOSThread()
		systray.Run(tray.onReady, nil)
	}()

	err := wails.Run(&options.App{
		Title:  "PyLot",
		Width:  1280,
		Height: 800,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "pylot-single-instance",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				tray.raise()
			},
		},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup: func(ctx context.Context) {
			app.startup(ctx)
			close(ctxReady)
		},
		OnShutdown: app.shutdown,
		OnBeforeClose: func(ctx context.Context) bool {
			runtime.WindowHide(ctx)
			return true
		},
		Bind: []interface{}{app},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
