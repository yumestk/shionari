package library_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
	_ "time/tzdata"
)

type profileSpan struct {
	start time.Time
	ms    int64
}

func openProfileDB(t *testing.T) (*library.Library, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(t.Context(), filepath.Join(dir, "profile.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return library.New(db, dir), db
}

func seedProfileSession(t *testing.T, db *sql.DB, workID, id, reason string, confirmed time.Time, spans ...profileSpan) {
	t.Helper()
	var closed, end any
	if reason != "" {
		closed, end = confirmed.Add(time.Hour).UnixMilli(), reason
	}
	start := confirmed.Add(-time.Hour).UnixMilli()
	if len(spans) > 0 {
		start = spans[0].start.UnixMilli()
	}
	if _, err := db.Exec(`INSERT INTO `+tablePrefix+`play_sessions(id,work_id,launch_token,owner_pid,owner_created,
		started_at_utc_ms,last_confirmed_at_utc_ms,closed_at_utc_ms,end_reason) VALUES(?,?,?,1,1,?,?,?,?)`,
		id, workID, id, start, confirmed.UnixMilli(), closed, end); err != nil {
		t.Fatal(err)
	}
	for i, span := range spans {
		if _, err := db.Exec(`INSERT INTO `+tablePrefix+`play_spans VALUES(?,?,?,?)`, id, i+1, span.start.UnixMilli(), span.ms); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProfileUsesSettledSpansAndCurrentWorks(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	read := func() library.Profile {
		t.Helper()
		got, err := lib.Profile(ctx, 0, time.UTC, now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	empty := read()
	if empty.WorkCount != 0 || empty.CompletedCount != 0 || empty.SettledMs != 0 || empty.ActiveDays != 0 ||
		len(empty.Days) != 0 || len(empty.Recent) != 0 || !reflect.DeepEqual(empty.Years, []int{2026}) ||
		empty.Year != 2026 || empty.CurrentYear != 2026 || empty.Today != "2026-08-10" {
		t.Fatalf("empty library: %+v", empty)
	}
	a, err := lib.Create(ctx, library.WorkInput{Title: "青空"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := lib.Create(ctx, library.WorkInput{Title: "海辺", Progress: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(); got.WorkCount != 2 || got.CompletedCount != 1 || got.ActiveDays != 0 || len(got.Recent) != 0 {
		t.Fatalf("unplayed catalog: %+v", got)
	}

	stamp := now.Add(-time.Hour)
	for i := range 6 {
		at := stamp.Add(time.Duration(i) * time.Minute)
		seedProfileSession(t, db, a.ID, fmt.Sprintf("s%d", i), library.PlayJobEmpty, at.Add(time.Second), profileSpan{at, 1000})
	}
	seedProfileSession(t, db, b.ID, "break", library.PlayInterrupted, stamp.Add(2*time.Hour),
		profileSpan{stamp, 1234}, profileSpan{stamp.Add(time.Hour), 2001})
	seedProfileSession(t, db, a.ID, "zero", library.PlayJobEmpty, now.Add(time.Hour))
	seedProfileSession(t, db, b.ID, "open", "", now.Add(time.Hour), profileSpan{stamp, 90_000})

	got := read()
	expected := []library.ProfileDay{{Date: "2026-08-10", CreditedMs: 9235, Works: []library.ProfileDayWork{
		{WorkID: a.ID, Title: a.Title, CreditedMs: 6000},
		{WorkID: b.ID, Title: b.Title, CreditedMs: 3235},
	}}}
	if got.SettledMs != 9235 || got.ActiveDays != 1 || !reflect.DeepEqual(got.Days, expected) {
		t.Fatalf("settled credit: %+v", got)
	}
	recent := []string{"break", "s5", "s4", "s3", "s2"}
	if len(got.Recent) != len(recent) {
		t.Fatalf("recent length: %+v", got.Recent)
	}
	for i, item := range got.Recent {
		if item.SessionID != recent[i] {
			t.Fatalf("recent order: %+v", got.Recent)
		}
	}
	if got.Recent[0].CreditedMs != 3235 || got.Recent[0].WorkID != b.ID {
		t.Fatalf("recent summary: %+v", got.Recent)
	}
	if _, err := lib.Update(ctx, a.ID, library.WorkInput{Title: a.Title, Progress: "completed"}); err != nil {
		t.Fatal(err)
	}
	if read().CompletedCount != 2 {
		t.Fatal("progress edit missing")
	}
	if err := lib.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if after := read(); after.WorkCount != 1 || after.CompletedCount != 1 || after.SettledMs != 3235 ||
		len(after.Days) != 1 || len(after.Days[0].Works) != 1 || len(after.Recent) != 1 {
		t.Fatalf("delete not reflected in snapshots: %+v", after)
	}
}

func TestProfilePartitionsUTCSpansByLocalCivilDays(t *testing.T) {
	type allocation map[string]int64
	tests := []struct {
		name, zone, start string
		ms                int64
		want              allocation
	}{
		{"midnight", "UTC", "2026-06-28T23:58:00.500Z", 300_000, allocation{"2026-06-28": 119_500, "2026-06-29": 180_500}},
		{"new year", "UTC", "2024-12-31T23:58:00Z", 300_000, allocation{"2024-12-31": 120_000, "2025-01-01": 180_000}},
		{"half open", "UTC", "2024-12-31T23:59:59.001Z", 999, allocation{"2024-12-31": 999}},
		{"leap day", "UTC", "2024-02-28T23:00:00Z", 26 * 3600_000, allocation{"2024-02-28": 3600_000, "2024-02-29": 24 * 3600_000, "2024-03-01": 3600_000}},
		{"DST spring", "America/New_York", "2024-03-10T04:58:00Z", 23*3600_000 + 300_000, allocation{"2024-03-09": 120_000, "2024-03-10": 23 * 3600_000, "2024-03-11": 180_000}},
		{"DST fall", "America/New_York", "2024-11-03T03:58:00Z", 25*3600_000 + 300_000, allocation{"2024-11-02": 120_000, "2024-11-03": 25 * 3600_000, "2024-11-04": 180_000}},
		{"skipped midnight", "America/Santiago", "2024-09-08T03:58:00Z", 300_000, allocation{"2024-09-07": 120_000, "2024-09-08": 180_000}},
		{"skipped date", "Pacific/Apia", "2011-12-30T09:58:00Z", 300_000, allocation{"2011-12-29": 120_000, "2011-12-31": 180_000}},
		{"shifted zone", "Asia/Tokyo", "2024-12-31T23:58:00Z", 300_000, allocation{"2025-01-01": 300_000}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lib, db := openProfileDB(t)
			ctx := t.Context()
			zone, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			start, err := time.Parse(time.RFC3339Nano, tc.start)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC)
			work, err := lib.Create(ctx, library.WorkInput{Title: "作品"})
			if err != nil {
				t.Fatal(err)
			}
			seedProfileSession(t, db, work.ID, "span", library.PlayJobEmpty, start.Add(time.Duration(tc.ms)*time.Millisecond), profileSpan{start, tc.ms})
			initial, err := lib.Profile(ctx, 0, zone, now)
			if err != nil || initial.Today != now.In(zone).Format(time.DateOnly) || initial.Year != now.In(zone).Year() {
				t.Fatalf("current date for %s: %+v %v", zone, initial, err)
			}
			seen := allocation{}
			for _, year := range initial.Years {
				got, err := lib.Profile(ctx, year, zone, now)
				if err != nil || got.SettledMs != tc.ms || got.ActiveDays != len(got.Days) {
					t.Fatalf("year %d profile: %+v %v", year, got, err)
				}
				for _, day := range got.Days {
					if len(day.Works) != 1 || day.Works[0].CreditedMs != day.CreditedMs {
						t.Fatalf("work subtotal: %+v", day)
					}
					seen[day.Date] = day.CreditedMs
				}
			}
			if !reflect.DeepEqual(seen, tc.want) {
				t.Fatalf("%+v, want %+v", seen, tc.want)
			}
			if tc.name == "new year" {
				tokyo, err := time.LoadLocation("Asia/Tokyo")
				if err != nil {
					t.Fatal(err)
				}
				after, err := lib.Profile(ctx, 2025, tokyo, now)
				if err != nil || len(after.Days) != 1 || after.Days[0].Date != "2025-01-01" ||
					after.Days[0].CreditedMs != tc.ms || !reflect.DeepEqual(after.Years, []int{2026, 2025}) {
					t.Fatalf("reaggregate same stored span: %+v %v", after, err)
				}
			}
		})
	}
}

func TestProfileSettlementListenerFiresOnlyAfterCommit(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	work, err := lib.Create(ctx, library.WorkInput{Title: "海"})
	if err != nil {
		t.Fatal(err)
	}
	owner := library.PlayOwner{ID: "0123456789abcdef0123456789abcdef", Token: "0123456789abcdef0123456789abcdef", ProcessIdentity: library.ProcessIdentity{PID: 1, Created: 1}}
	if storage.Phase7 {
		if _, err := db.Exec(`INSERT INTO v9_launches(work_id,token,phase,owner_pid,owner_created,root_pid,root_created,epoch,target_pid,target_created,target_image,target_scope)
 VALUES(?,?,'running',1,1,2,2,1,2,2,'game.exe','test')`, work.ID, owner.Token); err != nil {
			t.Fatal(err)
		}
		owner.Epoch = 1
	}
	seedProfileSession(t, db, work.ID, owner.ID, "", now, profileSpan{now, 3210})
	calls := 0
	lib.SetPlaySettlementListener(func() {
		calls++
		profile, err := lib.Profile(ctx, 0, time.UTC, now)
		if err != nil || profile.SettledMs != 3210 || profile.ActiveDays != 1 {
			t.Fatalf("listener ran before committed credit: %+v %v", profile, err)
		}
	})
	if _, err := db.Exec(`CREATE TRIGGER fail_finish BEFORE UPDATE OF closed_at_utc_ms ON ` + tablePrefix + `play_sessions BEGIN SELECT RAISE(ABORT, 'fixture error'); END`); err != nil {
		t.Fatal(err)
	}
	if err := lib.CloseOwnedPlay(ctx, owner, library.PlayInterrupted, nil, nil); err == nil || calls != 0 {
		t.Fatalf("failed settlement called listener: calls=%d, error=%v", calls, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_finish"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := lib.CloseOwnedPlay(ctx, owner, library.PlayInterrupted, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("settlement notification count: %d", calls)
	}
}
