package library_test

import (
	"errors"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

func TestPlayTotalMatchesHistory(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	w, err := lib.Create(ctx, library.WorkInput{Title: "潮鸣"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := lib.Create(ctx, library.WorkInput{Title: "夏日"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int64) {
		t.Helper()
		history, err := lib.PlayHistory(ctx, w.ID)
		if err != nil {
			t.Fatal(err)
		}
		totals, err := lib.PlayTotals(ctx)
		if err != nil || len(totals) != 2 || totals[w.ID] != want || totals[other.ID] != 90000 {
			t.Fatal(totals, err)
		}
		got, err := lib.PlayTotal(ctx, w.ID)
		if err != nil || got != want || got != history.TotalMs {
			t.Fatalf("total=%d history=%d expected=%d err=%v", got, history.TotalMs, want, err)
		}
	}
	seedProfileSession(t, db, other.ID, "other", library.PlayJobEmpty, now, profileSpan{now, 90_000})
	check(0)
	seedProfileSession(t, db, w.ID, "running", "", now, profileSpan{now, 50_000})
	seedProfileSession(t, db, w.ID, "empty", library.PlayInterrupted, now)
	check(0)
	seedProfileSession(t, db, w.ID, "closed", library.PlayJobEmpty, now, profileSpan{now, 1500}, profileSpan{now, 2500})
	seedProfileSession(t, db, w.ID, "partial", library.PlayInterrupted, now, profileSpan{now, 235})
	check(4235)
	for _, minutes := range []int64{3, 7} {
		if err := lib.SaveManualPlay(ctx, w.ID, "", library.ManualPlayInput{Date: "2026-09-01", Minutes: minutes}, now); err != nil {
			t.Fatal(err)
		}
	}
	check(604235)
	if _, err := lib.SavePersonal(ctx, w.ID, library.PersonalInput{HistoricalMinutes: new(int64(20))}); err != nil {
		t.Fatal(err)
	}
	check(1804235)
	if _, err := lib.PlayTotal(ctx, "01"); !errors.Is(err, library.ErrWorkNotFound) {
		t.Fatalf("invalid ID: %v", err)
	}
}

func TestPlayTotalExactIntegerLimit(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	w, err := lib.Create(ctx, library.WorkInput{Title: "Long history"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(0, 0)
	seedProfileSession(t, db, w.ID, "max", library.PlayJobEmpty, now, profileSpan{now, library.MaxPlayTotalMS})
	if total, err := lib.PlayTotal(ctx, w.ID); err != nil || total != library.MaxPlayTotalMS {
		t.Fatal(total, err)
	}
	if _, err := lib.SavePersonal(ctx, w.ID, library.PersonalInput{HistoricalMinutes: new(int64(1))}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.PlayTotal(ctx, w.ID); err == nil {
		t.Fatal("inexact WebView total accepted")
	}
}
