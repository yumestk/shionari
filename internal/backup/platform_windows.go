package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func fileLock(f *os.File, exclusive bool) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrBusy
	}
	return err
}

func fileUnlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &windows.Overlapped{})
}

func syncDir(string) error { return nil } // Names are published with MOVEFILE_WRITE_THROUGH.

func move(source, destination string, replace bool) error {
	from, err := longPath(source)
	if err != nil {
		return err
	}
	to, err := longPath(destination)
	if err != nil {
		return err
	}
	flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
	if replace {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	return windows.MoveFileEx(from, to, flags)
}

func longPath(path string) (*uint16, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	const prefix = `\\?\`
	if !strings.HasPrefix(path, prefix) {
		if strings.HasPrefix(path, `\\`) {
			path = prefix + `UNC\` + path[2:]
		} else {
			path = prefix + path
		}
	}
	return windows.UTF16PtrFromString(path)
}

func checkSpace(root string) error {
	path, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return err
	}
	var free uint64
	if err = windows.GetDiskFreeSpaceEx(path, &free, nil, nil); err != nil {
		return err
	}
	var size uint64
	err = filepath.WalkDir(root, func(_ string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		size += uint64(info.Size()) + 4096
		return nil
	})
	if err != nil {
		return err
	}
	if free < 2*size+(16<<20) {
		return errors.New("初次升级需要分别保留完整备份与日用库，当前磁盘可用空间不足。")
	}
	return nil
}
