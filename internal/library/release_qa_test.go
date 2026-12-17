package library_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestConcurrentCatalogWritesAcrossConnections(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "library.sqlite")
	open := func() *library.Library {
		t.Helper()
		db, err := storage.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return library.New(db, root)
	}
	a, b := open(), open()
	base := library.WorkInput{Title: "海边・灯台 Lighthouse", Progress: "unplayed"}
	first, err := a.Create(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Create(ctx, base)
	if err != nil || first.ID == second.ID {
		t.Fatal(second, err)
	}
	concurrent := func(left, right func() error) {
		t.Helper()
		start := make(chan struct{})
		results := make(chan error, 2)
		var jobs sync.WaitGroup
		for _, job := range []func() error{left, right} {
			jobs.Go(func() { <-start; results <- job() })
		}
		close(start)
		jobs.Wait()
		for range 2 {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}
	}
	update := func(lib *library.Library, id string, input library.WorkInput) func() error {
		return func() error { _, err := lib.Update(ctx, id, input); return err }
	}
	left := library.WorkInput{Title: "甲", Progress: "playing", LaunchPath: new(`C:\QA\Alpha.exe`)}
	right := library.WorkInput{Title: "乙", Progress: "completed", LaunchPath: new(`C:\QA\Beta.exe`)}
	concurrent(update(a, first.ID, left), update(b, second.ID, right))
	assertWork := func(lib *library.Library, id string, options ...library.WorkInput) {
		t.Helper()
		w, err := lib.Get(ctx, id)
		for _, want := range options {
			if err == nil && w.Title == want.Title && w.Progress == want.Progress && reflect.DeepEqual(w.LaunchPath, want.LaunchPath) {
				return
			}
		}
		t.Fatalf("unexpected catalog state for work %s: %q/%s, error %v", id, w.Title, w.Progress, err)
	}
	assertWork(b, first.ID, left)
	assertWork(a, second.ID, right)
	// Two full edits can each commit. The stored record must match one complete edit.
	concurrent(update(a, first.ID, left), update(b, first.ID, right))
	assertWork(a, first.ID, left, right)
	if err := b.Delete(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := update(a, first.ID, left)(); !errors.Is(err, library.ErrWorkNotFound) {
		t.Fatalf("stale editor update after delete: %v", err)
	}
	reads, err := b.List(ctx)
	if err != nil || len(reads) != 1 || reads[0].ID != second.ID {
		t.Fatal("deleted work returned or unrelated work missing", err)
	}
}

func TestProfileReconciliationAgainstFixedCivilDayTotals(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	a, err := lib.Create(ctx, library.WorkInput{Title: "空・Sky", Progress: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := lib.Create(ctx, library.WorkInput{Title: "灯台"})
	if err != nil {
		t.Fatal(err)
	}
	for id, data := range map[string]library.PersonalInput{
		a.ID: {Rating: new(0), CompletedDate: new("2024-02"), HistoricalMinutes: new(int64(60))},
		b.ID: {CompletedDate: new("2024-02-29")},
	} {
		got, err := lib.SavePersonal(ctx, id, data)
		if err != nil || !reflect.DeepEqual(got.PersonalRating, data.Rating) || !reflect.DeepEqual(got.CompletedDate, data.CompletedDate) {
			t.Fatal(got, err)
		}
	}
	instant := func(value string) time.Time {
		t.Helper()
		at, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	now := instant("2025-04-01T00:00:00Z")
	const minute = int64(time.Minute / time.Millisecond)
	for _, span := range []struct {
		id, work, utc string
		minutes       int64
	}{
		{"year-end", a.ID, "2025-01-01T04:59:00Z", 2},
		{"spring", a.ID, "2025-03-09T06:58:00Z", 4},
		{"leap", b.ID, "2024-02-29T12:00:00Z", 6},
	} {
		at := instant(span.utc)
		seedProfileSession(t, db, span.work, span.id, library.PlayJobEmpty, at.Add(time.Duration(span.minutes)*time.Minute), profileSpan{at, span.minutes * minute})
	}
	at := instant("2025-03-15T00:00:00Z")
	seedProfileSession(t, db, b.ID, "open-unsettled", "", at.Add(time.Minute), profileSpan{at, minute})
	save := func(work, record, date string, minutes int64) {
		t.Helper()
		if err := lib.SaveManualPlay(ctx, work, record, library.ManualPlayInput{Date: date, Minutes: minutes}, now); err != nil {
			t.Fatal(err)
		}
	}
	save(a.ID, "", "2025-01-01", 4)
	save(a.ID, "", "2025-01-01", 7)
	save(b.ID, "", "2025-01-01", 3)
	save(b.ID, "", "2024-02-29", 12)

	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	type credit struct {
		work          string
		total, manual int64
	}
	check := func(year int, zone *time.Location, counts [2]int, totals [3]int64, days map[string][]credit, recent []string) {
		t.Helper()
		p, err := lib.Profile(ctx, year, zone, now)
		if err != nil {
			t.Fatal(err)
		}
		if p.WorkCount != counts[0] || p.CompletedCount != counts[1] || p.TotalMs != (totals[0]+totals[1]+totals[2])*minute ||
			p.SettledMs != totals[0]*minute || p.ManualMs != totals[1]*minute || p.HistoricalMs != totals[2]*minute || p.ActiveDays != len(days) {
			t.Fatalf("%d %s: profile totals %+v", year, zone, p)
		}
		gotDays := make(map[string][]credit)
		for _, day := range p.Days {
			var total, manual int64
			for _, work := range day.Works {
				if work.CreditedMs%minute != 0 || work.ManualMs%minute != 0 {
					t.Fatalf("unexpected partial minute for %s: %+v", day.Date, work)
				}
				gotDays[day.Date] = append(gotDays[day.Date], credit{work.WorkID, work.CreditedMs / minute, work.ManualMs / minute})
				total += work.CreditedMs
				manual += work.ManualMs
			}
			if day.CreditedMs != total || day.ManualMs != manual {
				t.Fatalf("day does not reconcile with work breakdown: %+v", day)
			}
		}
		if !reflect.DeepEqual(gotDays, days) {
			t.Fatalf("%d %s: days = %+v, want %+v", year, zone, gotDays, days)
		}
		gotRecent := make([]string, 0, len(p.Recent))
		for _, record := range p.Recent {
			gotRecent = append(gotRecent, record.SessionID)
		}
		if !reflect.DeepEqual(gotRecent, recent) {
			t.Fatalf("recent = %v, want %v", gotRecent, recent)
		}
	}
	// Fixed ledger calculated from the fixture: 04:59Z is 23:59 EST;
	// 06:58Z is 01:58 EST, and the spring forward keeps all four real minutes.
	counts := [2]int{2, 1}
	totals := [3]int64{12, 26, 60}
	recent := []string{"spring", "year-end", "3", "2", "1"}
	check(2025, ny, counts, totals, map[string][]credit{
		"2025-01-01": {{a.ID, 12, 11}, {b.ID, 3, 3}}, "2025-03-09": {{a.ID, 4, 0}},
	}, recent)
	check(2024, ny, counts, totals, map[string][]credit{
		"2024-02-29": {{b.ID, 18, 12}}, "2024-12-31": {{a.ID, 1, 0}},
	}, recent)
	check(2025, time.UTC, counts, totals, map[string][]credit{
		"2025-01-01": {{a.ID, 13, 11}, {b.ID, 3, 3}}, "2025-03-09": {{a.ID, 4, 0}},
	}, recent)
	for id, want := range map[string]int64{a.ID: 77, b.ID: 21} {
		h, err := lib.PlayHistory(ctx, id)
		if err != nil || h.TotalMs != want*minute {
			t.Fatal(h, err)
		}
	}
	save(a.ID, "2", "2025-03-10", 9)
	check(2025, ny, counts, [3]int64{12, 28, 60}, map[string][]credit{
		"2025-01-01": {{a.ID, 5, 4}, {b.ID, 3, 3}}, "2025-03-09": {{a.ID, 4, 0}}, "2025-03-10": {{a.ID, 9, 9}},
	}, []string{"2", "spring", "year-end", "3", "1"})
	if err := lib.DeleteManualPlay(ctx, a.ID, "2"); err != nil {
		t.Fatal(err)
	}
	// End the uncredited open session before deleting the work.
	if _, err := db.Exec("DELETE FROM " + tablePrefix + "play_sessions WHERE id = 'open-unsettled'"); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	check(2025, ny, [2]int{1, 1}, [3]int64{6, 4, 60}, map[string][]credit{
		"2025-01-01": {{a.ID, 5, 4}}, "2025-03-09": {{a.ID, 4, 0}},
	}, []string{"spring", "year-end", "1"})
}
