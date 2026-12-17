package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/windowlife"
)

type BackupChoice struct {
	Token  string `json:"token"`
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

type RestorePreview struct {
	Token        string          `json:"token"`
	Manifest     backup.Manifest `json:"manifest"`
	CurrentWorks int             `json:"currentWorks"`
}

type pendingBackup struct {
	token       string
	destination backup.Destination
}

type pendingRestore struct {
	token string
	stage *backup.Stage
}

func (app *App) dataRequest() (func(), error) {
	if app.maintaining.Load() || app.restartNeeded.Load() {
		return nil, app.maintenanceAccessError()
	}
	app.dataAccess.RLock()
	if app.maintaining.Load() || app.restartNeeded.Load() {
		app.dataAccess.RUnlock()
		return nil, app.maintenanceAccessError()
	}
	return app.dataAccess.RUnlock, nil
}

func (app *App) maintenanceAccessError() error {
	if app.restartNeeded.Load() {
		return appError{Code: "RESTART_REQUIRED", Message: "恢复已完成，请退出后重新启动 Shionari。"}
	}
	return appError{Code: "MAINTENANCE", Message: "Shionari 正在备份或恢复，请稍候。"}
}

// Dialogs and staging tokens are serialized separately from live library access.
func (app *App) backupRequest() (func(), error) {
	if !app.backupFlow.TryLock() {
		return nil, appError{Code: "MAINTENANCE", Message: "已有备份或恢复操作在进行。"}
	}
	if app.desktop != nil && !app.desktop.SetMaintenance(windowlife.Busy) {
		app.backupFlow.Unlock()
		return nil, app.maintenanceAccessError()
	}
	app.backupBusy.Store(true)
	return func() {
		app.backupBusy.Store(false)
		if app.desktop != nil {
			next := windowlife.Ready
			if app.restartNeeded.Load() {
				next = windowlife.RestartRequired
			}
			app.desktop.SetMaintenance(next)
		}
		app.backupFlow.Unlock()
	}, nil
}

func (app *App) maintenance(ctx context.Context, action func() error) (err error) {
	if app.restartNeeded.Load() {
		return app.maintenanceAccessError()
	}
	if app.db == nil || app.backupLease == nil {
		return app.unavailable()
	}
	app.maintaining.Store(true)
	defer app.maintaining.Store(false)
	app.dataAccess.Lock()
	defer app.dataAccess.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	release, err := app.backupLease.Exclusive()
	if err != nil {
		if !app.backupLease.Valid() {
			app.restartNeeded.Store(true)
		}
		return err
	}
	defer func() {
		if releaseErr := release(app.restartNeeded.Load()); releaseErr != nil {
			app.restartNeeded.Store(true)
			err = errors.Join(err, releaseErr)
		}
	}()
	return action()
}

func (app *App) ChooseBackupDestination() (*BackupChoice, error) {
	return app.chooseBackupDestination(func() (string, error) {
		return application.Get().Dialog.SaveFile().AttachToWindow(app.window).
			SetMessage("创建 Shionari 备份").AddFilter("Shionari ZIP 备份", "*.zip").
			SetFilename("Shionari-Backup-" + time.Now().Format("20060102-150405") + ".zip").
			CanCreateDirectories(true).PromptForSingleSelection()
	})
}

func (app *App) chooseBackupDestination(pick func() (string, error)) (*BackupChoice, error) {
	done, err := app.backupRequest()
	if err != nil {
		return nil, err
	}
	defer done()
	app.backupChoice = nil
	if app.restartNeeded.Load() {
		return nil, app.maintenanceAccessError()
	}
	path, err := fileSelection(runtime.GOOS, pick)
	if err != nil || path == "" {
		return nil, err
	}
	if filepath.Ext(path) == "" {
		path += ".zip"
	}
	destination, err := app.backups.ProbeDestination(path)
	if err != nil {
		return nil, backupError("无法使用所选备份位置", err)
	}
	token := rand.Text()
	app.backupChoice = &pendingBackup{token, destination}
	return &BackupChoice{token, destination.Path, destination.Exists()}, nil
}

func (app *App) CreateBackup(ctx context.Context, token string, overwrite bool) (backup.Result, error) {
	done, err := app.backupRequest()
	if err != nil {
		return backup.Result{}, err
	}
	defer done()
	choice := app.backupChoice
	if choice == nil || choice.token != token {
		return backup.Result{}, appError{Code: "BACKUP_SELECTION_EXPIRED", Message: "保存位置已经失效，请重新选择。"}
	}
	app.backupChoice = nil
	var result backup.Result
	err = app.maintenance(ctx, func() error {
		var err error
		result, err = app.backups.Create(ctx, app.db, choice.destination, overwrite)
		return err
	})
	if result.Path != "" {
		app.lastBackup = result.Path
	}
	return result, backupError("无法创建备份", err)
}

func (app *App) PreviewRestore(ctx context.Context) (*RestorePreview, error) {
	return app.previewRestore(ctx, func() (string, error) {
		return application.Get().Dialog.OpenFile().AttachToWindow(app.window).
			SetTitle("选择 Shionari ZIP 备份").AddFilter("Shionari ZIP 备份", "*.zip").PromptForSingleSelection()
	})
}

func (app *App) previewRestore(ctx context.Context, pick func() (string, error)) (*RestorePreview, error) {
	done, err := app.backupRequest()
	if err != nil {
		return nil, err
	}
	defer done()
	if err := app.clearRestore(); err != nil {
		return nil, backupError("无法清理上一次暂存", err)
	}
	path, err := fileSelection(runtime.GOOS, pick)
	if err != nil || path == "" {
		return nil, err
	}
	var current int
	err = app.maintenance(ctx, func() error {
		var err error
		current, err = backup.CurrentWorkCount(ctx, app.db)
		return err
	})
	if err != nil {
		return nil, backupError("无法预检恢复", err)
	}
	stage, err := app.backups.Preview(ctx, path)
	if err != nil {
		return nil, backupError("备份未通过预检", err)
	}
	token := rand.Text()
	app.restoreChoice = &pendingRestore{token, stage}
	return &RestorePreview{token, stage.Manifest, current}, nil
}

func (app *App) CancelRestore(token string) error {
	done, err := app.backupRequest()
	if err != nil {
		return err
	}
	defer done()
	if app.restoreChoice == nil || app.restoreChoice.token != token {
		return nil
	}
	return backupError("无法清理本次恢复暂存", app.clearRestore())
}

func (app *App) clearRestore() error {
	if app.restoreChoice == nil {
		return nil
	}
	if err := app.restoreChoice.stage.Close(); err != nil {
		return err
	}
	app.restoreChoice = nil
	return nil
}

func (app *App) RestoreBackup(ctx context.Context, token string) (backup.RestoreResult, error) {
	done, err := app.backupRequest()
	if err != nil {
		return backup.RestoreResult{}, err
	}
	defer done()
	choice := app.restoreChoice
	if choice == nil || choice.token != token {
		return backup.RestoreResult{}, appError{Code: "BACKUP_SELECTION_EXPIRED", Message: "恢复预览已经失效，请重新选择备份。"}
	}
	var result backup.RestoreResult
	err = app.maintenance(ctx, func() error {
		var err error
		result, err = app.backups.Restore(ctx, app.db, choice.stage)
		if result.RollbackPath != "" {
			app.restartNeeded.Store(true)
			app.lastBackup = result.RollbackPath
			if app.runner != nil {
				app.runner.Close()
			}
			if err := app.db.Close(); err != nil {
				result.Warning = "恢复已提交，旧数据库关闭时有错误。请退出后重新启动并检查恢复结果。"
			}
		}
		return err
	})
	if err := app.clearRestore(); err != nil {
		log.Printf("clean restore staging: %v", err)
		if result.RollbackPath != "" {
			result.Warning = "恢复已提交，暂存清理未能完成。请保留回退备份。"
		}
	}
	return result, backupError("恢复未提交，当前库仍保留", err)
}

func (app *App) OpenBackupLocation() error {
	done, err := app.backupRequest()
	if err != nil {
		return err
	}
	defer done()
	if app.lastBackup == "" {
		return appError{Code: "BACKUP_SELECTION_EXPIRED", Message: "本次会话还没有可打开的备份位置。"}
	}
	return backupError("无法打开备份所在目录", openDataDirectory(filepath.Dir(app.lastBackup), revealDirectory))
}

func backupError(phase string, err error) error {
	if err == nil {
		return nil
	}
	var e appError
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, backup.ErrBusy) || errors.Is(err, backup.ErrRunning) {
		return appError{Code: "MAINTENANCE_BLOCKED", Message: err.Error()}
	}
	log.Printf("%s: %v", phase, err)
	message := err.Error()
	// Avoid returning the full filesystem path or raw database content.
	if strings.ContainsAny(message, "/\\") || strings.Contains(message, "SQL logic") {
		message = "请检查文件是否完整、存储空间、访问权限及文件占用。"
	}
	return appError{Code: "BACKUP_FAILED", Message: fmt.Sprintf("%s。%s", phase, message)}
}
