package main

import (
	"context"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

func (app *App) CoastSamples(ctx context.Context) ([]string, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return nil, err
	}
	defer leave()
	if app.library == nil {
		return nil, app.unavailable()
	}
	ids, err := app.library.CoastSamples(ctx)
	return ids, operationError(err, "无法读取体验样本，请重试。")
}

func (app *App) PersonalProfile(ctx context.Context, year int, zone string) (library.Profile, error) {
	leave, err := app.dataRequest()
	if err != nil {
		return library.Profile{}, err
	}
	defer leave()
	if app.library == nil {
		return library.Profile{}, app.unavailable()
	}
	location, err := time.LoadLocation(zone)
	if zone == "" {
		location = time.Local
	}
	if err != nil {
		return library.Profile{}, appError{Code: "INVALID_TIME_ZONE", Message: "无法识别系统时区，请检查时区设置后重试。"}
	}
	profile, err := app.library.PersonalProfile(ctx, year, location, time.Now())
	return profile, operationError(err, "无法读取个人档案，请重试。")
}
