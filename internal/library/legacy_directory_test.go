package library_test

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/library"
)

func TestHistoricalDirectoryAcrossRestart(t *testing.T) {
	const fixtures = "../../docs/qa/release-integration-02/evidence/fixtures"
	for _, tc := range []struct {
		version string
		archive string
	}{
		{"v7", "phase6b-v7-directory.zip"},
		{"v8", "phase6b1-v8-directory.zip"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			source, err := zip.OpenReader(filepath.Join(fixtures, tc.archive))
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			root := t.TempDir()
			if err := os.CopyFS(root, source); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, tc.version+"-original")
			for _, phase := range []string{"first open", "reopen"} {
				t.Log(phase)
				checkHistoricalDirectory(t, dir, tc.version)
			}
		})
	}
}

func checkHistoricalDirectory(t *testing.T, dir, version string) {
	ctx := t.Context()
	lease, err := backup.OpenLease(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	store := backup.Store{Root: dir, Active: dir, Version: "phase7-test"}
	db, err := store.OpenLibrary(ctx, lease)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, dir)
	if err := lib.CleanCovers(ctx); err != nil {
		t.Fatal(err)
	}
	work, err := lib.Get(ctx, "1")
	if err != nil || work.Title != "海岸 v7" || work.CoverRef == nil || work.BackgroundRef == nil {
		t.Fatalf("work 1 = %+v, %v", work, err)
	}
	checkImage := func(ref, digest string) {
		t.Helper()
		response := httptest.NewRecorder()
		lib.ServeCover(response, httptest.NewRequest(http.MethodGet, "/"+ref, nil))
		got := fmt.Sprintf("%x", sha256.Sum256(response.Body.Bytes()))
		if response.Code != http.StatusOK || got != digest {
			t.Fatalf("GET %s = %d, SHA-256 %s, want 200 and %s", ref, response.Code, got, digest)
		}
	}
	checkImage(*work.CoverRef, "a32203fca0020e0cc59ec5206bf771d8953323dc7933ac6ac413ef0eb3990d1f")
	checkImage(*work.BackgroundRef, "9e57fc0af81ad71abbff04e34145b1615fd886833ee692dd03e66a50c624fc93")

	other, err := lib.Get(ctx, "2")
	if err != nil || other.Title != "無設定 v7" || other.PersonalRating != nil || other.CompletedDate != nil || other.HistoricalMs != nil {
		t.Fatalf("work 2 = %+v, %v", other, err)
	}
	first, err := lib.PlayHistory(ctx, "1")
	if err != nil || first.SettledMs != 3_600_000 {
		t.Fatalf("automatic history = %+v, %v", first, err)
	}
	second, err := lib.PlayHistory(ctx, "2")
	if err != nil {
		t.Fatal(err)
	}
	if version == "v7" {
		if work.PersonalRating != nil || work.CompletedDate != nil || work.HistoricalMs != nil ||
			first.TotalMs != 3_600_000 || second.TotalMs != 0 || len(second.Manual) != 0 {
			t.Fatalf("unexpected personal data after migration: %+v, %+v, %+v", work, first, second)
		}
		return
	}
	if work.PersonalRating == nil || *work.PersonalRating != 0 || work.CompletedDate == nil || *work.CompletedDate != "2024-02" ||
		work.HistoricalMs == nil || *work.HistoricalMs != 5_400_000 || first.TotalMs != 9_000_000 {
		t.Fatalf("personal data changed: %+v, %+v", work, first)
	}
	if len(second.Manual) != 1 || second.Manual[0].Date != "2026-07-07" || second.Manual[0].CreditedMs != 9_000_000 {
		t.Fatalf("manual history changed: %+v", second)
	}
}
