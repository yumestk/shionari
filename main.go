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
	"github.com/yumestk/shionari/internal/notice"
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

var coastPreview string

func main() {
	if err := run(); err != nil {
		if coastPreview == "beta" {
			notice.Message("未能打开日用库，已停止启动。请关闭其他潮鸣窗口和游戏，确认程序仍在原目录，并检查磁盘空间。请保留所有数据文件。\n\n"+err.Error(), true)
			os.Exit(1)
		}
		log.Fatal(err)
	}
}

func run() error {
	service := &App{kana: vndb.New(nil)}
	ctx := context.Background()
	dataDir, err := dataDirectory()
	service.dataDir = dataDir
	var portable *backup.PortableSession
	if coastPreview == "beta" {
		if err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		build, err := backup.FileDigest(exe)
		if err != nil {
			return err
		}
		base := filepath.Dir(dataDir)
		if backup.CanCreatePortable(base) {
			if !notice.ConfirmNew() {
				return nil
			}
			portable, err = backup.CreatePortable(base, build)
		} else {
			portable, err = backup.PreparePortable(base, build)
		}
		if err != nil {
			return err
		}
		defer portable.Close()
	}
	if err == nil && portable == nil {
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
		db, openErr := storage.Open(ctx, filepath.Join(active, backup.DatabaseName))
		err = openErr
		if err == nil {
			defer db.Close()
			if portable != nil {
				if err := portable.Ready(); err != nil {
					return err
				}
			}
			service.db = db
			service.library = library.New(db, active)
			if err := service.library.CleanCovers(context.Background()); err != nil {
				log.Printf("clean managed covers: %v", err)
			}
		}
	}
	if err != nil {
		if portable != nil {
			return err
		}
		// Keep the window available to explain the failure while leaving the library closed.
		if service.startupIssue == "" && dataDir != "" {
			service.startupIssue = "无法打开 Shionari 数据。请检查数据目录权限及回退备份。数据目录：" + dataDir
		}
		log.Printf("open Shionari data: %v", err)
	}

	title := "Shionari（潮鳴り）"
	var windows application.WindowsOptions
	if portable != nil {
		title = "Shionari · 潮鸣  |  " + strings.TrimSpace(version) + " · 个人收藏馆"
		windows.WebviewUserDataPath = filepath.Join(dataDir, "WebView2")
	} else if coastPreview == "isolated" {
		title = "Shionari · 潮鸣  |  海岸线 · 独立体验库"
		if dataDir == "" {
			return err
		}
		windows.WebviewUserDataPath = filepath.Join(dataDir, "WebView2")
	}
	app := application.New(application.Options{
		Windows:    windows,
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
		Title:            title,
		Width:            1200,
		MinWidth:         800,
		Height:           780,
		MinHeight:        590,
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
	defer func() {
		if err := service.clearRestore(); err != nil {
			log.Printf("clean restore staging: %v", err)
		}
	}()
	return app.Run()
}

func dataDirectory() (string, error) {
	if coastPreview == "isolated" || coastPreview == "beta" {
		file, err := os.Executable()
		if err != nil {
			return "", err
		}
		if coastPreview == "beta" {
			return filepath.Join(filepath.Dir(file), backup.PortableData), nil
		}
		return filepath.Join(filepath.Dir(file), "CoastLibrary"), nil
	}
	if override := os.Getenv("SHIONARI_DATA_DIR"); override != "" {
		return filepath.Abs(override)
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "Shionari"), nil
}
