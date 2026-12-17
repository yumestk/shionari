//go:build !phase7qa

package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yumestk/shionari/internal/storage"
)

func phase7Export(t *testing.T, f fixture) string {
	t.Helper()
	dir := t.TempDir()
	compat := restart(t, Store{Root: dir, Version: f.s.Version})
	phase7Exec(t, f.db, "ATTACH DATABASE ? AS compat", filepath.Join(dir, DatabaseName))
	tx, err := f.db.Begin()
	phase7OK(t, err)
	defer tx.Rollback()
	for _, name := range phase7Tables {
		_, err := tx.Exec("INSERT INTO compat." + name + " SELECT * FROM main.v9_" + name)
		phase7OK(t, err)
	}
	_, err = tx.Exec("DELETE FROM compat.sqlite_sequence; INSERT INTO compat.sqlite_sequence SELECT substr(name,4),seq FROM main.sqlite_sequence")
	phase7OK(t, err)
	phase7OK(t, os.CopyFS(filepath.Join(dir, "covers"), os.DirFS(filepath.Join(f.s.Active, "covers"))))
	phase7OK(t, tx.Commit())
	phase7Exec(t, f.db, "DETACH DATABASE compat")
	dst, err := compat.s.ProbeDestination(filepath.Join(t.TempDir(), "post.zip"))
	phase7OK(t, err)
	compat.zip = dst.Path
	create(t, compat, false)
	return compat.zip
}

func TestPhase7History(t *testing.T) {
	for _, name := range []string{"v7-lf", "v7-crlf", "v8-lf", "v8-crlf"} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			data, err := historicalZIPs.ReadFile("testdata/" + name + ".zip")
			phase7OK(t, err)
			original := filepath.Join(t.TempDir(), name+".zip")
			phase7OK(t, os.WriteFile(original, data, 0600))
			f, _ := restoreAndRestart(t, newFixture(t), original)
			checkHistory(t, f, name[:2])
			before := phase7Rows(t, f.db, "")
			if dir := os.Getenv("SHIONARI_TEST_INTERCHANGE"); dir != "" {
				t.Run("candidate_rollback", func(t *testing.T) {
					recovered, _ := restoreAndRestart(t, newFixture(t), filepath.Join(dir, name+".zip"))
					checkHistory(t, recovered, name[:2])
					phase7CheckRows(t, recovered.db, "", before)
					if _, err := recovered.s.Preview(t.Context(), filepath.Join(dir, "native-"+name+".zip")); err == nil || !strings.Contains(err.Error(), "不支持此备份格式") {
						t.Fatal("W1 did not reject v9", err)
					}
				})
			}
			f.zip = filepath.Join(t.TempDir(), "pre.zip")
			phase7OK(t, phase7Upgrade(ctx, f, phase7DDL(phase7Tables)))
			phase7CheckRows(t, f.db, "v9_", before)
			if _, err := f.s.Restore(ctx, f.db, preview(t, f)); err == nil || !strings.Contains(err.Error(), "no such table") {
				t.Fatal("unexpected W1 in-place rollback result", err)
			}
			rolledBack, _ := restoreAndRestart(t, newFixture(t), f.zip)
			checkHistory(t, rolledBack, name[:2])
			phase7CheckRows(t, rolledBack.db, "", before)

			phase7Exec(t, f.db, `INSERT INTO v9_play_sessions VALUES('new',1,'test',7,8,1000,6000,6000,'job_empty',1);
				INSERT INTO v9_play_spans VALUES('new',1,1000,5000);
				INSERT INTO v9_manual_play_records VALUES(900,1,'2026-01-01',60000);
				DELETE FROM v9_manual_play_records WHERE id=900`)
			after := phase7Rows(t, f.db, "v9_")
			dst, err := f.s.ProbeDestination(filepath.Join(t.TempDir(), "direct.zip"))
			phase7OK(t, err)
			if _, err := f.s.Create(ctx, f.db, dst, false); err == nil || !strings.Contains(err.Error(), "no such table") {
				t.Fatal("unexpected W1 direct export result", err)
			}
			post := phase7Export(t, f)
			phase7OK(t, f.db.Close())
			active, err := ActiveDirectory(ctx, f.s.Root)
			phase7OK(t, err)
			if active != f.s.Active {
				t.Fatal("generation changed")
			}
			db, err := storage.OpenReadOnly(filepath.Join(active, DatabaseName))
			phase7OK(t, err)
			defer db.Close()
			phase7Value(t, db, "PRAGMA user_version", int64(9))
			phase7CheckRows(t, db, "v9_", after)
			restored, _ := restoreAndRestart(t, newFixture(t), post)
			phase7CheckRows(t, restored.db, "", after)
			phase7Value(t, restored.db, "SELECT seq FROM sqlite_sequence WHERE name='manual_play_records'", int64(900))
			phase7Value(t, restored.db, "SELECT sum(credited_ms) FROM play_spans WHERE session_id='new'", int64(5000))
			restored.zip = filepath.Join(t.TempDir(), "retry.zip")
			phase7OK(t, phase7Upgrade(ctx, restored, phase7DDL(phase7Tables)))
			phase7CheckRows(t, restored.db, "v9_", after)
		})
	}
}
