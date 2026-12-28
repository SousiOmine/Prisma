package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/SousiOmine/Prisma/internal/core"
)

// The frontend is built by Vite into frontend/dist and embedded in the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	prepareDeviceDirs()
	c, err := core.New()
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	svc := NewAppService(c)
	defer svc.closeLibraryWatch()

	opts := application.Options{
		Name:        "Prisma",
		Description: "即時に書き留めるメモアプリ",
		Icon:        appIconPNG,
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: withAttachments(c, application.AssetFileServerFS(assets)),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	}
	if desktopSupported() {
		opts.SingleInstance = desktopSingleInstance(svc)
		opts.ShouldQuit = func() bool {
			quitRequested.Store(true)
			return true
		}
	}
	app := application.New(opts)
	watchSoftKeyboard()
	svc.attach(app)
	if err := svc.setupUpdater(); err != nil {
		log.Fatal(err)
	}
	svc.startUpdateChecks()

	// Launched from the login item: start with the window hidden and stay in
	// the background. The tray icon or a normal launch brings the window back.
	startHidden := desktopSupported() && launchedAtLogin(os.Args)
	win := app.Window.NewWithOptions(prismaWindowOptions(startHidden))
	svc.attachWindow(win)

	if desktopSupported() {
		setupDesktopLifecycle(app, svc)
		svc.applyAutostart()
	}

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// prismaWindowOptions returns the options shared by the main window and
// additional windows opened from a second launch.
func prismaWindowOptions(hidden bool) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:            "Prisma",
		Width:            1280,
		Height:           800,
		MinWidth:         360,
		MinHeight:        480,
		Hidden:           hidden,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	}
}
