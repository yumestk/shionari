package backup

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

//go:embed testdata/phase6b-v7.zip
var phase6BV7ZIP []byte

func legacyBackup(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "phase6b-v7.zip")
	if err := os.WriteFile(path, phase6BV7ZIP, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRealPhase6BV7BackupMigration(t *testing.T) {
	f := newFixture(t)
	old := legacyBackup(t)
	ctx := t.Context()
	original, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	oldManifest, err := inspectZIP(ctx, old, "")
	if err != nil || oldManifest.SchemaVersion != 7 {
		t.Fatal(oldManifest, err)
	}
	store := f.s
	injected := errors.New("staging migration failure")
	store.fault = func(point string) error {
		if point == "migrate-stage" {
			return injected
		}
		return nil
	}
	if _, err := store.Preview(ctx, old); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	if active, err := ActiveDirectory(ctx, f.s.Root); err != nil || active != f.s.Root || title(t, active) != "灯台へ" {
		t.Fatal(active, err)
	}
	stage, err := f.s.Preview(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.Close()
	if stage.Manifest.SchemaVersion != storage.SchemaVersion() || stage.Manifest.Files[0].SHA256 == oldManifest.Files[0].SHA256 {
		t.Fatal(stage.Manifest)
	}
	if after, err := os.ReadFile(old); err != nil || !bytes.Equal(original, after) {
		t.Fatal("source archive changed", err)
	}
	if _, err := f.s.Restore(ctx, f.db, stage); err != nil {
		t.Fatal(err)
	}
	active, err := ActiveDirectory(ctx, f.s.Root)
	if err != nil || active == f.s.Root {
		t.Fatal(active, err)
	}
	db, err := storage.Open(ctx, filepath.Join(active, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, active)
	w, err := lib.Get(ctx, "1")
	if err != nil || w.Title != "海岸 v7" || w.LaunchPath == nil || !w.Favorite || w.Progress != "completed" ||
		w.VNDB == nil || w.VNDB.ID != "v7" || w.PersonalRating != nil || w.CompletedDate != nil || w.HistoricalMs != nil {
		t.Fatal(w, err)
	}
	h, err := lib.PlayHistory(ctx, w.ID)
	if err != nil || h.TotalMs != 3600000 || len(h.Manual) > 0 {
		t.Fatal(h, err)
	}
	appearance, err := storage.ReadAppearance(ctx, db)
	if err != nil || appearance.Blur != 75 || appearance.Brightness != 55 || appearance.Motion != "off" {
		t.Fatal(appearance, err)
	}
}

func TestV8BackupRoundTripsAllPersonalData(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	lib := library.New(f.db, f.s.Active)
	before, err := lib.SavePersonal(ctx, "1", library.PersonalInput{Rating: new(0), CompletedDate: new("2024-02"), HistoricalMinutes: new(int64(2400))})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	if err := lib.SaveManualPlay(ctx, "1", "", library.ManualPlayInput{Date: "2026-12-11", Minutes: 180}, now); err != nil {
		t.Fatal(err)
	}
	h, err := lib.PlayHistory(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	p, err := lib.Profile(ctx, 2026, time.UTC, now)
	if err != nil {
		t.Fatal(err)
	}
	create(t, f, false)
	modify(t, f)
	stage := preview(t, f)
	if _, err := f.s.Restore(ctx, f.db, stage); err != nil {
		t.Fatal(err)
	}
	active, err := ActiveDirectory(ctx, f.s.Root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(ctx, filepath.Join(active, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib = library.New(db, active)
	w, err := lib.Get(ctx, "1")
	if err != nil || w.PersonalRating == nil || *w.PersonalRating != *before.PersonalRating ||
		w.CompletedDate == nil || *w.CompletedDate != *before.CompletedDate || w.HistoricalMs == nil || *w.HistoricalMs != *before.HistoricalMs {
		t.Fatal(w, err)
	}
	restored, err := lib.PlayHistory(ctx, "1")
	if err != nil || !reflect.DeepEqual(h, restored) {
		t.Fatal(restored, err)
	}
	profile, err := lib.Profile(ctx, 2026, time.UTC, now)
	if err != nil || !reflect.DeepEqual(p, profile) {
		t.Fatal(profile, err)
	}
}
