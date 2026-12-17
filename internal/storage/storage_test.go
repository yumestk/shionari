package storage

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func openHistoricalFixture(ctx context.Context, path string) (*sql.DB, error) {
	if Phase7 {
		if err := MigrateSnapshot(ctx, path); err != nil {
			return nil, err
		}
	}
	return Open(ctx, path)
}

func TestUpgradePhase1Database(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "Phase 1.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { legacy.Close() })
	pathText := `C:\作品\潮鳴り\起動 ファイル.exe`
	if _, err := legacy.Exec(createWorks+`
		INSERT INTO works (id, title, created_at_utc_ms) VALUES (5, '潮鳴り', 123), (9, '同じ海', 124), (15, '已删除', 125);
		DELETE FROM works WHERE id = 15;
		INSERT INTO launch_configs (work_id, exe_path) VALUES (9, ?);
		PRAGMA user_version = 1;
	`, pathText); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := openHistoricalFixture(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`
		SELECT id, title, created_at_utc_ms, synopsis, progress, favorite, cover_ref, exe_path
		FROM ` + TablePrefix + `works LEFT JOIN ` + TablePrefix + `launch_configs ON work_id = id ORDER BY id
	`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for index, want := range []struct {
		id        int64
		title     string
		timestamp int64
	}{{5, "潮鳴り", 123}, {9, "同じ海", 124}} {
		if !rows.Next() {
			t.Fatalf("missing legacy row %d: %v", index, rows.Err())
		}
		var id, timestamp int64
		var favorite bool
		var title, synopsis, progress string
		var cover, launch sql.NullString
		if err := rows.Scan(&id, &title, &timestamp, &synopsis, &progress, &favorite, &cover, &launch); err != nil {
			t.Fatal(err)
		}
		if id != want.id || title != want.title || timestamp != want.timestamp || synopsis != "" ||
			progress != "unplayed" || favorite || cover.Valid || launch.Valid != (index == 1) ||
			(launch.Valid && launch.String != pathText) {
			t.Fatalf("changed legacy row: %d %q %d %q %q %t %v %v", id, title, timestamp, synopsis, progress, favorite, cover, launch)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("unexpected legacy rows: %v", rows.Err())
	}
	var next int64
	if err := db.QueryRow("INSERT INTO " + TablePrefix + "works (title, created_at_utc_ms) VALUES ('new', 126) RETURNING id").Scan(&next); err != nil || next != 16 {
		t.Fatalf("next ID = %d, %v; want 16", next, err)
	}
}

func TestUpgradePhase2Database(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "phase2.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { legacy.Close() })
	if _, err := legacy.Exec(createWorks + libraryDetails + `
		INSERT INTO works (id,title,created_at_utc_ms,synopsis,progress,favorite,cover_ref)
			VALUES (23,'潮鳴り',123,'手动简介','playing',1,'covers/phase2-ref.png');
		INSERT INTO launch_configs (work_id,exe_path) VALUES (23,'C:\作品\潮鳴り\起動.exe');
		PRAGMA user_version=2;
	`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openHistoricalFixture(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var before string
	if err := db.QueryRow(`
		SELECT id||'|'||title||'|'||created_at_utc_ms||'|'||synopsis||'|'||progress||'|'||favorite||'|'||cover_ref||'|'||exe_path||'|'||COALESCE(vndb_id,'-')
		FROM ` + TablePrefix + `works JOIN ` + TablePrefix + `launch_configs ON work_id=id
	`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before != `23|潮鳴り|123|手动简介|playing|1|covers/phase2-ref.png|C:\作品\潮鳴り\起動.exe|-` {
		t.Fatal(before)
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion() {
		t.Fatalf("version = %d, %v", version, err)
	}
}

func TestUpgradePhase3Database(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "phase3.sqlite")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(createWorks + libraryDetails + vndbMetadata + `
		INSERT INTO works (id,title,created_at_utc_ms,synopsis,progress,favorite,cover_ref,vndb_id)
		VALUES(23,'旧档案',123,'简介','playing',1,'covers/old.png','v4');
		INSERT INTO launch_configs VALUES(23,'C:\作品\game.exe');
		PRAGMA user_version=3;
	`)
	closeErr := old.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("prepare v3: %v %v", err, closeErr)
	}
	db, err := openHistoricalFixture(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var content string
	err = db.QueryRow(`
		SELECT id||'|'||title||'|'||synopsis||'|'||progress||'|'||favorite||'|'||cover_ref||'|'||vndb_id||'|'||exe_path
		FROM ` + TablePrefix + `works JOIN ` + TablePrefix + `launch_configs ON id=work_id
	`).Scan(&content)
	if err != nil || content != `23|旧档案|简介|playing|1|covers/old.png|v4|C:\作品\game.exe` {
		t.Fatalf("legacy data: %q %v", content, err)
	}
	var count, version int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + TablePrefix + "launches").Scan(&count); err != nil || count != 0 {
		t.Fatalf("launches = %d %v", count, err)
	}
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion() {
		t.Fatalf("version = %d %v", version, err)
	}
}

func TestUpgradePhase4Database(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "phase4.sqlite")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(createWorks + libraryDetails + vndbMetadata + launches + `
		INSERT INTO works (id,title,created_at_utc_ms,synopsis,progress,favorite,cover_ref,vndb_id)
		VALUES(23,'旧档案',123,'简介','playing',1,'covers/old.png','v4');
		INSERT INTO launch_configs VALUES(23,'C:\作品\game.exe');
		INSERT INTO launches VALUES(23,'abcdef0123456789abcdef0123456789','running',100,101,102,103);
		PRAGMA user_version=4;
	`)
	closeErr := old.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("prepare v4: %v %v", err, closeErr)
	}
	db, err := openHistoricalFixture(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var preserved string
	var recorded int
	err = db.QueryRow(`
		SELECT w.id||'|'||w.title||'|'||w.progress||'|'||w.favorite||'|'||w.cover_ref||'|'||w.vndb_id||'|'||
		c.exe_path||'|'||l.token||'|'||l.phase||'|'||l.owner_pid||'|'||l.owner_created||'|'||l.root_pid||'|'||l.root_created,
		(SELECT COUNT(*) FROM `+TablePrefix+`play_sessions) + (SELECT COUNT(*) FROM `+TablePrefix+`play_spans)
		FROM `+TablePrefix+`works w JOIN `+TablePrefix+`launches l ON l.work_id=w.id JOIN `+TablePrefix+`launch_configs c ON c.work_id=w.id
	`).Scan(&preserved, &recorded)
	if err != nil || preserved != `23|旧档案|playing|1|covers/old.png|v4|C:\作品\game.exe|abcdef0123456789abcdef0123456789|running|100|101|102|103` || recorded != 0 {
		t.Fatalf("v4 row changed or invented time: %q %d %v", preserved, recorded, err)
	}
}

func TestUpgradePhase5Background(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "phase5.sqlite")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(createWorks + libraryDetails + vndbMetadata + launches + playSessions + `
		INSERT INTO works (id,title,created_at_utc_ms,cover_ref,vndb_id) VALUES(25,'旧档案',123,'covers/keep.png','v2');
		INSERT INTO play_sessions (id,work_id,launch_token,owner_pid,owner_created,started_at_utc_ms,last_confirmed_at_utc_ms,closed_at_utc_ms,end_reason)
		VALUES('s1',25,'run',10,11,100,1100,1100,'job_empty');
		INSERT INTO play_spans VALUES('s1',1,100,1000);
		PRAGMA user_version=5;
	`)
	if closeErr := old.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	db, err := openHistoricalFixture(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, credit int
	var title, cover, id string
	var background *string
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion() {
		t.Fatal(version, err)
	}
	err = db.QueryRow(`SELECT title,cover_ref,vndb_id,background_ref,credited_ms FROM `+TablePrefix+`works w
		JOIN `+TablePrefix+`play_sessions s ON work_id=w.id JOIN `+TablePrefix+`play_spans ON session_id=s.id WHERE w.id=25`).
		Scan(&title, &cover, &id, &background, &credit)
	if err != nil || title != "旧档案" || cover != "covers/keep.png" || id != "v2" || background != nil || credit != 1000 {
		t.Fatalf("migration changed existing data: %s %s %s %v %d %v", title, cover, id, background, credit, err)
	}
}

func TestOpenFailurePreservesExistingDatabase(t *testing.T) {
	for _, scenario := range []struct {
		name, extra, failure string
		version              int
	}{
		{name: "future schema", version: SchemaVersion() + 1, failure: "unsupported schema version"},
		// The third ALTER fails after the first two ran. Both preceding changes
		// and user_version must roll back.
		{name: "migration failure", version: 7, extra: "ALTER TABLE works ADD COLUMN historical_play_ms INTEGER;", failure: "apply schema version 8"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.sqlite")
			old, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer old.Close()
			for _, query := range migrations[:7] {
				if _, err := old.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := old.Exec(fmt.Sprintf("INSERT INTO works(id,title,created_at_utc_ms) VALUES(41,'旧档案',1); PRAGMA user_version=%d;", scenario.version) + scenario.extra); err != nil {
				t.Fatal(err)
			}
			db, err := openHistoricalFixture(t.Context(), path)
			if db != nil || err == nil || !strings.Contains(err.Error(), scenario.failure) {
				t.Fatalf("Open = %v, %v", db, err)
			}
			var title string
			var version, columns int
			if err := old.QueryRow("SELECT title FROM works WHERE id=41").Scan(&title); err != nil || title != "旧档案" {
				t.Fatal(title, err)
			}
			if err := old.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != scenario.version {
				t.Fatal(version, err)
			}
			if err := old.QueryRow("SELECT count(*) FROM pragma_table_info('works') WHERE name IN ('personal_rating','completed_date')").Scan(&columns); err != nil || columns != 0 {
				t.Fatal(columns, err)
			}
		})
	}
}

func TestWriteLockRecoversAfterOtherConnectionCloses(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "busy.sqlite")
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	// Observe SQLITE_BUSY immediately and deterministically in this test.
	if _, err := second.Exec("PRAGMA busy_timeout=0"); err != nil {
		t.Fatal(err)
	}
	tx, err := first.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const insert = "INSERT INTO " + TablePrefix + "works(title,created_at_utc_ms) VALUES(?,1)"
	if _, err := tx.Exec(insert, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Exec(insert, "blocked"); err == nil || !strings.Contains(err.Error(), "SQLITE_BUSY") {
		t.Fatalf("competing write = %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Exec(insert, "second"); err != nil {
		t.Fatal(err)
	}
	var titles string
	if err := second.QueryRow("SELECT group_concat(title, ',' ORDER BY id) FROM " + TablePrefix + "works").Scan(&titles); err != nil || titles != "first,second" {
		t.Fatal(titles, err)
	}
}
