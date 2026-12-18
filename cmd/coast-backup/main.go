package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/notice"
)

func run() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	base := filepath.Dir(exe)
	switch len(os.Args) {
	case 1:
		path, err := backup.BackupPortable(base)
		return "已备份当前数据目录，完成文件复制和数据库校验。\n\n" + path + "\n\n需恢复时，将这个日期文件夹拖到「潮鸣备份.exe」。恢复会另建副本，保留当前库。", err
	case 2:
		src, err := filepath.Abs(os.Args[1])
		if err != nil {
			return "", err
		}
		path, err := backup.RecoverPortable(base, src)
		return "已校验并恢复到新目录，当前库保持原样。\n\n" + path + "\n\n关闭其他潮鸣窗口后，可打开新目录中的「潮鸣 Beta.exe」核对内容。", err
	default:
		return "", fmt.Errorf("双击备份，或拖入一个完整备份文件夹以恢复到独立目录。")
	}
}

func main() {
	message, err := run()
	if err != nil {
		notice.Message("操作未完成。请先退出潮鸣，检查备份、目录权限与可用空间。\n\n"+err.Error(), true)
		os.Exit(1)
	}
	notice.Message(message, false)
}
