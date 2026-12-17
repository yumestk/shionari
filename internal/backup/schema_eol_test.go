package backup

import (
	"crypto/sha256"
	"embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/library"
)

//go:embed testdata/v?-*.zip
var historicalZIPs embed.FS

func TestHistoricalSchemaLineEndings(t *testing.T) {
	for _, version := range []string{"v7", "v8"} {
		for _, eol := range []string{"lf", "crlf"} {
			t.Run(version+"-"+eol, func(t *testing.T) {
				name := version + "-" + eol + ".zip"
				data, err := historicalZIPs.ReadFile("testdata/" + name)
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(t.TempDir(), name)
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				t.Run("import", func(t *testing.T) {
					restored, _ := restoreAndRestart(t, newFixture(t), path)
					checkHistory(t, restored, version)
				})

				openHistory := func(t *testing.T) fixture {
					t.Helper()
					root := t.TempDir()
					if _, err := inspectZIP(t.Context(), path, root); err != nil {
						t.Fatal(err)
					}
					old := restart(t, Store{Root: root, Version: "0.1.0-dev"})
					checkHistory(t, old, version)
					requireUnchanged(t, filepath.Join(root, DatabaseName))
					return old
				}

				t.Run("create", func(t *testing.T) {
					old, local := openHistory(t), newFixture(t)
					old.zip = local.zip
					create(t, old, false)
					restored, _ := restoreAndRestart(t, local, old.zip)
					checkHistory(t, restored, version)
				})

				t.Run("rollback", func(t *testing.T) {
					old, local := openHistory(t), newFixture(t)
					create(t, local, false)
					replaced, rollback := restoreAndRestart(t, old, local.zip)
					if got := title(t, replaced.s.Active); got != "灯台へ" {
						t.Fatal(got)
					}
					recovered, _ := restoreAndRestart(t, replaced, rollback)
					checkHistory(t, recovered, version)
				})
			})
		}
	}
}

func requireUnchanged(t *testing.T, path string) {
	t.Helper()
	digest := func() [32]byte {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(data)
	}
	before := digest()
	t.Cleanup(func() {
		if digest() != before {
			t.Errorf("%s changed", path)
		}
	})
}

func restart(t *testing.T, s Store) fixture {
	t.Helper()
	active, err := ActiveDirectory(t.Context(), s.Root)
	if err != nil {
		t.Fatal(err)
	}
	s.Active = active
	lease, err := OpenLease(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	db, err := s.OpenLibrary(t.Context(), lease)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return fixture{s: s, db: db}
}

func restoreAndRestart(t *testing.T, f fixture, path string) (fixture, string) {
	t.Helper()
	requireUnchanged(t, path)
	f.zip = path
	stage := preview(t, f)
	result, err := f.s.Restore(t.Context(), f.db, stage)
	if err != nil || result.Warning != "" || result.RollbackPath == "" {
		t.Fatalf("restore = %+v, %v", result, err)
	}
	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}
	next := restart(t, f.s)
	if next.s.Active == f.s.Active {
		t.Fatal("active directory did not change")
	}
	return next, result.RollbackPath
}

func checkHistory(t *testing.T, f fixture, version string) {
	t.Helper()
	lib := library.New(f.db, f.s.Active)
	w, err := lib.Get(t.Context(), "1")
	if err != nil || w.Title != "海岸 v7" || !w.Favorite || w.CoverRef == nil || w.BackgroundRef == nil {
		t.Fatal(w, err)
	}
	h, err := lib.PlayHistory(t.Context(), "1")
	if err != nil || h.SettledMs != 3600000 {
		t.Fatal(h, err)
	}
	other, err := lib.PlayHistory(t.Context(), "2")
	if err != nil {
		t.Fatal(err)
	}
	if version == "v7" {
		if w.PersonalRating != nil || w.CompletedDate != nil || h.TotalMs != 3600000 || other.TotalMs != 0 {
			t.Fatal(w, h, other)
		}
	} else if w.PersonalRating == nil || *w.PersonalRating != 0 || w.CompletedDate == nil || *w.CompletedDate != "2024-02" ||
		h.TotalMs != 9000000 || other.ManualMs != 9000000 || len(other.Manual) != 1 || other.Manual[0].Date != "2026-07-07" {
		t.Fatal(w, h, other)
	}
}
