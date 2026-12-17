package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	_ "time/tzdata"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/launch"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/vndb"
	"github.com/yumestk/shionari/internal/windowlife/desktop"
)

type App struct {
	desktop                desktop.Host
	dataAccess             sync.RWMutex
	maintaining            atomic.Bool
	restartNeeded          atomic.Bool
	backupBusy             atomic.Bool
	backupFlow             sync.Mutex
	backupLease            *backup.Lease
	backups                backup.Store
	backupChoice           *pendingBackup
	restoreChoice          *pendingRestore
	lastBackup             string
	startupIssue           string
	db                     *sql.DB
	dataDir                string
	appearanceCloseArmed   atomic.Bool
	appearanceCloseAllowed atomic.Bool
	runner                 *launch.Service
	library                *library.Library
	kana                   *vndb.Client
	window                 *application.WebviewWindow
}

type appError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e appError) Error() string { return e.Message }

func (app *App) CreateWork(ctx context.Context, input library.WorkInput) (library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.WorkSummary{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.Create(ctx, input)
	if err == nil {
		app.profileChanged()
	}
	return work, operationError(err, "无法保存作品，请检查本地数据库后重试。")
}

func (app *App) ListWorks(ctx context.Context) ([]library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return nil, guardErr
	}
	defer leave()
	if app.library == nil {
		return nil, app.unavailable()
	}
	works, err := app.library.List(ctx)
	return works, operationError(err, "无法读取游戏库，请重试。")
}

func (app *App) GetWork(ctx context.Context, id string) (library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.WorkSummary{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.Get(ctx, id)
	return work, operationError(err, "无法读取作品详情，请重试。")
}

func (app *App) GetPlayHistory(ctx context.Context, id string) (library.PlayHistory, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.PlayHistory{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.PlayHistory{}, app.unavailable()
	}
	history, err := app.library.PlayHistory(ctx, id)
	return history, operationError(err, "无法读取游玩记录。")
}

func (app *App) GetProfile(ctx context.Context, year int, timeZone string) (library.Profile, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.Profile{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.Profile{}, app.unavailable()
	}
	zone, err := time.LoadLocation(timeZone)
	if timeZone == "" {
		zone = time.Local
	}
	if err != nil {
		return library.Profile{}, appError{Code: "INVALID_TIME_ZONE", Message: "无法识别系统时区，请检查时区设置后重试。"}
	}
	profile, err := app.library.Profile(ctx, year, zone, time.Now())
	return profile, operationError(err, "无法读取个人档案，请重试。")
}

func (app *App) profileChanged() {
	if app.window != nil {
		app.window.EmitEvent("profile:changed", true)
	}
}

func (app *App) UpdateWork(ctx context.Context, id string, input library.WorkInput) (library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.WorkSummary{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.Update(ctx, id, input)
	if err == nil {
		app.profileChanged()
	}
	return work, operationError(err, "无法保存作品，请检查本地数据库后重试。")
}

func (app *App) SetFavorite(ctx context.Context, id string, favorite bool) (library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.WorkSummary{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.SetFavorite(ctx, id, favorite)
	return work, operationError(err, "无法更新收藏状态，请重试。")
}

func (app *App) DeleteWork(ctx context.Context, id string) error {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return guardErr
	}
	defer leave()
	if app.library == nil {
		return app.unavailable()
	}
	err := app.library.Delete(ctx, id)
	if err == nil {
		app.profileChanged()
	}
	return operationError(err, "无法删除作品，请重试。")
}

func (app *App) ChooseCover(ctx context.Context, id string) (*library.WorkSummary, error) {
	return app.chooseCover(ctx, id, runtime.GOOS, func() (string, error) {
		return application.Get().Dialog.OpenFile().
			AttachToWindow(app.window).
			SetTitle("选择本地封面").
			AddFilter("JPEG、PNG、WebP", "*.jpg;*.jpeg;*.png;*.webp").
			AddFilter("所有文件", "*.*").
			PromptForSingleSelection()
	})
}

func (app *App) chooseCover(ctx context.Context, id, platform string, prompt func() (string, error)) (*library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return nil, guardErr
	}
	defer leave()
	if app.library == nil {
		return nil, app.unavailable()
	}
	source, err := fileSelection(platform, prompt)
	if err != nil || source == "" {
		return nil, err
	}
	work, err := app.library.SetCover(ctx, id, source)
	if err != nil {
		return nil, operationError(err, "无法保存封面，请检查应用数据目录后重试。")
	}
	return &work, nil
}

func fileSelection(platform string, prompt func() (string, error)) (string, error) {
	source, err := prompt()
	// Wails v3.1.0 returns this internal sentinel directly on Windows.
	if platform == "windows" && err != nil && err.Error() == "cancelled by user" && source == "" {
		return "", nil
	}
	if err != nil {
		log.Printf("show file picker: %v", err)
		return "", appError{Code: "FILE_DIALOG_FAILED", Message: "无法打开文件选择窗口，请重试。"}
	}
	return source, nil
}

func (app *App) RemoveCover(ctx context.Context, id string) (library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.WorkSummary{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.RemoveCover(ctx, id)
	return work, operationError(err, "无法移除封面，请重试。")
}

func (app *App) ChooseBackground(ctx context.Context, id string) (*library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return nil, guardErr
	}
	defer leave()
	if app.library == nil {
		return nil, app.unavailable()
	}
	source, err := fileSelection(runtime.GOOS, func() (string, error) {
		return application.Get().Dialog.OpenFile().
			AttachToWindow(app.window).
			SetTitle("选择本地高清背景").
			AddFilter("JPEG、PNG、WebP", "*.jpg;*.jpeg;*.png;*.webp").
			AddFilter("所有文件", "*.*").
			PromptForSingleSelection()
	})
	if err != nil || source == "" {
		return nil, err
	}
	work, err := app.library.SetBackground(ctx, id, source)
	if err != nil {
		return nil, operationError(err, "无法保存背景，请检查应用数据目录后重试。")
	}
	return &work, nil
}

func (app *App) RemoveBackground(ctx context.Context, id string) (library.WorkSummary, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return library.WorkSummary{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.RemoveBackground(ctx, id)
	return work, operationError(err, "无法移除背景，请重试。")
}

func (app *App) assets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, vndb.PreviewPrefix) {
			app.servePreview(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, library.CoverPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		leave, err := app.dataRequest()
		if err != nil {
			http.Error(w, "library unavailable", http.StatusServiceUnavailable)
			return
		}
		defer leave()
		if app.library == nil {
			http.NotFound(w, r)
			return
		}
		app.library.ServeCover(w, r)
	})
}

func operationError(err error, message string) error {
	var invalid library.InputError
	switch {
	case err == nil, errors.As(err, &invalid):
		return err
	case errors.Is(err, library.ErrLaunchOccupied):
		return appError{Code: "LAUNCH_OCCUPIED", Message: "作品已有启动或跟踪占位。占位释放后才能再次启动、删除或修改路径。"}
	case errors.Is(err, library.ErrWorkNotFound):
		return appError{Code: "WORK_NOT_FOUND", Message: "作品记录已不存在。"}
	default:
		log.Printf("%s %v", message, err)
		return appError{Code: "STORAGE_UNAVAILABLE", Message: message}
	}
}

func (app *App) unavailable() error {
	if app.startupIssue != "" {
		return appError{Code: "STORAGE_UNAVAILABLE", Message: app.startupIssue}
	}
	return unavailableAtStartup()
}

func unavailableAtStartup() error {
	return appError{
		Code: "STORAGE_UNAVAILABLE", Message: "无法打开本地数据库。请检查数据目录，然后重启 Shionari。",
	}
}

func (app *App) LaunchStatuses(ctx context.Context) ([]launch.Status, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return nil, guardErr
	}
	defer leave()
	if app.runner == nil {
		return nil, app.unavailable()
	}
	states, err := app.runner.Statuses(ctx)
	return states, operationError(err, "无法读取游戏运行状态，请重试。")
}

func (app *App) StartGame(ctx context.Context, id string) error {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return guardErr
	}
	defer leave()
	if app.runner == nil {
		return app.unavailable()
	}
	err := app.runner.Start(ctx, id)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, launch.ErrUnsupported), errors.Is(err, launch.ErrClosing):
		return appError{Code: "LAUNCH_UNAVAILABLE", Message: err.Error()}
	case errors.Is(err, library.ErrLaunchMissing):
		return appError{Code: "LAUNCH_MISSING", Message: "未配置启动路径。请编辑作品后重试。"}
	case errors.Is(err, library.ErrLaunchOccupied), errors.Is(err, library.ErrWorkNotFound):
		return operationError(err, "无法启动游戏。")
	case launch.IsInvalidPath(err):
		return appError{Code: "LAUNCH_INVALID", Message: "启动路径失效。请检查或编辑作品的 EXE 路径。"}
	default:
		log.Printf("start game %s: %v", id, err)
		return appError{Code: "LAUNCH_FAILED", Message: "游戏启动或跟踪失败。请查看当前运行状态、EXE 路径和诊断日志。"}
	}
}

func (app *App) RecoverLaunch(ctx context.Context, id, expected string, confirmed, restarted bool) (string, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return "", guardErr
	}
	defer leave()
	if app.runner == nil {
		return "", app.unavailable()
	}
	reason, err := app.runner.Recover(ctx, id, expected, confirmed, restarted)
	switch {
	case err == nil:
		return reason, nil
	case errors.Is(err, library.ErrLaunchChanged):
		return "", appError{Code: "LAUNCH_CHANGED", Message: "启动占位已经变化。请重新检查后再操作。"}
	case errors.Is(err, launch.ErrRecoveryBlocked),
		errors.Is(err, launch.ErrRecoveryConfirmation),
		errors.Is(err, launch.ErrRecoveryRestart),
		errors.Is(err, launch.ErrUnsupported),
		errors.Is(err, launch.ErrClosing):
		return "", appError{Code: "LAUNCH_RECOVERY_BLOCKED", Message: err.Error()}
	default:
		return "", operationError(err, "无法解除启动占位，请重新检查。")
	}
}
