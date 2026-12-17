package backup

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"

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

func phase7Rows(t *testing.T, db *sql.DB, prefix string) map[string][][]any {
	t.Helper()
	result := make(map[string][][]any)
	read := func(name, query string, args ...any) {
		rows, err := db.Query(query, args...)
		phase7OK(t, err)
		defer rows.Close()
		columns, err := rows.Columns()
		phase7OK(t, err)
		for rows.Next() {
			row, dest := make([]any, len(columns)), make([]any, len(columns))
			for i := range row {
				dest[i] = &row[i]
			}
			phase7OK(t, rows.Scan(dest...))
			result[name] = append(result[name], row)
		}
		phase7OK(t, rows.Err())
	}
	for _, name := range phase7Tables {
		read(name, "SELECT * FROM "+prefix+name+" ORDER BY 1,2")
	}
	read("sqlite_sequence", "SELECT substr(name,?),seq FROM sqlite_sequence ORDER BY name", len(prefix)+1)
	return result
}

func phase7CheckRows(t *testing.T, db *sql.DB, prefix string, want map[string][][]any) {
	t.Helper()
	phase7Value(t, db, "PRAGMA integrity_check", "ok")
	phase7Value(t, db, "SELECT count(*) FROM pragma_foreign_key_check", int64(0))
	got := phase7Rows(t, db, prefix)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changed rows\ngot %v\nwant %v", got, want)
	}
}
