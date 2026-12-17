package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

func phase7OK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func phase7Exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(query, args...)
	phase7OK(t, err)
}

func phase7Value(t *testing.T, db *sql.DB, query string, want any) {
	t.Helper()
	var got any
	phase7OK(t, db.QueryRow(query).Scan(&got))
	if got != want {
		t.Fatalf("%s returned %v, want %v", query, got, want)
	}
}

func phase7SQLiteError(t *testing.T, err error, code int) {
	t.Helper()
	var e *sqlite.Error
	if !errors.As(err, &e) || e.Code() != code {
		t.Fatalf("want SQLite %d, got %v", code, err)
	}
}

func TestPhase7V8StopCanBeReopened(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t)
	peer := restart(t, f.s)
	a, b := library.New(f.db, f.s.Active), library.New(peer.db, peer.s.Active)
	pid := library.ProcessIdentity{PID: 11, Created: 21}
	run, _, err := a.ReserveLaunch(ctx, "1", pid)
	phase7OK(t, err)
	run.Root = library.ProcessIdentity{PID: 12, Created: 22}
	phase7OK(t, a.PrepareLaunch(ctx, run.Token, run.Root))
	phase7OK(t, a.ActivateLaunch(ctx, run.Token))
	run.Phase = "running"
	owner := library.PlayOwner{ID: "first", Token: run.Token, ProcessIdentity: pid}
	peerOwner := library.PlayOwner{ID: "second", Token: run.Token, ProcessIdentity: library.ProcessIdentity{PID: 13, Created: 23}}
	claim := func(lib *library.Library, candidate library.PlayOwner, at int64, want bool) {
		t.Helper()
		ok, err := lib.SyncPlay(ctx, run, candidate, func() (int64, bool) { return at, true }, func(library.ProcessIdentity) bool { return false })
		if err != nil || ok != want {
			t.Fatal(candidate, ok, err)
		}
	}
	claim(a, owner, 1000, true)
	claim(b, peerOwner, 1000, false)
	phase7OK(t, a.CheckpointPlay(ctx, library.PlayCheckpoint{PlayOwner: owner, Sequence: 1, Start: 1000, Confirmed: 6000, Credited: 5000}))
	phase7OK(t, a.CloseOwnedPlay(ctx, owner, library.PlayManagerClosed, nil, nil))
	claim(b, peerOwner, 20000, true)
	phase7OK(t, b.CheckpointPlay(ctx, library.PlayCheckpoint{PlayOwner: peerOwner, Sequence: 1, Start: 20000, Confirmed: 21000, Credited: 1000}))
	phase7OK(t, b.ReleaseLaunch(ctx, run.Token))
	phase7Value(t, f.db, "SELECT sum(credited_ms) FROM play_spans WHERE session_id IN ('first','second')", int64(6000))
}

func TestPhase7LeaseAndSQLite(t *testing.T) {
	f := newFixture(t)
	legacy := restart(t, f.s)
	phase7Exec(t, legacy.db, "PRAGMA busy_timeout=0")
	a, err := OpenLease(f.s.Root)
	phase7OK(t, err)
	defer a.Close()
	b, err := OpenLease(f.s.Root)
	phase7OK(t, err)
	if _, err := a.Exclusive(); !errors.Is(err, ErrBusy) || !a.Valid() {
		t.Fatal("shared lease failed to block upgrade", err)
	}
	phase7OK(t, b.Close())
	release, err := a.Exclusive()
	phase7OK(t, err)
	if other, err := OpenLease(f.s.Root); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatal("exclusive lease failed to block admission", err)
	}
	write := func() error { return storage.SaveAppearance(t.Context(), legacy.db, storage.DefaultAppearance()) }
	phase7OK(t, write())
	tx, err := f.db.Begin()
	phase7OK(t, err)
	defer tx.Rollback()
	phase7SQLiteError(t, write(), sqlitelib.SQLITE_BUSY)
	phase7OK(t, tx.Commit())
	phase7OK(t, write())
	phase7OK(t, release(false))
}

var phase7Tables = []string{"works", "launch_configs", "appearance_preferences", "manual_play_records", "launches", "play_sessions", "play_spans"}

func phase7DDL(tables []string) string {
	ddl := "PRAGMA user_version=9;"
	for _, name := range tables {
		ddl += "ALTER TABLE " + name + " RENAME TO v9_" + name + ";"
	}
	return ddl
}

func phase7Upgrade(ctx context.Context, f fixture, ddl string) (err error) {
	lease, err := OpenLease(f.s.Root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if _, err = lease.Exclusive(); err != nil {
		return err
	}
	active, err := ActiveDirectory(ctx, f.s.Root)
	if err != nil || active != f.s.Active {
		return errors.Join(err, errors.New("active generation changed"))
	}
	dst, err := f.s.ProbeDestination(f.zip)
	if err != nil {
		return err
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 8 {
		return errors.New("expected v8")
	}
	if _, err := checkIdle(ctx, tx); err != nil {
		return err
	}
	backup, err := f.s.snapshot(ctx, tx, dst, false)
	if err != nil {
		return err
	}
	if backup.Warning != "" {
		return errors.New(backup.Warning)
	}
	if _, err := tx.ExecContext(ctx, ddl); err != nil {
		return err
	}
	return tx.Commit()
}

func TestPhase7ConnectedWriter(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		tables                  []string
		blockTiming, blockOther bool
	}{
		{"version_only", nil, false, false},
		{"timing_only", []string{"launches", "play_sessions", "play_spans"}, true, false},
		{"all_tables", phase7Tables, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newFixture(t)
			old := restart(t, f.s)
			lib := library.New(old.db, f.s.Active)
			phase7Exec(t, old.db, "CREATE TEMP TABLE marker AS SELECT 8 AS original")
			prepared, err := old.db.Prepare("UPDATE play_spans SET credited_ms=? WHERE session_id='fixture-a'")
			phase7OK(t, err)
			defer prepared.Close()
			_, err = prepared.Exec(120000)
			phase7OK(t, err)
			phase7OK(t, phase7Upgrade(ctx, f, phase7DDL(tc.tables)))
			phase7Value(t, old.db, "SELECT original FROM temp.marker", int64(8))
			phase7Value(t, old.db, "PRAGMA user_version", int64(9))
			if db, err := storage.Open(ctx, filepath.Join(f.s.Active, DatabaseName)); err == nil {
				db.Close()
				t.Fatal("fresh W1 open succeeded")
			} else if !strings.Contains(err.Error(), "unsupported schema version 9") {
				t.Fatal(err)
			}
			expect := func(err error, blocked bool) {
				t.Helper()
				if !blocked {
					phase7OK(t, err)
				} else if err == nil || !strings.Contains(err.Error(), "no such table") {
					t.Fatalf("expected missing legacy table, got %v", err)
				}
			}
			_, err = prepared.Exec(100)
			expect(err, tc.blockTiming)
			_, _, err = lib.ReserveLaunch(ctx, "2", library.ProcessIdentity{PID: 7, Created: 8})
			expect(err, tc.blockTiming)
			prefix := ""
			if tc.blockTiming {
				prefix = "v9_"
			}
			const token = "abcdabcdabcdabcdabcdabcdabcdabcd"
			phase7Exec(t, f.db, "INSERT INTO "+prefix+"launches VALUES(1,?,'running',1,2,3,4)", token)
			run := library.Launch{WorkID: "1", Token: token, Phase: "running", Owner: library.ProcessIdentity{PID: 1, Created: 2}, Root: library.ProcessIdentity{PID: 3, Created: 4}}
			owner := library.PlayOwner{ID: "sid", Token: token, ProcessIdentity: run.Owner}
			claimed, err := lib.SyncPlay(ctx, run, owner, func() (int64, bool) { return 1000, true }, func(library.ProcessIdentity) bool { return false })
			expect(err, tc.blockTiming)
			if claimed == tc.blockTiming {
				t.Fatal("unexpected claim", claimed)
			}
			if tc.blockTiming {
				phase7Exec(t, f.db, "INSERT INTO v9_play_sessions VALUES('sid',1,?,1,2,1000,1000,NULL,NULL,0)", token)
			}
			expect(lib.CheckpointPlay(ctx, library.PlayCheckpoint{PlayOwner: owner, Sequence: 1, Start: 1000, Confirmed: 2000, Credited: 1000}), tc.blockTiming)
			expect(lib.CloseOwnedPlay(ctx, owner, library.PlayManagerClosed, nil, nil), tc.blockTiming)
			expect(lib.ReleaseLaunch(ctx, token), tc.blockTiming)
			expect(storage.SaveAppearance(ctx, old.db, storage.DefaultAppearance()), tc.blockOther)
			_, err = old.db.Exec("INSERT INTO manual_play_records(work_id,played_date,credited_ms) VALUES(1,'2026-01-01',60000)")
			expect(err, tc.blockOther)
			_, err = old.db.Exec("UPDATE launch_configs SET exe_path='changed.exe' WHERE work_id=1")
			expect(err, tc.blockOther)
			_, err = old.db.Exec("UPDATE works SET title='changed' WHERE id=1")
			expect(err, tc.blockOther)
			if tc.blockTiming {
				phase7Value(t, f.db, "SELECT sum(credited_ms) FROM v9_play_spans", int64(121000))
				phase7Value(t, f.db, "SELECT count(*) FROM v9_launches", int64(1))
				phase7Value(t, f.db, "SELECT revision FROM v9_play_sessions WHERE closed_at_utc_ms IS NULL", int64(0))
				_, err = f.db.Exec("DELETE FROM v9_launches")
				phase7SQLiteError(t, err, sqlitelib.SQLITE_CONSTRAINT_TRIGGER)
				_, err = f.db.Exec("INSERT INTO v9_play_sessions VALUES('other',1,?,3,4,1000,1000,NULL,NULL,0)", token)
				phase7SQLiteError(t, err, sqlitelib.SQLITE_CONSTRAINT_UNIQUE)
				expect(lib.Delete(ctx, "2"), true)
				_, err = old.db.Exec("DELETE FROM works WHERE id=2")
				expect(err, tc.blockOther)
				if !tc.blockOther {
					phase7Value(t, f.db, "SELECT count(*) FROM v9_play_spans WHERE session_id='fixture-b'", int64(0))
				}
			} else {
				phase7Value(t, f.db, "SELECT credited_ms FROM play_spans WHERE session_id='sid'", int64(1000))
			}
		})
	}
}

func TestPhase7UpgradeRollback(t *testing.T) {
	injected := errors.New("archive publication failed")
	ddl := phase7DDL(phase7Tables)
	for _, tc := range []struct {
		name, before, migration string
		want                    error
		code                    int
	}{
		{"occupied", "INSERT INTO launches VALUES(1,lower(hex(randomblob(16))),'starting',1,1,0,0)", ddl, ErrRunning, 0},
		{"orphan", "UPDATE play_sessions SET closed_at_utc_ms=NULL,end_reason=NULL WHERE id='fixture-a'", ddl, ErrRunning, 0},
		{"archive", "", ddl, injected, 0},
		{"partial_ddl", "", phase7DDL([]string{"works", "launches", "works"}), nil, sqlitelib.SQLITE_ERROR},
		{"commit", "", ddl + "PRAGMA defer_foreign_keys=ON; INSERT INTO v9_launch_configs VALUES(-1,'invalid');", nil, sqlitelib.SQLITE_CONSTRAINT_FOREIGNKEY},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.before != "" {
				phase7Exec(t, f.db, tc.before)
			}
			before := phase7Rows(t, f.db, "")
			if tc.want == injected {
				f.s.fault = func(at string) error {
					if at == "publish-backup" {
						return injected
					}
					return nil
				}
			}
			err := phase7Upgrade(t.Context(), f, tc.migration)
			if tc.code != 0 {
				phase7SQLiteError(t, err, tc.code)
				restored, _ := restoreAndRestart(t, newFixture(t), f.zip)
				phase7CheckRows(t, restored.db, "", before)
			} else {
				if !errors.Is(err, tc.want) {
					t.Fatal(err)
				}
				if _, err := os.Stat(f.zip); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("unexpected published archive", err)
				}
			}
			phase7OK(t, f.db.Close())
			reopened := restart(t, f.s)
			phase7Value(t, reopened.db, "PRAGMA user_version", int64(8))
			phase7OK(t, storage.MatchesSchema(t.Context(), reopened.db, 8))
			phase7CheckRows(t, reopened.db, "", before)
			phase7OK(t, storage.SaveAppearance(t.Context(), reopened.db, storage.DefaultAppearance()))
		})
	}
}

func TestPhase7Cutover(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t)
	old := restart(t, f.s)
	phase7Exec(t, old.db, "PRAGMA busy_timeout=0")
	phase7Exec(t, f.db, "PRAGMA busy_timeout=0")
	ddl := phase7DDL(phase7Tables)
	tx, err := old.db.Begin()
	phase7OK(t, err)
	defer tx.Rollback()
	_, err = tx.Exec("UPDATE works SET title='last v8 write' WHERE id=1")
	phase7OK(t, err)
	phase7SQLiteError(t, phase7Upgrade(ctx, f, ddl), sqlitelib.SQLITE_BUSY)
	phase7OK(t, tx.Commit())

	attempts := 0
	f.s.fault = func(at string) error {
		if at == "publish-backup" {
			attempts++
			_, err := old.db.Exec("UPDATE works SET title='late' WHERE id=1")
			phase7SQLiteError(t, err, sqlitelib.SQLITE_BUSY)
		}
		return nil
	}
	phase7OK(t, phase7Upgrade(ctx, f, ddl))
	if attempts != 1 {
		t.Fatal("missed backup conflict")
	}
	_, err = old.db.Exec("UPDATE works SET title='late' WHERE id=1")
	if err == nil || !strings.Contains(err.Error(), "no such table") {
		t.Fatal(err)
	}
	phase7Value(t, f.db, "SELECT title FROM v9_works WHERE id=1", "last v8 write")
	restored, _ := restoreAndRestart(t, newFixture(t), f.zip)
	phase7Value(t, restored.db, "SELECT title FROM works WHERE id=1", "last v8 write")
}
