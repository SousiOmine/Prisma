package main

import (
	_ "embed"
	"log"
	"runtime"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// trayIconPNG is the 64px tray icon made from build/appicon.png. The full
// app icon is too large for a tray.
//
//go:embed build/tray.png
var trayIconPNG []byte

// quitRequested is set once the app really quits. Until then closing the
// window only hides it, so the browser extension bridge stays reachable.
var quitRequested atomic.Bool

// desktopSupported reports whether the background lifecycle, the login item
// and the browser bridge apply on this platform. Mobile systems manage app
// lifetime themselves.
func desktopSupported() bool {
	return runtime.GOOS != "android" && runtime.GOOS != "ios"
}

// desktopSingleInstance makes a second launch bring back the window of the
// instance that already runs in the background.
func desktopSingleInstance(svc *AppService) *application.SingleInstanceOptions {
	return &application.SingleInstanceOptions{
		UniqueID: "com.sousiomine.prisma",
		ExitCode: 0,
		OnSecondInstanceLaunch: func(application.SecondInstanceData) {
			svc.showWindow()
		},
	}
}

// setupDesktopLifecycle keeps Prisma running in the system tray after the
// window is closed and brings the window back from the tray, a second launch
// or the macOS Dock. It also starts the loopback bridge for the browser
// extension.
func setupDesktopLifecycle(app *application.App, win *application.WebviewWindow, svc *AppService) {
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitRequested.Load() {
			return
		}
		win.Hide()
		e.Cancel()
	})

	tray := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(icons.SystrayMacTemplate)
	} else {
		tray.SetIcon(trayIconPNG)
	}
	tray.SetTooltip("Prisma")
	menu := app.NewMenu()
	menu.Add("Prismaを開く").OnClick(func(*application.Context) {
		svc.showWindow()
	})
	menu.AddSeparator()
	menu.Add("終了").OnClick(func(*application.Context) {
		svc.requestQuitFromTray()
	})
	tray.SetMenu(menu)
	tray.OnClick(func() {
		svc.showWindow()
	})

	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		svc.showWindow()
	})

	if err := svc.startBridge(); err != nil {
		log.Printf("prisma: ブラウザ拡張ブリッジを開始できませんでした: %v", err)
	}
	app.OnShutdown(func() {
		if svc.bridge != nil {
			_ = svc.bridge.Close()
		}
	})
}
