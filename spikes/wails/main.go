package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

const eventName = "spike:go-event"

func init() {
	application.RegisterEvent[string](eventName)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dir := os.Getenv("GALGAME_SPIKE_DATA_DIR")
	if dir == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(root, "GalgamePhase05Spike")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "probe.sqlite")
	db, err := openStore(path)
	if err != nil {
		return err
	}
	defer db.Close()

	service := &ProbeService{db: db, path: path}
	app := application.New(application.Options{
		Name: "Galgame Phase 0.5 Spike",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Services: []application.Service{application.NewService(service)},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	service.app = app
	service.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Galgame Phase 0.5 Spike",
		Width:  820,
		Height: 620,
		URL:    "/",
	})
	return app.Run()
}
