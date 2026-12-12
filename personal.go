package main

import (
	"context"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

func (app *App) SavePersonal(ctx context.Context, id string, input library.PersonalInput) (library.WorkSummary, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return library.WorkSummary{}, err
	}
	defer leave()
	if app.library == nil {
		return library.WorkSummary{}, app.unavailable()
	}
	work, err := app.library.SavePersonal(ctx, id, input)
	return work, operationError(err, "无法保存个人档案，请重试。")
}

func (app *App) SaveManualPlay(ctx context.Context, workID, recordID string, input library.ManualPlayInput) error {
	leave, err := app.dataRequest()
	if err != nil {
		return err
	}
	defer leave()
	if app.library == nil {
		return app.unavailable()
	}
	return operationError(app.library.SaveManualPlay(ctx, workID, recordID, input, time.Now()), "无法保存手动记录，请重试。")
}

func (app *App) DeleteManualPlay(ctx context.Context, workID, recordID string) error {
	leave, err := app.dataRequest()
	if err != nil {
		return err
	}
	defer leave()
	if app.library == nil {
		return app.unavailable()
	}
	return operationError(app.library.DeleteManualPlay(ctx, workID, recordID), "无法删除手动记录，请重试。")
}
