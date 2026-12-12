package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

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

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`
		SELECT id, title, created_at_utc_ms, synopsis, progress, favorite, cover_ref, exe_path
		FROM works LEFT JOIN launch_configs ON work_id = id ORDER BY id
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
	if err := db.QueryRow("INSERT INTO works (title, created_at_utc_ms) VALUES ('new', 126) RETURNING id").Scan(&next); err != nil || next != 16 {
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
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var before string
	if err := db.QueryRow(`
		SELECT id||'|'||title||'|'||created_at_utc_ms||'|'||synopsis||'|'||progress||'|'||favorite||'|'||cover_ref||'|'||exe_path||'|'||COALESCE(vndb_id,'-')
		FROM works JOIN launch_configs ON work_id=id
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
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var content string
	err = db.QueryRow(`
		SELECT id||'|'||title||'|'||synopsis||'|'||progress||'|'||favorite||'|'||cover_ref||'|'||vndb_id||'|'||exe_path
		FROM works JOIN launch_configs ON id=work_id
	`).Scan(&content)
	if err != nil || content != `23|旧档案|简介|playing|1|covers/old.png|v4|C:\作品\game.exe` {
		t.Fatalf("legacy data: %q %v", content, err)
	}
	var count, version int
	if err := db.QueryRow("SELECT COUNT(*) FROM launches").Scan(&count); err != nil || count != 0 {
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
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var preserved string
	var recorded int
	err = db.QueryRow(`
		SELECT w.id||'|'||w.title||'|'||w.progress||'|'||w.favorite||'|'||w.cover_ref||'|'||w.vndb_id||'|'||
		c.exe_path||'|'||l.token||'|'||l.phase||'|'||l.owner_pid||'|'||l.owner_created||'|'||l.root_pid||'|'||l.root_created,
		(SELECT COUNT(*) FROM play_sessions) + (SELECT COUNT(*) FROM play_spans)
		FROM works w JOIN launches l ON l.work_id=w.id JOIN launch_configs c ON c.work_id=w.id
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
	db, err := Open(ctx, path)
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
	err = db.QueryRow(`SELECT title,cover_ref,vndb_id,background_ref,credited_ms FROM works
		JOIN play_sessions ON work_id=works.id JOIN play_spans ON session_id=play_sessions.id WHERE works.id=25`).
		Scan(&title, &cover, &id, &background, &credit)
	if err != nil || title != "旧档案" || cover != "covers/keep.png" || id != "v2" || background != nil || credit != 1000 {
		t.Fatalf("migration changed existing data: %s %s %s %v %d %v", title, cover, id, background, credit, err)
	}
}
