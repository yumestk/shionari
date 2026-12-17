package library_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestManagedBackgroundLifecycle(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, dir)
	work, err := lib.Create(ctx, library.WorkInput{Title: "夜明け"})
	if err != nil {
		t.Fatal(err)
	}

	makeSource := func(name string, pixel uint8) (string, []byte) {
		t.Helper()
		source := filepath.Join(dir, name)
		img := image.NewNRGBA(image.Rect(0, 0, 16, 9))
		img.Set(0, 0, color.NRGBA{R: pixel, A: 255})
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return source, data.Bytes()
	}
	original, imageA := makeSource("原画.png", 127)
	other, imageB := makeSource("别の画.png", 255)
	check := func(ref string, status int, want []byte) {
		t.Helper()
		out := httptest.NewRecorder()
		lib.ServeCover(out, httptest.NewRequest(http.MethodGet, "/"+ref, nil))
		if out.Code != status || (want != nil && !bytes.Equal(out.Body.Bytes(), want)) {
			t.Fatalf("GET %s = %d, want %d", ref, out.Code, status)
		}
	}
	first, err := lib.SetBackground(ctx, work.ID, original)
	if err != nil || first.BackgroundRef == nil || first.CoverRef != nil {
		t.Fatalf("new background: %+v %v", first, err)
	}
	check(*first.BackgroundRef, 200, imageA)
	if err := lib.CleanCovers(ctx); err != nil {
		t.Fatal(err)
	}
	check(*first.BackgroundRef, 200, imageA)
	if _, err := lib.SetBackground(ctx, work.ID, filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("accepted missing source")
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_backdrop BEFORE UPDATE OF background_ref ON ` + tablePrefix + `works
		BEGIN SELECT RAISE(ABORT,'reject background write'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetBackground(ctx, work.ID, other); err == nil {
		t.Fatal("accepted failed replacement")
	}
	after, err := lib.Get(ctx, work.ID)
	if err != nil || after.BackgroundRef == nil || *after.BackgroundRef != *first.BackgroundRef {
		t.Fatalf("lost prior background: %+v %v", after, err)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "covers")); err != nil || len(entries) != 1 {
		t.Fatalf("failed replacement leaked image: %v %v", entries, err)
	}
	if _, err := db.Exec("DROP TRIGGER reject_backdrop"); err != nil {
		t.Fatal(err)
	}
	second, err := lib.SetBackground(ctx, work.ID, other)
	if err != nil || second.BackgroundRef == nil || *first.BackgroundRef == *second.BackgroundRef {
		t.Fatalf("replacement: %+v %v", second, err)
	}
	if _, err := os.Stat(filepath.Join(dir, *first.BackgroundRef)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("old file not pruned", err)
	}
	check(*second.BackgroundRef, 200, imageB)
	if err := os.WriteFile(filepath.Join(dir, *second.BackgroundRef), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	check(*second.BackgroundRef, 404, nil)
	removed, err := lib.RemoveBackground(ctx, work.ID)
	if err != nil || removed.BackgroundRef != nil {
		t.Fatalf("remove: %+v %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, *second.BackgroundRef)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("remove leaked file", err)
	}
	third, err := lib.SetBackground(ctx, work.ID, other)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, *third.BackgroundRef)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("delete leaked file", err)
	}
	if data, err := os.ReadFile(original); err != nil || !bytes.Equal(data, imageA) {
		t.Fatal("changed original image", err)
	}
	if data, err := os.ReadFile(other); err != nil || !bytes.Equal(data, imageB) {
		t.Fatal("changed replacement source", err)
	}
}
