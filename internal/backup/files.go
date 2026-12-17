package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var errLibraryAlias = errors.New("资料库文件不是独立的普通文件或路径已改变，请检查链接和数据目录。")

func plainDirectory(path string) error {
	info, err := os.Lstat(filepath.Clean(path))
	if err != nil {
		return err
	}
	if !info.IsDir() || reparsePoint(info) {
		return errLibraryAlias
	}
	return nil
}

// SQLite can write or recover a journal during the first open, before we see user_version.
func databaseFiles(path string, allowNew bool) (os.FileInfo, error) {
	if err := plainDirectory(filepath.Dir(path)); err != nil {
		return nil, err
	}
	var db os.FileInfo
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		info, err := privateFile(path + suffix)
		if errors.Is(err, os.ErrNotExist) && (suffix != "" || allowNew) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path)+suffix, err)
		}
		if suffix == "" {
			db = info
		}
	}
	return db, nil
}

func recheckDatabase(path string, original os.FileInfo) error {
	current, err := databaseFiles(path, false)
	if err != nil {
		return err
	}
	if original == nil || !os.SameFile(original, current) {
		return errLibraryAlias
	}
	return nil
}
