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
