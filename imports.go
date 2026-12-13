package main

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/yumestk/shionari/internal/exe"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/vndb"
)

type DuplicateWork struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

type EXESelection struct {
	Hints      exe.Hints       `json:"hints"`
	Duplicates []DuplicateWork `json:"duplicates"`
}

type ImportResult struct {
	Work         *library.WorkSummary `json:"work"`
	Duplicates   []DuplicateWork      `json:"duplicates"`
	CoverWarning string               `json:"coverWarning"`
}

func (app *App) ChooseEXE(ctx context.Context) (*EXESelection, error) {
	if app.library == nil {
		return nil, app.unavailable()
	}
	source, err := fileSelection(runtime.GOOS, func() (string, error) {
		return application.Get().Dialog.OpenFile().AttachToWindow(app.window).
			SetTitle("选择游戏 EXE").AddFilter("Windows 可执行文件", "*.exe").PromptForSingleSelection()
	})
	if err != nil || source == "" {
		return nil, err
	}
	selection, err := app.InspectEXE(ctx, source)
	if err != nil {
		return nil, err
	}
	return &selection, nil
}

func (app *App) InspectEXE(ctx context.Context, source string) (EXESelection, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return EXESelection{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return EXESelection{}, app.unavailable()
	}
	hints, err := exe.Inspect(source, runtime.GOOS)
	if err != nil {
		return EXESelection{}, invalidEXE(err)
	}
	matches, err := app.duplicates(ctx, source)
	return EXESelection{Hints: hints, Duplicates: matches}, err
}

func invalidEXE(err error) error {
	return library.InputError{Code: "INVALID_EXE", Field: "launchPath", Message: err.Error()}
}

func (app *App) duplicates(ctx context.Context, source string) ([]DuplicateWork, error) {
	works, err := app.library.List(ctx)
	if err != nil {
		return nil, operationError(err, "无法检查已有启动路径，请重试。")
	}
	matches := []DuplicateWork{}
	for _, work := range works {
		if work.LaunchPath != nil && exe.SamePath(source, *work.LaunchPath, runtime.GOOS) {
			matches = append(matches, DuplicateWork{ID: work.ID, Title: work.Title, Path: *work.LaunchPath})
		}
	}
	return matches, nil
}

func (app *App) SearchVNDB(ctx context.Context, term string) ([]vndb.Candidate, error) {
	return app.kana.Search(ctx, term)
}

func (app *App) LookupVNDB(ctx context.Context, id string) (vndb.Detail, error) {
	return app.kana.Lookup(ctx, id)
}

func (app *App) SaveImport(ctx context.Context, input library.WorkInput, ticket string, downloadCover, allowDuplicate bool) (ImportResult, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return ImportResult{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return ImportResult{}, app.unavailable()
	}
	if input.LaunchPath != nil && strings.TrimSpace(*input.LaunchPath) != "" {
		path := *input.LaunchPath
		if _, err := exe.Inspect(path, runtime.GOOS); err != nil {
			return ImportResult{}, invalidEXE(err)
		}
		if !allowDuplicate {
			matches, err := app.duplicates(ctx, path)
			if err != nil {
				return ImportResult{}, err
			}
			if len(matches) > 0 {
				return ImportResult{Duplicates: matches}, nil
			}
		}
	}
	var metadata *library.VNDBMetadata
	if ticket != "" {
		selected, err := app.kana.Confirmed(ticket)
		if err != nil {
			return ImportResult{}, err
		}
		value := library.VNDBMetadata(selected.Metadata)
		metadata = &value
	}
	work, err := app.library.CreateImported(ctx, input, metadata)
	if err != nil {
		return ImportResult{}, operationError(err, "无法导入作品，请检查本地数据库后重试。")
	}
	return app.finishCover(ctx, work, ticket, downloadCover && metadata != nil), nil
}

func (app *App) LinkVNDB(ctx context.Context, id, ticket string, useTitle, useSynopsis, downloadCover bool) (ImportResult, error) {
	leave, guardErr := app.dataRequest()
	if guardErr != nil {
		return ImportResult{}, guardErr
	}
	defer leave()
	if app.library == nil {
		return ImportResult{}, app.unavailable()
	}
	selected, err := app.kana.Confirmed(ticket)
	if err != nil {
		return ImportResult{}, err
	}
	var title, synopsis *string
	if useTitle {
		title = &selected.Title
	}
	if useSynopsis {
		synopsis = &selected.Synopsis
	}
	work, err := app.library.AssociateVNDB(ctx, id, library.VNDBMetadata(selected.Metadata), title, synopsis)
	if err != nil {
		return ImportResult{}, operationError(err, "无法关联 VNDB 资料，请检查本地数据库后重试。")
	}
	return app.finishCover(ctx, work, ticket, downloadCover), nil
}

func (app *App) finishCover(ctx context.Context, work library.WorkSummary, ticket string, requested bool) ImportResult {
	defer app.profileChanged()
	result := ImportResult{Work: &work}
	if !requested {
		return result
	}
	data, err := app.kana.DownloadCover(ctx, ticket, library.MaxCoverBytes)
	if err == nil {
		var updated library.WorkSummary
		updated, err = app.library.SetDownloadedCover(ctx, work, data)
		if err == nil {
			result.Work = &updated
			return result
		}
	}
	log.Printf("save VNDB cover: %v", err)
	result.CoverWarning = "作品资料已保存，VNDB 封面未更新。可稍后重试或选择本地封面。"
	return result
}

func (app *App) servePreview(w http.ResponseWriter, r *http.Request) {
	if app.kana == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, vndb.PreviewPrefix)
	data, err := app.kana.Preview(r.Context(), key, 1<<20)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	format, err := library.ValidateCover(data)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/"+format)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
