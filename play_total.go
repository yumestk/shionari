package main

import "context"

func (app *App) GetPlayTotal(ctx context.Context, id string) (int64, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return 0, err
	}
	defer leave()
	if app.library == nil {
		return 0, app.unavailable()
	}
	total, err := app.library.PlayTotal(ctx, id)
	return total, operationError(err, "无法读取累计游玩时长。")
}

func (app *App) GetPlayTotals(ctx context.Context) (map[string]int64, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return nil, err
	}
	defer leave()
	if app.library == nil {
		return nil, app.unavailable()
	}
	totals, err := app.library.PlayTotals(ctx)
	return totals, operationError(err, "无法读取游戏库时长。")
}
