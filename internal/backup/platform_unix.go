//go:build darwin || linux

package backup

import (
	"errors"
	"os"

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

func checkSpace(string) error { return nil }
