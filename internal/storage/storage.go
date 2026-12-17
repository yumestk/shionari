package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001_create_works.sql
var createWorks string

//go:embed migrations/002_library_details.sql
var libraryDetails string

//go:embed migrations/003_vndb_metadata.sql
var vndbMetadata string

//go:embed migrations/004_launches.sql
var launches string

//go:embed migrations/005_play_sessions.sql
var playSessions string

//go:embed migrations/006_work_background.sql
var workBackground string

//go:embed migrations/007_appearance.sql
var appearancePreferences string

//go:embed migrations/008_personal_archive.sql
var personalArchive string

var migrations = []string{createWorks, libraryDetails, vndbMetadata, launches, playSessions, workBackground, appearancePreferences, personalArchive}

func SchemaVersion() int { return len(migrations) }

func OpenReadOnly(path string) (*sql.DB, error) {
	return open(path, "mode=ro&_pragma=trusted_schema(0)&_pragma=busy_timeout(5000)")
}

func OpenImmutable(path string) (*sql.DB, error) {
	return open(path, "mode=ro&immutable=1&_pragma=trusted_schema(0)")
}

func open(path, options string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	dsn := url.URL{
		Scheme:   "file",
		Path:     uriPath,
		RawQuery: options,
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

var ErrUpgradeRequired = errors.New("旧版资料库需要在独占维护期间备份后升级。")

const writeOptions = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"

func Open(ctx context.Context, path string) (*sql.DB, error) {
	return openLibrary(ctx, path, writeOptions, nil)
}

// UpgradeLibrary reopens an existing library under the caller's exclusive lease.
// The backup runs inside the same immediate transaction as the schema change.
func UpgradeLibrary(ctx context.Context, path string, backup func(*sql.Tx, int) error) (*sql.DB, error) {
	return openLibrary(ctx, path, "mode=rw&"+writeOptions, backup)
}

func openLibrary(ctx context.Context, path, options string, backup func(*sql.Tx, int) error) (*sql.DB, error) {
	db, err := open(path, options)
	if err != nil {
		return nil, err
	}
	if err := migrateLibrary(ctx, db, SchemaVersion(), true, backup); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB, target int) error {
	return migrateLibrary(ctx, db, target, false, nil)
}

func migrateLibrary(ctx context.Context, db *sql.DB, target int, live bool, backup func(*sql.Tx, int) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > target {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	if Phase7 && live {
		switch {
		case version == 0:
			var occupied bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema)").Scan(&occupied); err != nil {
				return err
			}
			if occupied || backup != nil {
				return errors.New("无法识别原资料库，已停止升级。")
			}
		case version < target:
			if backup == nil {
				return ErrUpgradeRequired
			}
			if err := matchesSchema(ctx, tx, version); err != nil {
				return err
			}
			if err := backup(tx, version); err != nil {
				return err
			}
		}
	}
	for version < target {
		if _, err := tx.ExecContext(ctx, migrations[version]); err != nil {
			return fmt.Errorf("apply schema version %d: %w", version+1, err)
		}
		version++
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			return err
		}
	}
	if Phase7 && live {
		if err := matchesSchema(ctx, tx, target); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MigrateSnapshot updates a previously validated, isolated database. mode=rw
// prevents creating a replacement if the staging file has gone missing.
func MigrateSnapshot(ctx context.Context, path string) error {
	return migrateSnapshot(ctx, path, SchemaVersion())
}

// PrepareRollbackSnapshot makes an isolated pre-v7 copy readable by W1's ZIP importer.
func PrepareRollbackSnapshot(ctx context.Context, path string) error {
	return migrateSnapshot(ctx, path, 8)
}

func migrateSnapshot(ctx context.Context, path string, target int) error {
	db, err := open(path, "mode=rw&_pragma=foreign_keys(1)&_pragma=trusted_schema(0)&_txlock=immediate")
	if err != nil {
		return err
	}
	return errors.Join(migrate(ctx, db, target), db.Close())
}
