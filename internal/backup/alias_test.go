package backup

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testAliases(t *testing.T, run func(*testing.T, func(string, string) error)) {
	t.Helper()
	t.Run("hardlink", func(t *testing.T) { run(t, os.Link) })
	if runtime.GOOS != "windows" {
		t.Run("symlink", func(t *testing.T) { run(t, os.Symlink) })
	}
}

func TestLibraryAliasBeforeOpen(t *testing.T) {
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		t.Run(DatabaseName+suffix, func(t *testing.T) {
			testAliases(t, func(t *testing.T, link func(string, string) error) {
				owner := newFixture(t)
				other := newFixture(t)
				phase7OK(t, other.db.Close())
				path := filepath.Join(other.s.Root, DatabaseName+suffix)
				if suffix == "" {
					phase7OK(t, os.Rename(path, path+".original"))
				}
				phase7OK(t, link(filepath.Join(owner.s.Root, DatabaseName), path))
				lease, err := OpenLease(other.s.Root)
				phase7OK(t, err)
				defer lease.Close()
				if db, err := other.s.OpenLibrary(t.Context(), lease); db != nil || !errors.Is(err, errLibraryAlias) {
					if db != nil {
						db.Close()
					}
					t.Fatal("expected alias refusal before SQLite open", err)
				}
				if _, err := os.Lstat(path); err != nil {
					t.Fatal("SQLite touched the alias before refusal", err)
				}
			})
		})
	}
}

func TestBackupRejectsDatabaseAlias(t *testing.T) {
	f := newFixture(t)
	dst, err := f.s.ProbeDestination(f.zip)
	phase7OK(t, err)
	f.s.fault = func(at string) error {
		if at == "snapshot" {
			return os.Link(filepath.Join(f.s.Active, DatabaseName), filepath.Join(t.TempDir(), "alias"))
		}
		return nil
	}
	if _, err := f.s.Create(t.Context(), f.db, dst, false); err == nil {
		t.Fatal("published a backup from an aliased database")
	}
	if _, err := os.Lstat(dst.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected backup", err)
	}
}

func TestSnapshotMigrationRejectsAlias(t *testing.T) {
	testAliases(t, func(t *testing.T, link func(string, string) error) {
		f := newFixture(t)
		source := legacyBackup(t)
		root := t.TempDir()
		_, err := inspectZIP(t.Context(), source, root)
		phase7OK(t, err)
		original := filepath.Join(root, DatabaseName)
		requireUnchanged(t, original)
		injected := false
		f.s.fault = func(at string) error {
			if at != "migrate-stage" {
				return nil
			}
			folders, err := os.ReadDir(filepath.Join(f.s.Root, stagingDir))
			phase7OK(t, err)
			if len(folders) != 1 {
				t.Fatal("expected one stage")
			}
			stage := filepath.Join(f.s.Root, stagingDir, folders[0].Name(), DatabaseName)
			phase7OK(t, os.Rename(stage, stage+".old"))
			injected = true
			return link(original, stage)
		}
		if _, err := f.s.Preview(t.Context(), source); !errors.Is(err, errLibraryAlias) || !injected {
			t.Fatal("expected stage refusal", err)
		}
	})
}

func TestActiveGenerationCannotAcquireSeparateLease(t *testing.T) {
	f := newFixture(t)
	create(t, f, false)
	active, _ := restoreAndRestart(t, f, f.zip)
	lease, err := OpenLease(active.s.Root)
	phase7OK(t, err)
	defer lease.Close()
	if separate, err := OpenLease(active.s.Active); separate != nil || !errors.Is(err, errLibraryAlias) {
		if separate != nil {
			separate.Close()
		}
		t.Fatal("generation admitted a second lock namespace", err)
	}
}
