package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/yumestk/shionari/internal/launch"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
	"github.com/yumestk/shionari/internal/vndb"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[bool]("launch:changed")
	application.RegisterEvent[bool]("profile:changed")
	application.RegisterEvent[bool]("appearance:flush")
	application.RegisterEvent[[]string]("import:exe-drop")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	service := &App{kana: vndb.New(nil)}
	dataDir, err := dataDirectory()
	service.dataDir = dataDir
	if err == nil {
		err = os.MkdirAll(dataDir, 0700)
	}
	if err == nil {
		db, openErr := storage.Open(context.Background(), filepath.Join(dataDir, "shionari.sqlite"))
		err = openErr
		if err == nil {
			defer db.Close()
			service.db = db
			service.library = library.New(db, dataDir)
			if err := service.library.CleanCovers(context.Background()); err != nil {
				log.Printf("clean managed covers: %v", err)
			}
		}
	}
	if err != nil {
		// Keep the window available to explain the problem without exposing the local path.
		log.Printf("open Shionari data: %v", err)
	}

	app := application.New(application.Options{
		Name:       "Shionari",
		ShouldQuit: service.canCloseAppearance,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: service.assets,
		},
		Services: []application.Service{application.NewService(service)},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	service.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Shionari（潮鳴り）",
		Width:            860,
		Height:           640,
		URL:              "/",
		EnableFileDrop:   true,
		BackgroundType:   application.BackgroundTypeSolid,
		BackgroundColour: application.NewRGB(16, 28, 44), // Match the CSS page background.
	})
	service.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !service.canCloseAppearance() {
			event.Cancel()
		}
	})
	service.window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		drop := event.Context().DropTargetDetails()
		if drop != nil && drop.ElementID == "exe-drop" {
			service.window.EmitEvent("import:exe-drop", event.Context().DroppedFiles())
		}
	})
	if service.library != nil {
		service.library.SetPlaySettlementListener(service.profileChanged)
		service.runner = launch.New(service.library, func() {
			service.window.EmitEvent("launch:changed", true)
		})
		defer service.runner.Close()
	}
	return app.Run()
}

func dataDirectory() (string, error) {
	if override := os.Getenv("SHIONARI_DATA_DIR"); override != "" {
		return filepath.Abs(override)
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "Shionari"), nil
}
