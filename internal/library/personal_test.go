package library_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestPersonalArchivePersistenceAndValidation(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "archive.sqlite")
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, filepath.Dir(path))
	work, err := lib.Create(ctx, library.WorkInput{Title: "潮鳴り"})
	if err != nil {
		t.Fatal(err)
	}
	changes := 0
	lib.SetPlaySettlementListener(func() { changes++ })
	assertInvalid := func(err error) {
		t.Helper()
		var invalid library.InputError
		if !errors.As(err, &invalid) {
			t.Fatalf("expected input error: %v", err)
		}
	}
	for _, in := range []library.PersonalInput{
		{Rating: new(-1)}, {Rating: new(101)}, {CompletedDate: new("0000")}, {CompletedDate: new("2025-02-29")},
		{CompletedDate: new("2025-13")}, {CompletedDate: new("2024-2-29")}, {HistoricalMinutes: new(int64(60_000_001))},
	} {
		_, err := lib.SavePersonal(ctx, work.ID, in)
		assertInvalid(err)
	}
	if changes != 0 {
		t.Fatal("published invalid change")
	}
	for i, date := range []string{"2025", "2025-08", "2024-02-29"} {
		rating := []int{0, 100, 83}[i]
		got, err := lib.SavePersonal(ctx, work.ID, library.PersonalInput{Rating: &rating, CompletedDate: &date, HistoricalMinutes: new(int64(2400 + i))})
		if err != nil || *got.PersonalRating != rating || *got.CompletedDate != date || got.LaunchPath != nil {
			t.Fatal(got, err)
		}
	}
	work, err = lib.Update(ctx, work.ID, library.WorkInput{Title: work.Title, Progress: "completed"})
	if err != nil || *work.CompletedDate != "2024-02-29" {
		t.Fatal(work, err)
	}
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, in := range []library.ManualPlayInput{{Date: "2026-01-03", Minutes: 20}, {Date: "2026-01-01", Minutes: 0}, {Date: "2026-01-01", Minutes: 1441}} {
		assertInvalid(lib.SaveManualPlay(ctx, work.ID, "", in, now))
	}
	if err := lib.SaveManualPlay(ctx, work.ID, "", library.ManualPlayInput{Date: "2026-01-01", Minutes: 1440}, now); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib = library.New(db, filepath.Dir(path))
	loaded, err := lib.Get(ctx, work.ID)
	if err != nil || *loaded.PersonalRating != 83 || *loaded.CompletedDate != "2024-02-29" || *loaded.LastManualDate != "2026-01-01" {
		t.Fatal(loaded, err)
	}
	h, err := lib.PlayHistory(ctx, work.ID)
	if err != nil || len(h.Manual) != 1 || h.HistoricalMs == nil || *h.HistoricalMs != 2402*60_000 || h.ManualMs != 86_400_000 {
		t.Fatal(h, err)
	}
	cleared, err := lib.SavePersonal(ctx, work.ID, library.PersonalInput{})
	if err != nil || cleared.PersonalRating != nil || cleared.CompletedDate != nil || cleared.HistoricalMs != nil || cleared.Progress != "completed" {
		t.Fatal(cleared, err)
	}
	if err := lib.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.QueryRow("SELECT count(*) FROM " + tablePrefix + "manual_play_records").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal(remaining, err)
	}
	if got, err := lib.PlayHistory(ctx, work.ID); err != nil || got.TotalMs != 0 || len(got.Manual) != 0 {
		t.Fatal(got, err)
	}
}

func TestMixedPersonalArchiveTotalsAndCalendar(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	w, err := lib.Create(ctx, library.WorkInput{Title: "未安装"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SavePersonal(ctx, w.ID, library.PersonalInput{HistoricalMinutes: new(int64(40 * 60))}); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2025, 12, 31, 23, 30, 0, 0, time.UTC)
	seedProfileSession(t, db, w.ID, "auto", library.PlayJobEmpty, start.Add(2*time.Hour), profileSpan{start, 7200000})
	for _, in := range []library.ManualPlayInput{{Date: "2026-01-01", Minutes: 120}, {Date: "2026-01-01", Minutes: 60}} {
		if err := lib.SaveManualPlay(ctx, w.ID, "", in, now); err != nil {
			t.Fatal(err)
		}
	}
	read := func(year int, zone *time.Location) library.Profile {
		t.Helper()
		got, err := lib.Profile(ctx, year, zone, now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	p := read(2026, time.UTC)
	if p.TotalMs != 45*3600000 || p.SettledMs != 2*3600000 || p.ManualMs != 3*3600000 || p.ActiveDays != 1 ||
		len(p.Days) != 1 || p.Days[0].CreditedMs != 16200000 || p.Days[0].Works[0].ManualMs != 10800000 ||
		len(p.Recent) != 3 || p.Recent[0].SessionID != "auto" || p.Recent[1].SessionID != "2" || p.Recent[1].ConfirmedAtUtcMs != nil {
		t.Fatalf("%+v", p)
	}
	previous := read(2025, time.UTC)
	if len(previous.Days) != 1 || previous.Days[0].CreditedMs != 1800000 {
		t.Fatal(previous)
	}
	west, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	p = read(2026, west)
	if p.ActiveDays != 1 || p.Days[0].Date != "2026-01-01" || p.Days[0].CreditedMs != 10800000 || p.Recent[0].ManualDate != "2026-01-01" {
		t.Fatal(p)
	}
	h, err := lib.PlayHistory(ctx, w.ID)
	if err != nil || h.TotalMs != 162000000 || len(h.Manual) != 2 {
		t.Fatal(h, err)
	}
	if err := lib.SaveManualPlay(ctx, w.ID, h.Manual[0].ID, library.ManualPlayInput{Date: "2026-03-08", Minutes: 15}, now); err != nil {
		t.Fatal(err)
	}
	if got := read(2026, west); got.ActiveDays != 2 || got.Days[1].Date != "2026-03-08" || got.Days[1].ManualMs != 900000 {
		t.Fatal(got)
	}
	other, err := lib.Create(ctx, library.WorkInput{Title: "其他"})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.DeleteManualPlay(ctx, other.ID, h.Manual[0].ID); !errors.Is(err, library.ErrWorkNotFound) {
		t.Fatal(err)
	}
	if err := lib.DeleteManualPlay(ctx, w.ID, h.Manual[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := read(2026, west); got.ActiveDays != 1 || got.ManualMs != 7200000 {
		t.Fatal(got)
	}
	var count int
	err = db.QueryRow("SELECT count(*) FROM " + tablePrefix + "play_sessions").Scan(&count)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
