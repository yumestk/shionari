package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func SearchNotes(ctx context.Context, active, query string) (map[string][]string, error) {
	matches := make(map[string][]string)
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return matches, nil
	}
	path := filepath.Join(active, "journal.sqlite")
	if info, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return matches, nil
	} else if err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, errors.New("invalid journal path")
	}
	db, err := open(path, "mode=ro&_pragma=trusted_schema(0)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT work_id || ':' || created, body FROM notes WHERE body <> ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, body string
		if err := rows.Scan(&key, &body); err != nil {
			return nil, err
		}
		body = strings.ToLower(body)
		for _, term := range terms {
			if strings.Contains(body, term) {
				matches[key] = append(matches[key], term)
			}
		}
	}
	return matches, rows.Err()
}
