package backup

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"

	"github.com/yumestk/shionari/internal/storage"
)

func (s Store) OpenLibrary(ctx context.Context, lease *Lease) (*sql.DB, error) {
	path := filepath.Join(s.Active, DatabaseName)
	if !storage.Phase7 {
		return storage.Open(ctx, path)
	}
	if lease == nil || !lease.Valid() || lease.gate.Name() != filepath.Join(s.Root, ".shionari-admission") {
		return nil, ErrBusy
	}
	active, err := lease.ResolveActive(ctx, s.Root)
	if err != nil {
		return nil, err
	}
	if active != s.Active {
		return nil, ErrBusy
	}
	db, err := storage.Open(ctx, path)
	if !errors.Is(err, storage.ErrUpgradeRequired) {
		return db, err
	}
	release, err := lease.Exclusive()
	if err != nil {
		return nil, err
	}
	db, err = s.upgrade(ctx, path)
	if unlockErr := release(false); unlockErr != nil {
		if db != nil {
			db.Close()
		}
		return nil, errors.Join(err, unlockErr)
	}
	return db, err
}

func (s Store) upgrade(ctx context.Context, path string) (*sql.DB, error) {
	active, err := ActiveDirectory(ctx, s.Root)
	if err != nil {
		return nil, err
	}
	if active != s.Active {
		return nil, ErrBusy
	}
	return storage.UpgradeLibrary(ctx, path, func(tx *sql.Tx, version int) error {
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
		return s.point("before-upgrade")
	})
}
