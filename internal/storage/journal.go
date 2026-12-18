package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
)

var ErrNoteConflict = errors.New("note has changed")

func Journal(ctx context.Context, active, id string, created int64, expected, next *string) (string, error) {
	path := filepath.Join(active, "journal.sqlite")
	if info, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if next == nil {
			return "", nil
		}
	} else if err != nil {
		return "", err
	} else if !info.Mode().IsRegular() {
		return "", errors.New("invalid journal path")
	}
	opts := "mode=ro&_pragma=trusted_schema(0)&_pragma=busy_timeout(5000)"
	if next != nil {
		opts = "_pragma=trusted_schema(0)&_pragma=busy_timeout(5000)&_txlock=immediate"
	}
	db, err := open(path, opts)
	if err != nil {
		return "", err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if next != nil {
		if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS notes (
    work_id INTEGER NOT NULL, created INTEGER NOT NULL, body TEXT NOT NULL,
    PRIMARY KEY(work_id,created)) STRICT`); err != nil {
			return "", err
		}
	}
	var current string
	err = tx.QueryRowContext(ctx, "SELECT body FROM notes WHERE work_id=? AND created=?", id, created).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if next == nil {
		return current, nil
	}
	if current != *next {
		if expected == nil || current != *expected {
			return "", ErrNoteConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO notes VALUES(?,?,?) ON CONFLICT(work_id,created) DO UPDATE SET body=excluded.body`, id, created, *next)
		if err != nil {
			return "", err
		}
	}
	return *next, tx.Commit()
}
