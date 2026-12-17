package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"github.com/yumestk/shionari/internal/storage"
)

func (s Store) OpenLibrary(ctx context.Context, lease *Lease) (*sql.DB, error) {
	path := filepath.Join(s.Active, DatabaseName)
	if storage.Phase7 {
		if !lease.covers(s.Root) {
			return nil, ErrBusy
		}
		active, err := lease.ResolveActive(ctx, s.Root)
		if err != nil {
			return nil, err
		}
		if active != s.Active {
			return nil, ErrBusy
		}
	}
	original, err := databaseFiles(path, true)
	if err != nil {
		return nil, err
	}
	db, err := storage.Open(ctx, path)
	if !storage.Phase7 || !errors.Is(err, storage.ErrUpgradeRequired) {
		return db, err
	}
	release, err := lease.Exclusive()
	if err != nil {
		return nil, err
	}
	db, err = s.upgrade(ctx, lease, path, original)
	if unlockErr := release(false); unlockErr != nil {
		if db != nil {
			db.Close()
		}
		return nil, errors.Join(err, unlockErr)
	}
	return db, err
}

func (s Store) upgrade(ctx context.Context, lease *Lease, path string, original os.FileInfo) (*sql.DB, error) {
	if err := s.point("exclusive"); err != nil {
		return nil, err
	}
	if !lease.covers(s.Root) {
		return nil, ErrBusy
	}
	active, err := ActiveDirectory(ctx, s.Root)
	if err != nil {
		return nil, err
	}
	if active != s.Active {
		return nil, ErrBusy
	}
	if err := recheckDatabase(path, original); err != nil {
		return nil, err
	}
	return storage.UpgradeLibrary(ctx, path, func(tx *sql.Tx, version int) error {
		if err := recheckDatabase(path, original); err != nil {
			return err
		}
		if _, err := checkIdleAt(ctx, tx, version); err != nil {
			return err
		}
		dir, err := s.folder(rollbacksDir)
		if err != nil {
			return err
		}
		dst := Destination{Path: filepath.Join(dir, "Shionari-Before-v9-"+randomID()+".zip")}
		checkpoint, err := s.snapshotVersion(ctx, tx, dst, false, version)
		if err != nil {
			return err
		}
		if checkpoint.Warning != "" {
			return errors.New(checkpoint.Warning)
		}
		if err := s.point("before-upgrade"); err != nil {
			return err
		}
		if !lease.covers(s.Root) {
			return ErrBusy
		}
		if err := plainDirectory(dir); err != nil {
			return err
		}
		if _, err := privateFile(checkpoint.Path); err != nil {
			return err
		}
		return recheckDatabase(path, original)
	})
}
