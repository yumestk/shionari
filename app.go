package main

import (
	"context"
	"errors"
	"log"

	"github.com/yumestk/shionari/internal/library"
)

type App struct {
	library *library.Library
}

type storageError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e storageError) Error() string { return e.Message }

func (app *App) CreateWork(ctx context.Context, input library.CreateWorkInput) (library.WorkSummary, error) {
	if app.library == nil {
		return library.WorkSummary{}, unavailableAtStartup()
	}
	work, err := app.library.Create(ctx, input)
	var invalid library.InputError
	if err == nil || errors.As(err, &invalid) {
		return work, err
	}
	log.Printf("save work: %v", err)
	return library.WorkSummary{}, storageError{
		Code: "STORAGE_UNAVAILABLE", Message: "无法保存作品，请检查本地数据库后重试。",
	}
}

func (app *App) ListWorks(ctx context.Context) ([]library.WorkSummary, error) {
	if app.library == nil {
		return nil, unavailableAtStartup()
	}
	works, err := app.library.List(ctx)
	if err != nil {
		log.Printf("list works: %v", err)
		return nil, storageError{Code: "STORAGE_UNAVAILABLE", Message: "无法读取游戏库，请重试。"}
	}
	return works, nil
}

func unavailableAtStartup() error {
	return storageError{
		Code: "STORAGE_UNAVAILABLE", Message: "无法打开本地数据库。请检查数据目录，然后重启 Shionari。",
	}
}
