package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/yumestk/shionari/internal/backup"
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
	if err := labPrepare(); err != nil {
		return err
	}
	labMark("run-enter")
	service := &App{kana: vndb.New(nil)}
	ctx := context.Background()
	dataDir, err := dataDirectory()
	service.dataDir = dataDir
	if err == nil {
		err = os.MkdirAll(dataDir, 0700)
	}
	var active string
	if err == nil {
		appLease, lockErr := backup.OpenLease(dataDir)
		err = lockErr
		if err == nil {
			service.backupLease = appLease
			defer appLease.Close()
			active, err = appLease.ResolveActive(ctx, dataDir)
		}
		if err != nil {
			service.startupIssue = err.Error() + " 数据目录：" + dataDir
		}
	}
	if err == nil {
		service.backups = backup.Store{Root: dataDir, Active: active, Version: strings.TrimSpace(version)}
		labMark("sqlite-open-start")
		db, openErr := storage.Open(ctx, filepath.Join(active, backup.DatabaseName))
		labMark("sqlite-open-end")
		err = openErr
		if err == nil {
			defer db.Close()
			service.db = db
			service.library = library.New(db, active)
			labMark("clean-images-start")
			if err := service.library.CleanCovers(context.Background()); err != nil {
				log.Printf("clean managed covers: %v", err)
			}
			labMark("clean-images-end")
		}
	}
	if err != nil {
		// Keep the window available to explain the failure while leaving the library closed.
		if service.startupIssue == "" && dataDir != "" {
			service.startupIssue = "无法打开 Shionari 数据。请检查数据目录权限及回退备份。数据目录：" + dataDir
		}
		log.Printf("open Shionari data: %v", err)
	}

	app := application.New(application.Options{
		Name:       "Shionari",
		ShouldQuit: service.canCloseAppearance,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: labAssets(service.assets),
		},
		Services: []application.Service{application.NewService(service)},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	labMark("window-config-start")
	service.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Shionari（潮鳴り）",
		Width:            860,
		Height:           640,
		URL:              "/",
		EnableFileDrop:   true,
		BackgroundType:   application.BackgroundTypeSolid,
		BackgroundColour: application.NewRGB(16, 28, 44), // Match the CSS page background.
	})
	labMark("window-config-end")
	labWindow(service.window)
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
	defer func() {
		if err := service.clearRestore(); err != nil {
			log.Printf("clean restore staging: %v", err)
		}
	}()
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
