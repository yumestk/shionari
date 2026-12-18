package main

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func (app *App) ReadNote(ctx context.Context, id string, created int64) (string, error) {
	text, err := app.note(ctx, id, created, nil, nil)
	if err == nil && app.window != nil {
		app.appearanceCloseArmed.Store(true)
	}
	return text, err
}

func (app *App) SaveNote(ctx context.Context, id string, created int64, expected, next string) error {
	if !utf8.ValidString(next) || len(next) > 1<<20 {
		return appError{Code: "INVALID_NOTE", Message: "手记需为有效文字，最多 1 MiB。"}
	}
	_, err := app.note(ctx, id, created, &expected, &next)
	return err
}

func (app *App) note(ctx context.Context, id string, created int64, expected, next *string) (string, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return "", err
	}
	defer leave()
	if app.library == nil || app.backups.Active == "" {
		return "", app.unavailable()
	}
	work, err := app.library.Get(ctx, id)
	if err != nil {
		return "", operationError(err, "无法读取作品。")
	}
	if work.CreatedAtUtcMs != created {
		return "", appError{Code: "STALE_WORK", Message: "作品已变更，请重新打开。"}
	}
	text, err := storage.Journal(ctx, app.backups.Active, work.ID, created, expected, next)
	if errors.Is(err, storage.ErrNoteConflict) {
		return "", appError{Code: "NOTE_CONFLICT", Message: "另一窗口修改了手记。请复制未保存的文字，重新打开后再编辑。"}
	}
	return text, operationError(err, "无法读写手记，请检查库目录与磁盘空间。")
}

func (app *App) SetProgress(ctx context.Context, id, progress string) (library.WorkSummary, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return library.WorkSummary{}, err
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	w, err := app.library.SetProgress(ctx, id, progress)
	if err == nil {
		app.profileChanged()
	}
	return w, operationError(err, "无法保存游玩进度。")
}

func (app *App) SearchNotes(ctx context.Context, query string) (map[string][]string, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return nil, err
	}
	defer leave()
	if app.library == nil || app.backups.Active == "" {
		return nil, app.unavailable()
	}
	if len(query) > 4096 {
		return nil, appError{Code: "INVALID_QUERY", Message: "请缩短搜索词。"}
	}
	matches, err := storage.SearchNotes(ctx, app.backups.Active, query)
	return matches, operationError(err, "手记暂时无法检索。")
}
