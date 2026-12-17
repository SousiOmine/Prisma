package main

import (
	"embed"
	"log"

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

	app := application.New(application.Options{
		Name:        "Prisma",
		Description: "即時に書き留めるメモアプリ",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: withAttachments(c, application.AssetFileServerFS(assets)),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	svc.attach(app)
	if err := svc.setupUpdater(); err != nil {
		log.Fatal(err)
	}
	svc.startUpdateChecks()

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Prisma",
		Width:            1280,
		Height:           800,
		MinWidth:         360,
		MinHeight:        480,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
