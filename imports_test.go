package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
	"github.com/yumestk/shionari/internal/vndb"
)

type rewriteHost struct {
	local     *url.URL
	transport http.RoundTripper
}

func (r rewriteHost) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	copy.URL.Scheme = r.local.Scheme
	copy.URL.Host = r.local.Host
	return r.transport.RoundTrip(copy)
}

func phase3EXE(t *testing.T, dir, title string) string {
	t.Helper()
	root := filepath.Join(dir, title)
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "game.exe")
	b := make([]byte, 90)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[60:], 64)
	copy(b[64:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[84:], 2)
	binary.LittleEndian.PutUint16(b[86:], 2)
	binary.LittleEndian.PutUint16(b[88:], 0x20b)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportAndAssociation(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "library.sqlite")
	db, err := storage.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	imageSource := image.NewRGBA(image.Rect(0, 0, 12, 8))
	imageSource.SetRGBA(0, 0, color.RGBA{R: 200, A: 255})
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, imageSource); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("internal/vndb/testdata/detail.json")
	if err != nil {
		t.Fatal(err)
	}
	var imageMode, requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/kana/vn":
			w.Write(fixture)
		case strings.HasPrefix(r.URL.Path, "/cv/"):
			requests.Add(1)
			switch imageMode.Load() {
			case 1:
				w.WriteHeader(502)
			case 2:
				w.Write([]byte("invalid image"))
			case 3:
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(make([]byte, library.MaxCoverBytes+1)))
			default:
				w.Write(imageBytes.Bytes())
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	endpoint, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	app := App{library: library.New(db, dataDir), kana: vndb.New(rewriteHost{endpoint, server.Client().Transport})}
	pathA := phase3EXE(t, dataDir, "海物語")
	pathB := phase3EXE(t, dataDir, "別の版")
	hint, err := app.InspectEXE(ctx, pathA)
	if err != nil || hint.Hints.Query != "海物語" || len(hint.Duplicates) != 0 {
		t.Fatalf("EXE inspection: %+v, %v", hint, err)
	}
	draft, err := app.LookupVNDB(ctx, "v100")
	if err != nil || !draft.HasCover {
		t.Fatalf("draft: %+v, %v", draft, err)
	}
	if works, err := app.ListWorks(ctx); err != nil || len(works) != 0 {
		t.Fatalf("draft wrote works: %+v, %v", works, err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "covers")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("draft created managed files: %v", err)
	}

	a := mustImport(t, &app, library.WorkInput{Title: "海物語", LaunchPath: &pathA}, draft.Ticket, true)
	if a.CoverWarning != "" || a.Work.CoverRef == nil || a.Work.VNDB.ID != "v100" || a.Work.VNDB.Released != "2004-04" {
		t.Fatalf("downloaded cover: %+v", a)
	}
	original := *a.Work.CoverRef
	content, err := os.ReadFile(filepath.Join(dataDir, original))
	if err != nil || !bytes.Equal(content, imageBytes.Bytes()) {
		t.Fatalf("downloaded bytes: %v", err)
	}

	duplicate, err := app.SaveImport(ctx, library.WorkInput{Title: "different title", LaunchPath: &pathA}, draft.Ticket, false, false)
	if err != nil || duplicate.Work != nil || len(duplicate.Duplicates) != 1 || duplicate.Duplicates[0].ID != a.Work.ID {
		t.Fatalf("duplicate: %+v, %v", duplicate, err)
	}
	confirmed, err := app.SaveImport(ctx, library.WorkInput{Title: "confirmed duplicate", LaunchPath: &pathA}, draft.Ticket, false, true)
	if err != nil || confirmed.Work == nil || confirmed.Work.ID == a.Work.ID {
		t.Fatalf("explicit duplicate: %+v, %v", confirmed, err)
	}
	imageMode.Store(1)
	b := mustImport(t, &app, library.WorkInput{Title: "別の版", LaunchPath: &pathB, Progress: "completed", Favorite: true}, draft.Ticket, true)
	if b.CoverWarning == "" || b.Work.CoverRef != nil || b.Work.ID == a.Work.ID || b.Work.VNDB.ID != "v100" {
		t.Fatalf("partial success: %+v", b)
	}
	for _, mode := range []int32{2, 3} {
		imageMode.Store(mode)
		out := mustImport(t, &app, library.WorkInput{Title: "no local EXE"}, draft.Ticket, true)
		if out.CoverWarning == "" || out.Work.CoverRef != nil || out.Work.LaunchPath != nil {
			t.Fatalf("invalid/oversized cover accepted: %+v", out)
		}
	}
	manual := mustImport(t, &app, library.WorkInput{Title: "手动档案", Synopsis: "自写简介", Progress: "on_hold", Favorite: true}, "", false)
	if manual.Work.VNDB != nil || manual.Work.CoverRef != nil {
		t.Fatalf("manual work %+v", manual)
	}
	imageMode.Store(0)
	before := requests.Load()
	linked, err := app.LinkVNDB(ctx, manual.Work.ID, draft.Ticket, false, false, false)
	if err != nil || linked.Work == nil || linked.Work.VNDB == nil || linked.Work.ID != manual.Work.ID ||
		linked.Work.Progress != "on_hold" || !linked.Work.Favorite || linked.Work.Title != "手动档案" ||
		linked.Work.Synopsis != "自写简介" || requests.Load() != before {
		t.Fatalf("association changed local fields: %+v, %v", linked, err)
	}
	if _, err := db.Exec(`
		CREATE TABLE fail_vndb_cover (id INTEGER REFERENCES ` + storage.TablePrefix + `works(id) DEFERRABLE INITIALLY DEFERRED);
		CREATE TRIGGER fail_vndb_cover_commit AFTER UPDATE OF cover_ref ON ` + storage.TablePrefix + `works
		BEGIN INSERT INTO fail_vndb_cover VALUES (-1); END
	`); err != nil {
		t.Fatal(err)
	}
	replaced, err := app.LinkVNDB(ctx, a.Work.ID, draft.Ticket, false, true, true)
	if err != nil || replaced.CoverWarning == "" || *replaced.Work.CoverRef != original || replaced.Work.LaunchPath == nil ||
		*replaced.Work.LaunchPath != pathA || replaced.Work.Synopsis != draft.Synopsis {
		t.Fatalf("cover commit failed: %+v, %v", replaced, err)
	}
	if files, err := os.ReadDir(filepath.Join(dataDir, "covers")); err != nil || len(files) != 1 {
		t.Fatalf("cover commit left files: %v, %v", files, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_vndb_cover_commit; DROP TABLE fail_vndb_cover"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	reload := library.New(reopened, dataDir)
	persisted, err := reload.Get(ctx, a.Work.ID)
	if err != nil || persisted.VNDB == nil || persisted.VNDB.ID != "v100" || persisted.CoverRef == nil ||
		*persisted.CoverRef != original || persisted.Synopsis != draft.Synopsis || persisted.VNDB.Developers[0] != "Synthetic Studio" {
		t.Fatalf("readback after restart: %+v, %v", persisted, err)
	}
}

func mustImport(t *testing.T, app *App, input library.WorkInput, ticket string, cover bool) ImportResult {
	t.Helper()
	result, err := app.SaveImport(context.Background(), input, ticket, cover, false)
	if err != nil || result.Work == nil {
		t.Fatalf("import: %+v, %v", result, err)
	}
	return result
}
