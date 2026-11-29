package main

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestChooseCoverSelection(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := App{library: library.New(db, dir)}
	created, err := app.CreateWork(ctx, library.WorkInput{Title: "潮鳴り"})
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "表紙.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2))), file.Close()); err != nil {
		t.Fatal(err)
	}
	saved, err := app.chooseCover(ctx, created.ID, "windows", func() (string, error) { return source, nil })
	if err != nil || saved == nil || saved.CoverRef == nil {
		t.Fatalf("selection: %+v, %v", saved, err)
	}
	for _, tc := range []struct {
		name, platform, source string
		pickerError            error
		want                   string
	}{
		{"Windows cancel", "windows", "", errors.New("cancelled by user"), ""},
		{"macOS cancel", "darwin", "", nil, ""},
		{"picker failure", "windows", "", errors.New("cannot show file dialog"), "FILE_DIALOG_FAILED"},
		{"similar error retained", "windows", "", errors.New("dialog error: cancelled by user"), "FILE_DIALOG_FAILED"},
		{"source missing", "windows", filepath.Join(dir, "missing.png"), nil, "INVALID_COVER"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := app.chooseCover(ctx, created.ID, tc.platform, func() (string, error) {
				return tc.source, tc.pickerError
			})
			var appIssue appError
			var inputIssue library.InputError
			switch {
			case tc.want == "":
				if err != nil || result != nil {
					t.Fatalf("cancel = %+v, %v", result, err)
				}
			case errors.As(err, &appIssue) && appIssue.Code == tc.want:
			case errors.As(err, &inputIssue) && inputIssue.Code == tc.want:
			default:
				t.Fatalf("file failure = %v, want %s", err, tc.want)
			}
			if current, err := app.GetWork(ctx, created.ID); err != nil || !reflect.DeepEqual(current, *saved) {
				t.Fatalf("existing cover changed: %+v, %v", current, err)
			}
		})
	}
}
