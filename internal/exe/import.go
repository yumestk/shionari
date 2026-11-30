package exe

import (
	"encoding/binary"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Hints struct {
	Path      string `json:"path"`
	FileName  string `json:"fileName"`
	Directory string `json:"directory"`
	Query     string `json:"query"`
}

func Inspect(source, platform string) (Hints, error) {
	if !strings.EqualFold(path.Ext(strings.ReplaceAll(source, "\\", "/")), ".exe") || strings.ContainsRune(source, 0) {
		return Hints{}, errors.New("请选择单个 .exe 文件。")
	}
	if platform == "windows" {
		if !filepath.IsAbs(source) || strings.HasPrefix(source, `\\.\`) ||
			strings.HasPrefix(strings.ToUpper(source), `\\?\GLOBALROOT\`) {
			return Hints{}, errors.New("请选择有效的 Windows EXE 完整路径。")
		}
		if err := checkPE(source); err != nil {
			return Hints{}, err
		}
	}
	// Splitting solely for hints also accepts Windows text on macOS.
	slash := strings.ReplaceAll(source, "\\", "/")
	file, folder := path.Base(slash), path.Base(path.Dir(slash))
	dir, stem := clean(folder), clean(strings.TrimSuffix(file, path.Ext(file)))
	query := dir
	if !useful(query) {
		query = stem
	}
	if !useful(query) {
		query = ""
	}
	return Hints{Path: source, FileName: file, Directory: folder, Query: query}, nil
}

func clean(value string) string {
	value = strings.NewReplacer("_", " ", "　", " ").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func useful(value string) bool {
	switch strings.ToLower(value) {
	case ".", "/", "", "game", "games", "start", "launcher", "launch", "setup", "install", "bin", "exe", "program files", "downloads", "desktop", "windows":
		return false
	default:
		return !strings.Contains(value, ":")
	}
}

func checkPE(source string) error {
	missing := errors.New("EXE 不存在或无法读取。请选择可访问的本地文件。")
	invalid := errors.New("所选文件不是可识别的 Windows EXE。")
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return missing
	}
	f, err := os.Open(source)
	if err != nil {
		return missing
	}
	defer f.Close()
	var dos [64]byte
	if _, err := f.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return invalid
	}
	offset := int64(binary.LittleEndian.Uint32(dos[60:]))
	var header [26]byte
	if offset < 64 || offset > info.Size()-int64(len(header)) {
		return invalid
	}
	if _, err := f.ReadAt(header[:], offset); err != nil || string(header[:4]) != "PE\x00\x00" {
		return invalid
	}
	characteristics := binary.LittleEndian.Uint16(header[22:])
	optionalSize := int64(binary.LittleEndian.Uint16(header[20:]))
	magic := binary.LittleEndian.Uint16(header[24:])
	if characteristics&0x0002 == 0 || characteristics&0x2000 != 0 ||
		optionalSize < 2 || optionalSize > info.Size()-offset-24 ||
		(magic != 0x10b && magic != 0x20b) {
		return invalid
	}
	return nil
}

func SamePath(a, b, platform string) bool {
	if a == b {
		return a != ""
	}
	if platform != "windows" || !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	first, firstErr := os.Stat(a)
	second, secondErr := os.Stat(b)
	if firstErr == nil && secondErr == nil && os.SameFile(first, second) {
		return true
	}
	return strings.EqualFold(windowsCompare(a), windowsCompare(b))
}

func windowsCompare(value string) string {
	value = strings.ReplaceAll(value, "/", "\\")
	upper := strings.ToUpper(value)
	if strings.HasPrefix(upper, `\\?\UNC\`) {
		value = `\\` + value[8:]
	} else if strings.HasPrefix(upper, `\\?\`) {
		value = value[4:]
	}
	return filepath.Clean(value)
}
