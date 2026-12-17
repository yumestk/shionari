//go:build darwin || linux

package backup

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func fileLock(f *os.File, exclusive bool) error {
	mode := unix.LOCK_SH
	if exclusive {
		mode = unix.LOCK_EX
	}
	err := unix.Flock(int(f.Fd()), mode|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrBusy
	}
	return err
}

func fileUnlock(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_UN)
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func move(source, destination string, replace bool) error {
	if replace {
		return os.Rename(source, destination)
	}
	return moveNew(source, destination)
}

func reparsePoint(os.FileInfo) bool { return false }

// Closing another descriptor for a live SQLite file can release POSIX record locks.
func privateFile(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errLibraryAlias
	}
	return info, nil
}
