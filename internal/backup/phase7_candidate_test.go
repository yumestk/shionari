//go:build phase7qa

package backup

import (
	"database/sql"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yumestk/shionari/internal/storage"
	sqlitelib "modernc.org/sqlite/lib"
)

func historicalStore(t *testing.T, name string) Store {
	t.Helper()
	data, err := historicalZIPs.ReadFile("testdata/" + name + ".zip")
	phase7OK(t, err)
	archive := filepath.Join(t.TempDir(), "history.zip")
	phase7OK(t, os.WriteFile(archive, data, 0600))
	root := t.TempDir()
	_, err = inspectZIP(t.Context(), archive, root)
	phase7OK(t, err)
	return Store{Root: root, Active: root, Version: "0.1.0-qa"}
}

func legacyConnection(t *testing.T, s Store) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(s.Active, DatabaseName))
	phase7OK(t, err)
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	phase7Exec(t, db, "PRAGMA foreign_keys=ON; PRAGMA busy_timeout=0")
	return db
}

func rollbackArchive(t *testing.T, s Store, version int) string {
	t.Helper()
	dir := filepath.Join(s.Root, rollbacksDir)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("expected one rollback archive", entries, err)
	}
	path := filepath.Join(dir, entries[0].Name())
	m, err := inspectZIP(t.Context(), path, "")
	if err != nil || m.SchemaVersion != version {
		t.Fatal(m, err)
	}
	return path
}

func TestPhase7History(t *testing.T) {
	for _, name := range []string{"v7-lf", "v7-crlf", "v8-lf", "v8-crlf"} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			s := historicalStore(t, name)
			version := int(name[1] - '0')
			var original map[string][][]any
			if version == 8 {
				original = phase7Rows(t, legacyConnection(t, s), "")
			}
			f := restart(t, s)
			checkHistory(t, f, name[:2])
			phase7Value(t, f.db, "PRAGMA user_version", int64(9))
			if version == 8 {
				phase7CheckRows(t, f.db, prefix, original)
			}
			rollback := rollbackArchive(t, s, version)
			before := phase7Rows(t, f.db, prefix)
			recovered, _ := restoreAndRestart(t, newFixture(t), rollback)
			checkHistory(t, recovered, name[:2])
			phase7CheckRows(t, recovered.db, prefix, before)

			phase7Exec(t, f.db, `INSERT INTO v9_play_sessions VALUES('new',1,'test',7,8,1000,6000,6000,'job_empty',1);
				INSERT INTO v9_play_spans VALUES('new',1,1000,5000);
				INSERT INTO v9_manual_play_records VALUES(900,1,'2026-01-01',60000);
				DELETE FROM v9_manual_play_records WHERE id=900`)
			after := phase7Rows(t, f.db, prefix)
			phase7OK(t, f.db.Close())
			f = restart(t, s)
			phase7CheckRows(t, f.db, prefix, after)
			rollbackArchive(t, s, version)
			dst, err := s.ProbeDestination(filepath.Join(t.TempDir(), "native.zip"))
			phase7OK(t, err)
			f.zip = dst.Path
			create(t, f, false)
			m, err := inspectZIP(ctx, f.zip, "")
			if err != nil || m.SchemaVersion != 9 {
				t.Fatal(m, err)
			}
			reverted, undo := restoreAndRestart(t, f, rollback)
			phase7CheckRows(t, reverted.db, prefix, before)
			restored, _ := restoreAndRestart(t, reverted, undo)
			phase7CheckRows(t, restored.db, prefix, after)
			native, _ := restoreAndRestart(t, newFixture(t), f.zip)
			phase7CheckRows(t, native.db, prefix, after)
			phase7Value(t, native.db, "SELECT seq FROM sqlite_sequence WHERE name='v9_manual_play_records'", int64(900))
			phase7Value(t, native.db, "SELECT sum(credited_ms) FROM v9_play_spans WHERE session_id='new'", int64(5000))
			if dir := os.Getenv("SHIONARI_TEST_INTERCHANGE"); dir != "" {
				copyTestArchive(t, rollback, filepath.Join(dir, name+".zip"))
				copyTestArchive(t, f.zip, filepath.Join(dir, "native-"+name+".zip"))
			}
		})
	}
}

func copyTestArchive(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	phase7OK(t, err)
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	phase7OK(t, err)
	_, err = f.Write(data)
	phase7OK(t, errors.Join(err, f.Close()))
}

func TestPhase7Cutover(t *testing.T) {
	ctx := t.Context()
	s := historicalStore(t, "v8-lf")
	lease, err := OpenLease(s.Root)
	phase7OK(t, err)
	defer lease.Close()
	if db, err := storage.Open(ctx, filepath.Join(s.Root, DatabaseName)); db != nil || !errors.Is(err, storage.ErrUpgradeRequired) {
		t.Fatal("unguarded open", db, err)
	}
	peer, err := OpenLease(s.Root)
	phase7OK(t, err)
	if db, err := s.OpenLibrary(ctx, lease); db != nil || !errors.Is(err, ErrBusy) {
		t.Fatal("peer admitted an upgrade", db, err)
	}
	phase7OK(t, peer.Close())
	old := legacyConnection(t, s)
	phase7Value(t, old, "PRAGMA user_version", int64(8))
	phase7Exec(t, old, "CREATE TEMP TABLE marker AS SELECT 8 AS original")
	stmt, err := old.Prepare("UPDATE works SET title=? WHERE id=1")
	phase7OK(t, err)
	defer stmt.Close()
	_, err = stmt.Exec("last v8 write")
	phase7OK(t, err)
	seen := false
	s.fault = func(at string) error {
		if at == "publish-backup" {
			seen = true
			_, err := stmt.Exec("late")
			phase7SQLiteError(t, err, sqlitelib.SQLITE_BUSY)
			if other, err := OpenLease(s.Root); other != nil || !errors.Is(err, ErrBusy) {
				t.Fatal("lease lost", err)
			}
		}
		return nil
	}
	db, err := s.OpenLibrary(ctx, lease)
	phase7OK(t, err)
	defer db.Close()
	if !seen {
		t.Fatal("no rollback publication")
	}
	phase7Value(t, old, "SELECT original FROM temp.marker", int64(8))
	phase7Value(t, old, "PRAGMA user_version", int64(9))
	_, err = stmt.Exec("late")
	if err == nil || !strings.Contains(err.Error(), "no such table") {
		t.Fatal(err)
	}
	for _, name := range phase7Tables {
		if _, err := old.Exec("DELETE FROM " + name); err == nil || !strings.Contains(err.Error(), "no such table") {
			t.Fatal(name, err)
		}
	}
	phase7Value(t, db, "SELECT title FROM v9_works WHERE id=1", "last v8 write")
	restored, _ := restoreAndRestart(t, newFixture(t), rollbackArchive(t, s, 8))
	phase7Value(t, restored.db, "SELECT title FROM v9_works WHERE id=1", "last v8 write")
	peer, err = OpenLease(s.Root)
	phase7OK(t, err)
	defer peer.Close()
	second, err := s.OpenLibrary(ctx, peer)
	phase7OK(t, err)
	defer second.Close()
	rollbackArchive(t, s, 8)
}

func TestPhase7UpgradeRollback(t *testing.T) {
	injected := errors.New("upgrade failure")
	for _, tc := range []struct {
		name, sql, fault string
		want             error
	}{
		{"occupied", "INSERT INTO launches VALUES(1,lower(hex(randomblob(16))),'starting',1,1,0,0)", "", ErrRunning},
		{"orphan", "UPDATE play_sessions SET closed_at_utc_ms=NULL,end_reason=NULL", "", ErrRunning},
		{"schema", "CREATE TRIGGER extras AFTER INSERT ON works BEGIN SELECT 1; END", "", nil},
		{"archive", "", "publish-backup", injected},
		{"after_archive", "", "before-upgrade", injected},
		{"commit", "", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s := historicalStore(t, "v8-crlf")
			old := legacyConnection(t, s)
			if tc.sql != "" {
				phase7Exec(t, old, tc.sql)
			}
			before := phase7Rows(t, old, "")
			lease, err := OpenLease(s.Root)
			phase7OK(t, err)
			defer lease.Close()
			s.fault = func(at string) error {
				if at == tc.fault {
					return injected
				}
				return nil
			}
			if tc.name == "commit" {
				phase7Exec(t, old, "BEGIN; SELECT id FROM works")
			}
			db, err := s.OpenLibrary(ctx, lease)
			if db != nil || err == nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("unexpected result", db, err)
			}
			if tc.name == "commit" {
				phase7Exec(t, old, "ROLLBACK")
				phase7SQLiteError(t, err, sqlitelib.SQLITE_BUSY)
			}
			if tc.name == "schema" && !strings.Contains(err.Error(), "不一致") {
				t.Fatal(err)
			}
			phase7OK(t, old.Close())
			fresh := legacyConnection(t, s)
			phase7Value(t, fresh, "PRAGMA user_version", int64(8))
			phase7CheckRows(t, fresh, "", before)
			if tc.name != "schema" {
				phase7OK(t, storage.MatchesSchema(ctx, fresh, 8))
			}
			if tc.name == "commit" || tc.name == "after_archive" {
				restored, _ := restoreAndRestart(t, newFixture(t), rollbackArchive(t, s, 8))
				phase7CheckRows(t, restored.db, prefix, before)
			} else if entries, err := os.ReadDir(filepath.Join(s.Root, rollbacksDir)); len(entries) != 0 || err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unexpected rollback", entries, err)
			}
			phase7Exec(t, fresh, "UPDATE works SET title='still writable' WHERE id=1")
		})
	}
}

func TestPhase7OpenBoundaries(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	s := Store{Root: root, Active: root, Version: "0.1.0-qa"}
	lease, err := OpenLease(root)
	phase7OK(t, err)
	defer lease.Close()
	other := historicalStore(t, "v8-lf")
	if db, err := other.OpenLibrary(ctx, lease); db != nil || !errors.Is(err, ErrBusy) {
		t.Fatal("wrong lease admitted", db, err)
	}
	stale := s
	stale.Active = other.Active
	if db, err := stale.OpenLibrary(ctx, lease); db != nil || !errors.Is(err, ErrBusy) {
		t.Fatal("stale active directory admitted", db, err)
	}
	db, err := s.OpenLibrary(ctx, lease)
	phase7OK(t, err)
	phase7Value(t, db, "PRAGMA user_version", int64(9))
	phase7OK(t, storage.MatchesSchema(ctx, db, 9))
	phase7OK(t, db.Close())
	if _, err := os.Stat(filepath.Join(root, rollbacksDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected new-library backup", err)
	}
	phase7Value(t, legacyConnection(t, other), "PRAGMA user_version", int64(8))
}

func TestPhase7PreZIPHistory(t *testing.T) {
	s := historicalStore(t, "v7-lf")
	old := legacyConnection(t, s)
	phase7Exec(t, old, "DROP TABLE appearance_preferences; PRAGMA user_version=6")
	phase7OK(t, storage.MatchesSchema(t.Context(), old, 6))
	f := restart(t, s)
	checkHistory(t, f, "v7")
	restored, _ := restoreAndRestart(t, newFixture(t), rollbackArchive(t, s, 8))
	phase7CheckRows(t, restored.db, prefix, phase7Rows(t, f.db, prefix))
}

func TestPhase7RejectTransientAuthority(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	items := readZIP(t, f.zip)
	patchDB(t, items, `INSERT INTO v9_launches VALUES(1,lower(hex(randomblob(16))),'running',1,2,3,4,1,1,100,3,4,'game.exe','scope')`)
	path := filepath.Join(t.TempDir(), "transient.zip")
	writeZIP(t, path, items)
	if _, err := f.s.Preview(t.Context(), path); err == nil || !strings.Contains(err.Error(), "运行中") {
		t.Fatal("expected transient authority rejection", err)
	}
}

func TestPhase7UpgradeRejectsAliases(t *testing.T) {
	for _, at := range []string{"initial", "exclusive", "exclusive-db", "snapshot", "before-upgrade", "copy"} {
		t.Run(at, func(t *testing.T) {
			run := func(t *testing.T, link func(string, string) error) {
				a, b := historicalStore(t, "v8-lf"), historicalStore(t, "v8-lf")
				owner, err := OpenLease(a.Root)
				phase7OK(t, err)
				defer owner.Close()
				old := legacyConnection(t, a)
				phase7Value(t, old, "PRAGMA user_version", int64(8))
				phase7Exec(t, old, "UPDATE works SET title='owner' WHERE id=1")
				lease, err := OpenLease(b.Root)
				phase7OK(t, err)
				defer lease.Close()
				path := filepath.Join(b.Root, DatabaseName)
				hit := false
				b.fault = func(point string) error {
					if point != at && !(point == "exclusive" && at == "exclusive-db") {
						return nil
					}
					hit = true
					if at == "initial" || at == "exclusive-db" {
						phase7OK(t, os.Rename(path, path+".original"))
						return link(filepath.Join(a.Root, DatabaseName), path)
					}
					return link(filepath.Join(a.Root, DatabaseName), path+"-journal")
				}
				if at == "copy" {
					data, err := os.ReadFile(filepath.Join(a.Root, DatabaseName))
					phase7OK(t, err)
					phase7OK(t, os.WriteFile(path, data, 0600))
				}
				if at == "initial" {
					phase7OK(t, b.point("initial"))
				}
				db, err := b.OpenLibrary(t.Context(), lease)
				if db != nil {
					defer db.Close()
				}
				phase7Value(t, old, "PRAGMA user_version", int64(8))
				phase7Value(t, old, "SELECT title FROM works WHERE id=1", "owner")
				if at == "copy" {
					phase7OK(t, err)
					phase7Value(t, db, "PRAGMA user_version", int64(9))
					phase7Value(t, db, "SELECT title FROM v9_works WHERE id=1", "owner")
					rollbackArchive(t, b, 8)
					return
				}
				if !hit || db != nil || !errors.Is(err, errLibraryAlias) {
					t.Fatal("expected alias refusal", hit, db, err)
				}
				if at != "before-upgrade" {
					if entries, _ := os.ReadDir(filepath.Join(b.Root, rollbacksDir)); len(entries) > 0 {
						t.Fatal("published rollback from alias")
					}
				}
			}
			if at == "copy" {
				run(t, nil)
			} else {
				testAliases(t, run)
			}
		})
	}
}

// Leave both SQLite and the lease open. Reopening the same files in the
// parent must observe one complete generation and a restorable old archive.
func TestPhase7UpgradeProcessExit(t *testing.T) {
	const abruptExit = 73
	if args := flag.Args(); len(args) == 3 && args[0] == "phase7-upgrade" {
		s := Store{Root: args[1], Active: args[1], Version: "0.1.0-qa"}
		lease, err := OpenLease(s.Root)
		phase7OK(t, err)
		s.fault = func(at string) error {
			if at == "before-upgrade" && args[2] == "after-zip" {
				os.Exit(abruptExit)
			}
			return nil
		}
		_, err = s.OpenLibrary(t.Context(), lease)
		phase7OK(t, err)
		if args[2] == "after-commit" {
			os.Exit(abruptExit)
		}
		t.Fatal("missed exit point")
	}
	for _, step := range []string{"after-zip", "after-commit"} {
		t.Run(step, func(t *testing.T) {
			s := historicalStore(t, "v8-crlf")
			old := legacyConnection(t, s)
			before := phase7Rows(t, old, "")
			phase7OK(t, old.Close())
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPhase7UpgradeProcessExit$", "--", "phase7-upgrade", s.Root, step)
			out, err := cmd.CombinedOutput()
			if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != abruptExit {
				t.Fatalf("unexpected migration process exit: %s %v", out, err)
			}
			version, tablePrefix := int64(8), ""
			if step == "after-commit" {
				version, tablePrefix = 9, prefix
			}
			reopened := legacyConnection(t, s)
			phase7Value(t, reopened, "PRAGMA user_version", version)
			phase7CheckRows(t, reopened, tablePrefix, before)
			phase7OK(t, reopened.Close())
			restored, _ := restoreAndRestart(t, newFixture(t), rollbackArchive(t, s, 8))
			phase7CheckRows(t, restored.db, prefix, before)
			retry := restart(t, s)
			phase7CheckRows(t, retry.db, prefix, before)
		})
	}
}
