package library_test

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

func seedCoastSamples(t *testing.T, db *sql.DB, first, last int) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	digest := sha256.New()
	for id := 1; id <= 360; id++ {
		book := library.CoastSampleBook(360 - id)
		fmt.Fprintf(digest, "%d\t%s\t%s\n", id, book.Title, book.Synopsis)
		if id < first || id > last {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO works(id,title,synopsis,progress,created_at_utc_ms)
            VALUES(?,?,?,?,1)`, id, book.Title, book.Synopsis, book.Progress); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprintf("%x", digest.Sum(nil)) != "250d65ea7dbcfc5ed8afdcedbb3c05d6001399071b563e878cfb458a5010f7f7" {
		t.Fatal("ID, title, or synopsis no longer matches the original 360-book fixture")
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestCoastSamplesRequiresBatchAndExactIdentity(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	seedCoastSamples(t, db, 1, 179)
	if ids, err := lib.CoastSamples(ctx); err != nil || ids == nil || len(ids) != 0 {
		t.Fatalf("partial library: %v %v", ids, err)
	}
	seedCoastSamples(t, db, 180, 360)
	if ids, err := lib.CoastSamples(ctx); err != nil || len(ids) != 360 {
		t.Fatal(len(ids), err)
	}
	for _, sql := range []string{
		"UPDATE works SET title='海风投递所' WHERE id=1",
		"UPDATE works SET synopsis='我的独立简介' WHERE id=359",
		"UPDATE works SET vndb_id='v123' WHERE id=358",
		"INSERT INTO launch_configs(work_id,exe_path) VALUES(357,'test.exe')",
		"UPDATE works SET progress='completed',favorite=1 WHERE id=360",
		"INSERT INTO works(id,title,created_at_utc_ms) VALUES(361,'夏空寄来的明信片',1)",
	} {
		if _, err := db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := lib.CoastSamples(ctx)
	if err != nil || len(ids) != 356 || !slices.Contains(ids, "360") {
		t.Fatal(len(ids), err)
	}
	for _, id := range []string{"1", "357", "358", "359", "361"} {
		if slices.Contains(ids, id) {
			t.Fatalf("unexpected sample %s", id)
		}
	}
}

func TestPersonalPostcardRequiresOriginalRecord(t *testing.T) {
	lib, db := openProfileDB(t)
	seedCoastSamples(t, db, 1, 360)
	for _, sql := range []string{
		"INSERT INTO works(id,title,progress,created_at_utc_ms) VALUES(361,'夏空寄来的明信片','playing',1)",
		"INSERT INTO manual_play_records(work_id,played_date,credited_ms) VALUES(361,'2026-12-19',2220000)",
	} {
		if _, err := db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := lib.CoastSamples(t.Context())
	if err != nil || len(ids) != 361 {
		t.Fatal(len(ids), err)
	}
	if _, err = db.Exec("INSERT INTO launch_configs(work_id,exe_path) VALUES(361,'game.exe')"); err != nil {
		t.Fatal(err)
	}
	ids, err = lib.CoastSamples(t.Context())
	if err != nil || len(ids) != 360 {
		t.Fatal(len(ids), err)
	}
}

func TestPersonalProfileExcludesSamplesBeforeRankingAndAggregation(t *testing.T) {
	lib, db := openProfileDB(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`INSERT INTO works(id,title,progress,created_at_utc_ms,historical_play_ms)
        VALUES(361,'夏空寄来的明信片','completed',1,60000)`); err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveManualPlay(ctx, "361", "", library.ManualPlayInput{Date: "2026-01-02", Minutes: 37}, now); err != nil {
		t.Fatal(err)
	}
	seedProfileSession(t, db, "361", "personal", library.PlayJobEmpty, now, profileSpan{now, 1234})
	expected, err := lib.Profile(ctx, 0, time.UTC, now)
	if err != nil {
		t.Fatal(err)
	}
	seedCoastSamples(t, db, 1, 360)
	if _, err := db.Exec("UPDATE works SET historical_play_ms=3600000 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		if err := lib.SaveManualPlay(ctx, "1", "", library.ManualPlayInput{Date: "2026-11-30", Minutes: 15}, now); err != nil {
			t.Fatal(err)
		}
		at := now.Add(time.Duration(i+1) * time.Hour)
		seedProfileSession(t, db, "1", fmt.Sprintf("sim-%d", i), library.PlayJobEmpty, at, profileSpan{at, 500})
	}
	if err := lib.SaveManualPlay(ctx, "1", "", library.ManualPlayInput{Date: "2021-01-01", Minutes: 60}, now); err != nil {
		t.Fatal(err)
	}
	all, err := lib.Profile(ctx, 0, time.UTC, now)
	if err != nil || all.WorkCount != 361 || all.TotalMs <= expected.TotalMs || len(all.Years) != 2 {
		t.Fatal(all, err)
	}
	got, err := lib.PersonalProfile(ctx, 0, time.UTC, now)
	if err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("personal profile: %+v expected %+v err=%v", got, expected, err)
	}
	after, err := lib.Profile(ctx, 0, time.UTC, now)
	if err != nil || !reflect.DeepEqual(all, after) {
		t.Fatalf("unfiltered profile changed: %+v %v", after, err)
	}
}
