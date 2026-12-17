package library_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestManagedCoverLifecycleAndRollback(t *testing.T) {
	ctx := context.Background()
	data, sources := t.TempDir(), t.TempDir()
	dbPath := filepath.Join(data, "shionari.sqlite")
	db, err := storage.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if db != nil {
			db.Close()
		}
	})
	catalog := library.New(db, data)
	work, err := catalog.Create(ctx, library.WorkInput{Title: "潮鳴り"})
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(sources, "表紙.png")
	second := filepath.Join(sources, "次の表紙.jpg")
	firstBytes := writePNG(t, original, 16, color.RGBA{R: 200, A: 255})
	secondBytes := writePNG(t, second, 16, color.RGBA{B: 200, A: 255})
	fake := filepath.Join(sources, "invalid.png")
	if err := os.WriteFile(fake, []byte("not an image"), 0600); err != nil {
		t.Fatal(err)
	}
	truncated := filepath.Join(sources, "truncated.png")
	if err := os.WriteFile(truncated, firstBytes[:40], 0600); err != nil {
		t.Fatal(err)
	}
	wide := filepath.Join(sources, "wide.png")
	writePNG(t, wide, 4097, color.Black)
	heavy := filepath.Join(sources, "heavy.png")
	if err := os.WriteFile(heavy, []byte("sparse"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(heavy, (10<<20)+1); err != nil {
		t.Fatal(err)
	}

	saved, err := catalog.SetCover(ctx, work.ID, original)
	if err != nil || saved.CoverRef == nil || !strings.HasSuffix(*saved.CoverRef, ".png") {
		t.Fatalf("add cover: %+v, %v", saved, err)
	}
	first := *saved.CoverRef
	assertServed(t, catalog, "/"+first, http.StatusOK, firstBytes)
	assertServed(t, catalog, "/covers/../shionari.sqlite", http.StatusNotFound, nil)
	assertServed(t, catalog, "/covers/shionari.sqlite", http.StatusNotFound, nil)
	for _, source := range []string{fake, truncated, wide, heavy, filepath.Join(sources, "missing.png")} {
		if _, err := catalog.SetCover(ctx, work.ID, source); err == nil {
			t.Fatalf("accepted invalid cover %q", source)
		} else {
			var issue library.InputError
			if !errors.As(err, &issue) || issue.Code != "INVALID_COVER" {
				t.Fatalf("wrong image error: %v", err)
			}
		}
	}
	coverDir := filepath.Join(data, "covers")
	if err := os.Rename(coverDir, coverDir+".hold"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(coverDir, []byte("test obstacle"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.SetCover(ctx, work.ID, second); err == nil {
		t.Fatal("accepted unwritable cover directory")
	}
	if err := os.Remove(coverDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(coverDir+".hold", coverDir); err != nil {
		t.Fatal(err)
	}

	// This deferred foreign key allows the SQLite UPDATE to succeed and fails COMMIT.
	if _, err := db.Exec(`
		CREATE TABLE failed_cover_commit (id INTEGER REFERENCES ` + tablePrefix + `works(id) DEFERRABLE INITIALLY DEFERRED);
		CREATE TRIGGER fail_cover_commit AFTER UPDATE OF cover_ref ON ` + tablePrefix + `works
		BEGIN INSERT INTO failed_cover_commit VALUES (-1); END;
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.SetCover(ctx, work.ID, second); err == nil {
		t.Fatal("expected cover commit failure")
	}
	if current, err := catalog.Get(ctx, work.ID); err != nil || !reflect.DeepEqual(current, saved) {
		t.Fatalf("failed cover changed record: %+v, %v", current, err)
	}
	assertServed(t, catalog, "/"+first, http.StatusOK, firstBytes)
	if entries, err := os.ReadDir(coverDir); err != nil || len(entries) != 1 {
		t.Fatalf("failed cover left managed files: %v, %v", entries, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_cover_commit; DROP TABLE failed_cover_commit"); err != nil {
		t.Fatal(err)
	}

	replaced, err := catalog.SetCover(ctx, work.ID, second)
	if err != nil || replaced.CoverRef == nil || *replaced.CoverRef == first ||
		!strings.HasSuffix(*replaced.CoverRef, ".png") {
		t.Fatalf("replace cover: %+v, %v", replaced, err)
	}
	if _, err := os.Stat(filepath.Join(data, first)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old managed copy still present: %v", err)
	}
	ref := *replaced.CoverRef
	managed := filepath.Join(data, ref)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	catalog = library.New(db, data)
	if err := os.Rename(second, second+".moved"); err != nil {
		t.Fatal(err)
	}
	orphan := managed + ".tmp"
	if err := os.WriteFile(orphan, []byte("incomplete copy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := catalog.CleanCovers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged orphan still present: %v", err)
	}
	if current, err := catalog.Get(ctx, work.ID); err != nil || !reflect.DeepEqual(current, replaced) {
		t.Fatalf("reopened cover: %+v, %v", current, err)
	}
	assertServed(t, catalog, "/"+ref, http.StatusOK, secondBytes)
	assertServed(t, catalog, "/"+first, http.StatusNotFound, nil)
	if err := os.WriteFile(managed, firstBytes, 0600); err != nil {
		t.Fatal(err)
	}
	assertServed(t, catalog, "/"+ref, http.StatusNotFound, nil)
	if err := os.Remove(managed); err != nil {
		t.Fatal(err)
	}
	assertServed(t, catalog, "/"+ref, http.StatusNotFound, nil)
	removed, err := catalog.RemoveCover(ctx, work.ID)
	if err != nil || removed.CoverRef != nil || removed.ID != work.ID {
		t.Fatalf("remove missing cover: %+v, %v", removed, err)
	}
	again, err := catalog.SetCover(ctx, work.ID, original)
	if err != nil || again.CoverRef == nil {
		t.Fatalf("add again: %+v, %v", again, err)
	}
	if err := catalog.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, *again.CoverRef)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("managed copy survived deletion: %v", err)
	}
	for source, want := range map[string][]byte{original: firstBytes, second + ".moved": secondBytes} {
		if got, err := os.ReadFile(source); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("original %q changed: %v", source, err)
		}
	}
}

func assertServed(t *testing.T, catalog *library.Library, path string, status int, data []byte) {
	t.Helper()
	response := httptest.NewRecorder()
	catalog.ServeCover(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != status {
		t.Fatalf("GET %s: %d; want %d", path, response.Code, status)
	}
	if status == http.StatusOK && (!bytes.Equal(response.Body.Bytes(), data) ||
		response.Header().Get("Content-Type") != "image/png" || response.Header().Get("Cache-Control") != "no-store") {
		t.Fatalf("wrong cover response: %v", response.Header())
	}
}

func writePNG(t *testing.T, path string, width int, tint color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, 8))
	img.Set(0, 0, tint)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
