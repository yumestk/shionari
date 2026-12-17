package main

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/yumestk/shionari/internal/storage"
)

//go:embed VERSION
var version string

const repositoryURL = "https://github.com/yumestk/shionari"

type AppearanceSettings struct {
	Preferences storage.Appearance `json:"preferences"`
	Defaults    storage.Appearance `json:"defaults"`
}

// Use pointers so a missing blur value is distinguishable from 0%.
type AppearanceInput struct {
	Blur       *int    `json:"blur"`
	Brightness *int    `json:"brightness"`
	Motion     *string `json:"motion"`
}

type AppDetails struct {
	TrayEnabled  bool   `json:"trayEnabled,omitempty"`
	Version      string `json:"version"`
	DataDir      string `json:"dataDir"`
	StartupIssue string `json:"startupIssue,omitempty"`
}

func (app *App) GetAppearance(ctx context.Context) (AppearanceSettings, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return AppearanceSettings{}, guardErr
	}
	defer leave()
	if app.db == nil {
		return AppearanceSettings{}, app.unavailable()
	}
	preferences, err := storage.ReadAppearance(ctx, app.db)
	if err == nil && app.window != nil {
		app.appearanceCloseArmed.Store(true)
	}
	return AppearanceSettings{Preferences: preferences, Defaults: storage.DefaultAppearance()},
		operationError(err, "无法读取外观设置。")
}

func (app *App) SaveAppearance(ctx context.Context, input AppearanceInput) error {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return guardErr
	}
	defer leave()
	if app.db == nil {
		return app.unavailable()
	}
	if input.Blur == nil || input.Brightness == nil || input.Motion == nil {
		return appError{Code: "INVALID_APPEARANCE", Message: "外观设置缺少必要值。"}
	}
	err := storage.SaveAppearance(ctx, app.db, storage.Appearance{
		Blur: *input.Blur, Brightness: *input.Brightness, Motion: *input.Motion,
	})
	if errors.Is(err, storage.ErrInvalidAppearance) {
		return appError{Code: "INVALID_APPEARANCE", Message: "外观设置的值超出有效范围。"}
	}
	return operationError(err, "无法保存外观设置，请重试。")
}

func (app *App) canCloseAppearance() bool {
	if app.backupBusy.Load() {
		return false
	}
	if app.restartNeeded.Load() {
		return true
	}
	if !app.appearanceCloseArmed.Load() || app.appearanceCloseAllowed.Load() {
		return true
	}
	app.window.EmitEvent("appearance:flush", true)
	return false
}

func (app *App) FinishWindowSave(ticket string, saved bool) {
	if app.desktop != nil {
		app.desktop.Finish(ticket, saved)
	}
}

func (app *App) SkipWindowSave(ticket string) {
	if app.desktop != nil {
		app.desktop.SkipSave(ticket)
	}
}

func (app *App) RequestStopAndQuit() {
	if app.desktop != nil && app.runner != nil {
		app.desktop.RequestQuit()
	}
}

func (app *App) FinishAppearanceClose() {
	if app.desktop != nil {
		if app.restartNeeded.Load() && !app.backupBusy.Load() {
			app.desktop.RequestQuit()
		}
		return
	}
	if app.window != nil && !app.backupBusy.Load() {
		app.appearanceCloseAllowed.Store(true)
		app.window.Close()
	}
}

func (app *App) GetAppDetails() AppDetails {
	return AppDetails{TrayEnabled: app.desktop != nil && app.runner != nil, Version: strings.TrimSpace(version), DataDir: app.dataDir, StartupIssue: app.startupIssue}
}

func (app *App) OpenDataDirectory() error {
	if err := openDataDirectory(app.dataDir, revealDirectory); err != nil {
		return appError{Code: "DIRECTORY_OPEN_FAILED", Message: "无法打开当前数据目录，请检查目录是否存在及访问权限。"}
	}
	return nil
}

func openDataDirectory(path string, open func(string) error) error {
	if !filepath.IsAbs(path) {
		return errors.New("application data directory is unavailable")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("application data path is not a directory")
	}
	return open(path)
}

func (app *App) CopyDataDirectory() error {
	copied := app.dataDir != "" && application.InvokeSyncWithResult(func() bool {
		return application.Get().Clipboard.SetText(app.dataDir)
	})
	if !copied {
		return appError{Code: "DIRECTORY_COPY_FAILED", Message: "无法复制数据目录，请手动选中路径复制。"}
	}
	return nil
}

func (app *App) OpenAboutLink(link string) error {
	var target string
	switch link {
	case "repository":
		target = repositoryURL
	case "license":
		target = repositoryURL + "/blob/main/LICENSE"
	case "notices":
		target = repositoryURL + "/blob/main/THIRD_PARTY_NOTICES.md"
	default:
		return appError{Code: "UNKNOWN_LINK", Message: "无法识别此链接。"}
	}
	if err := application.Get().Browser.OpenURL(target); err != nil {
		return appError{Code: "BROWSER_OPEN_FAILED", Message: "无法打开系统默认浏览器。"}
	}
	return nil
}
