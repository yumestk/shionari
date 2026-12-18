package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yumestk/shionari/internal/storage"
)

const PortableData = "ShionariData"
const PortableBackups = "ShionariBackups"
const betaState = ".shionari-build"
const previewDir = "CoastLibrary"

var ErrNoLibrary = errors.New("没有找到原来的收藏馆。请将程序放回数据目录旁，再启动。")

type PortableSession struct {
	lock        *os.File
	base, build string
}

type portableManifest struct {
	Format  int
	Created time.Time
	Build   string
	SHA256  map[string]string
}

func FileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func lockPortable(base string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(base, ".shionari-portable"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = fileLock(lock, true); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func (s *PortableSession) Close() error { return s.lock.Close() }

func (s *PortableSession) Ready() error {
	path := filepath.Join(s.base, betaState)
	if raw, err := os.ReadFile(path); err == nil && string(raw) == s.build {
		return nil
	}
	f, err := os.CreateTemp(s.base, ".build-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(s.build)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return move(f.Name(), path, true)
}

func realDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("数据目录异常：%s", path)
	}
	return nil
}

// The portable lock spans startup, the WebView lifetime and shutdown. It is
// independent of the existing v8 admission lock used by ZIP maintenance.
func PreparePortable(base, build string) (*PortableSession, error) {
	lock, err := lockPortable(base)
	if err != nil {
		return nil, err
	}
	s := &PortableSession{lock, base, build}
	if err = s.prepare(); err != nil {
		lock.Close()
		return nil, err
	}
	return s, nil
}

func CanCreatePortable(base string) bool {
	for _, name := range []string{PortableData, previewDir, PortableBackups, betaState, "snapshot.json"} {
		if _, err := os.Lstat(filepath.Join(base, name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func CreatePortable(base, build string) (*PortableSession, error) {
	lock, err := lockPortable(base)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			lock.Close()
		}
	}()
	if !CanCreatePortable(base) {
		return nil, ErrNoLibrary
	}
	tmp, err := os.MkdirTemp(base, ".empty-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	db, err := storage.Open(context.Background(), filepath.Join(tmp, DatabaseName))
	if err != nil {
		return nil, err
	}
	if err = db.Close(); err != nil {
		return nil, err
	}
	if err = move(tmp, filepath.Join(base, PortableData), false); err != nil {
		return nil, err
	}
	ok = true
	return &PortableSession{lock, base, build}, nil
}

func (s *PortableSession) prepare() error {
	if _, err := os.Lstat(filepath.Join(s.base, "snapshot.json")); !os.IsNotExist(err) {
		return errors.New("请勿直接使用备份。请将日期文件夹拖至潮鸣备份工具，先恢复到新目录。")
	}
	base := s.base
	marker, err := os.ReadFile(filepath.Join(base, betaState))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	root := filepath.Join(base, PortableData)
	if err = realDir(root); errors.Is(err, fs.ErrNotExist) {
		if marker != nil {
			return ErrNoLibrary
		}
		old := filepath.Join(base, previewDir)
		if err = realDir(old); err != nil {
			return errors.Join(ErrNoLibrary, err)
		}
		snap, err := snapshot(base, old, "preview-v8")
		if err != nil {
			return err
		}
		if err = restoreSnapshot(snap, root); err != nil {
			return fmt.Errorf("已保留升级前备份 %s。请检查可用空间。%w", snap, err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = portableActive(root); err != nil {
		return err
	}
	if string(marker) == s.build {
		return nil
	}
	_, err = snapshot(base, root, string(marker))
	return err
}

func portableActive(root string) (string, error) {
	dir := root
	record := filepath.Join(root, pointerName)
	if _, err := safeRegular(record); err == nil {
		raw, err := os.ReadFile(record)
		if err != nil {
			return "", err
		}
		name, ok := strings.CutSuffix(string(raw), "\n")
		if !ok || !strings.HasPrefix(name, "gen-") || !lowerHex(strings.TrimPrefix(name, "gen-"), 32) {
			return "", errors.New("无法辨认活动库指针")
		}
		dir = filepath.Join(root, generations, name)
		if err = realDir(filepath.Dir(dir)); err != nil {
			return "", err
		}
		if err = realDir(dir); err != nil {
			return "", err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	info, err := safeRegular(filepath.Join(dir, DatabaseName))
	if err != nil || info.Size() < 100 {
		return "", errors.Join(ErrNoLibrary, err)
	}
	return dir, nil
}

func validatePortable(root string, fromPreview bool) error {
	active, err := portableActive(root)
	if err != nil {
		return err
	}
	for _, name := range []string{DatabaseName, "journal.sqlite"} {
		path := filepath.Join(active, name)
		info, err := safeRegular(path)
		if name != DatabaseName && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Size() < 100 {
			return fmt.Errorf("数据库不完整：%s", name)
		}
		db, err := storage.OpenSnapshot(path)
		if err != nil {
			return err
		}
		defer db.Close()
		var check string
		if err = db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
			return fmt.Errorf("数据库校验失败 %s (%s) %v", name, check, err)
		}
		var n int
		if name == DatabaseName {
			if err = db.QueryRow("PRAGMA user_version").Scan(&n); err != nil || n != 8 {
				return fmt.Errorf("此版本只接受 v8 收藏馆，读到 %d", n)
			}
			if err = db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&n); err != nil || n != 0 {
				return errors.New("收藏馆外键校验失败")
			}
			if err = storage.MatchesSchema(context.Background(), db, 8); err != nil {
				return err
			}
			if fromPreview {
				err = db.QueryRow("SELECT (SELECT count(*) FROM launches)+(SELECT count(*) FROM play_sessions WHERE closed_at_utc_ms IS NULL)").Scan(&n)
				if err == nil && n != 0 {
					return ErrRunning
				}
			}
		} else {
			err = db.QueryRow("SELECT count(*) FROM notes WHERE body IS NULL OR work_id IS NULL OR created IS NULL").Scan(&n)
			if err == nil && n != 0 {
				return errors.New("发现不完整的手记条目")
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyChecked(src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, hash), in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return "", err
	}
	sum, err := FileDigest(dst)
	if err != nil {
		return "", err
	}
	if sum != hex.EncodeToString(hash.Sum(nil)) {
		return "", fmt.Errorf("副本校验失败：%s", dst)
	}
	return sum, nil
}

// An empty destination inventories the staged tree after SQLite recovery.
func clonePortable(src, dst string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == ".shionari-admission" || rel == ".shionari-users" {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("请先检查目录链接：%s", path)
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			if dst == "" {
				return nil
			}
			if rel == "." {
				return realDir(dst)
			}
			return os.Mkdir(target, 0700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("无法复制特殊文件：%s", path)
		}
		var sum string
		if dst == "" {
			sum, err = FileDigest(path)
		} else {
			sum, err = copyChecked(path, target)
		}
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = sum
		return nil
	})
	return files, err
}

func snapshot(base, root, build string) (string, error) {
	if err := realDir(root); err != nil {
		return "", err
	}
	lease, err := OpenLease(root)
	if err != nil {
		return "", err
	}
	defer lease.Close()
	if _, err = lease.Exclusive(); err != nil {
		return "", err
	}
	if _, err = portableActive(root); err != nil {
		return "", err
	}
	if build == "preview-v8" {
		if err = checkSpace(root); err != nil {
			return "", err
		}
	}
	parent := filepath.Join(base, PortableBackups)
	if err = os.Mkdir(parent, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if err = realDir(parent); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".incomplete-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	folder := filepath.Join(tmp, PortableData)
	if err = os.Mkdir(folder, 0700); err != nil {
		return "", err
	}
	_, err = clonePortable(root, folder)
	if err != nil {
		return "", err
	}
	if err = validatePortable(folder, build == "preview-v8"); err != nil {
		return "", err
	}
	if _, err = ActiveDirectory(context.Background(), folder); err != nil {
		return "", err
	}
	files, err := clonePortable(folder, "")
	if err != nil {
		return "", err
	}
	now := time.Now()
	m := portableManifest{1, now, build, files}
	manifest, err := os.OpenFile(filepath.Join(tmp, "snapshot.json"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	err = json.NewEncoder(manifest).Encode(m)
	if err = errors.Join(err, manifest.Sync(), manifest.Close()); err != nil {
		return "", err
	}
	final := filepath.Join(parent, now.Format("20060102-150405")+"-"+strings.TrimPrefix(filepath.Base(tmp), ".incomplete-"))
	if err = move(tmp, final, false); err != nil {
		return "", err
	}
	return final, nil
}

func BackupPortable(base string) (string, error) {
	lock, err := lockPortable(base)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	build, err := os.ReadFile(filepath.Join(base, betaState))
	if err != nil {
		return "", err
	}
	return snapshot(base, filepath.Join(base, PortableData), string(build))
}

func restoreSnapshot(src, dst string) error {
	if err := realDir(src); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(src, "snapshot.json"))
	if err != nil {
		return err
	}
	defer f.Close()
	var manifest portableManifest
	decoder := json.NewDecoder(io.LimitReader(f, 64<<20))
	if err = decoder.Decode(&manifest); err != nil || manifest.Format != 1 || decoder.Decode(new(any)) != io.EOF {
		return errors.New("完整备份清单无效")
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), ".import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	files, err := clonePortable(filepath.Join(src, PortableData), tmp)
	if err != nil {
		return err
	}
	if !maps.Equal(files, manifest.SHA256) {
		return errors.New("备份文件缺失或内容已改变，未恢复")
	}
	if err = validatePortable(tmp, false); err != nil {
		return err
	}
	if _, err = ActiveDirectory(context.Background(), tmp); err != nil {
		return err
	}
	return move(tmp, dst, false)
}

// Recover beside the live collection. Never replace a newer save with an older one.
func RecoverPortable(base, src string) (string, error) {
	if err := realDir(filepath.Join(base, PortableBackups)); err != nil {
		return "", err
	}
	if !strings.EqualFold(filepath.Clean(filepath.Dir(src)), filepath.Join(base, PortableBackups)) || strings.HasPrefix(filepath.Base(src), ".") {
		return "", errors.New("请拖入 ShionariBackups 内按日期命名的完整备份文件夹")
	}
	tmp, err := os.MkdirTemp(base, ".restore-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err = restoreSnapshot(src, filepath.Join(tmp, PortableData)); err != nil {
		return "", err
	}
	for _, name := range []string{"潮鸣 Beta.exe", "潮鸣备份.exe"} {
		if _, err = copyChecked(filepath.Join(base, name), filepath.Join(tmp, name)); err != nil {
			return "", err
		}
	}
	digest, err := FileDigest(filepath.Join(tmp, "潮鸣 Beta.exe"))
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(tmp, betaState), []byte(digest), 0600); err != nil {
		return "", err
	}
	dst := filepath.Join(base, "恢复-"+time.Now().Format("20060102-150405")+"-"+strings.TrimPrefix(filepath.Base(tmp), ".restore-"))
	if err = move(tmp, dst, false); err != nil {
		return "", err
	}
	return dst, nil
}
