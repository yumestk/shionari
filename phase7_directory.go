package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func phase7Directory(root string) (string, error) {
	if filepath.IsAbs(root) {
		marker := filepath.Join(root, ".shionari-phase7-qa")
		if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() && info.Size() <= 16 {
			if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) == "synthetic" {
				return filepath.Clean(root), nil
			}
		}
	}
	return "", errors.New("Phase 7 QA 仅可使用绝对路径 SHIONARI_DATA_DIR 指定的合成库。请检查 .shionari-phase7-qa 标记。")
}
