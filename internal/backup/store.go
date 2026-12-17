package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yumestk/shionari/internal/storage"
)

const (
	pointerName  = ".shionari-active"
	generations  = ".shionari-libraries"
	stagingDir   = ".shionari-staging"
	rollbacksDir = ".shionari-rollbacks"
)

type Store struct {
	Root, Active, Version string
	fault                 func(string) error // Deterministic failure and real process exits in tests.
}

type Stage struct {
	Manifest Manifest
	dir      string
}

func (s *Stage) Close() error {
	return os.RemoveAll(s.dir)
}

type Destination struct {
	Path     string
	original os.FileInfo
}

func (d Destination) Exists() bool { return d.original != nil }

type Result struct {
	Path    string `json:"path"`
	Warning string `json:"warning,omitempty"`
}

type RestoreResult struct {
	RollbackPath string `json:"rollbackPath"`
	Warning      string `json:"warning,omitempty"`
}

func ActiveDirectory(ctx context.Context, root string) (string, error) {
	pointer := filepath.Join(root, pointerName)
	info, err := safeRegular(pointer)
	if errors.Is(err, os.ErrNotExist) {
		// A ready record proves a restore was committed and subsequently opened.
		// Orphaned pending records can also come from a pre-commit crash.
		list, listErr := os.ReadDir(filepath.Join(root, generations))
		if listErr != nil && !errors.Is(listErr, os.ErrNotExist) {
			return "", fmt.Errorf("无法检查保留的库目录：%w", listErr)
		}
		for _, item := range list {
			name, ready := strings.CutSuffix(item.Name(), ".ready")
			id, generated := strings.CutPrefix(name, "gen-")
			if ready && generated && lowerHex(id, 32) {
				return "", errors.New("找不到活动库指针。请检查保留的库目录或回退备份。")
			}
		}
		if _, statErr := os.Lstat(filepath.Join(root, DatabaseName)); errors.Is(statErr, os.ErrNotExist) && len(list) > 0 {
			return "", errors.New("找不到活动库指针。请检查保留的库目录或回退备份。")
		} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("无法检查原数据库：%w", statErr)
		}
		return root, nil
	}
	if err != nil || info.Size() != 37 {
		return "", errors.New("活动库指针无法读取。请检查保留的库目录或回退备份。")
	}
	f, err := os.Open(pointer)
	if err != nil {
		return "", err
	}
	raw, err := io.ReadAll(io.LimitReader(f, 38))
	if err := errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	name, valid := strings.CutSuffix(string(raw), "\n")
	id, prefixed := strings.CutPrefix(name, "gen-")
	if !valid || !prefixed || !lowerHex(id, 32) {
		return "", errors.New("活动库指针无效。请检查保留的库目录或回退备份。")
	}
	dir := filepath.Join(root, generations, name)
	for _, path := range []string{filepath.Dir(dir), dir} {
		if err := plainDirectory(path); err != nil {
			return "", errors.New("活动库目录缺失或不可用。请检查回退备份。")
		}
	}
	if _, err := safeRegular(filepath.Join(dir, DatabaseName)); err != nil {
		return "", errors.New("活动库缺少数据库。请检查回退备份。")
	}
	pending := filepath.Join(root, generations, name+".pending")
	if _, err := safeRegular(pending); err == nil {
		file, err := os.Open(pending)
		if err != nil {
			return "", err
		}
		raw, err := io.ReadAll(io.LimitReader(file, maxManifest+1))
		if err := errors.Join(err, file.Close()); err != nil || len(raw) > maxManifest {
			return "", errors.New("无法读取待确认的恢复记录，请检查回退备份。")
		}
		m, err := decodeManifest(raw)
		if err != nil {
			return "", fmt.Errorf("待确认的恢复记录无效，请检查回退备份：%w", err)
		}
		if err := (&Stage{Manifest: m, dir: dir}).validate(ctx); err != nil {
			return "", fmt.Errorf("活动库恢复后校验失败，请检查回退备份：%w", err)
		}
		if err := move(pending, filepath.Join(root, generations, name+".ready"), false); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	} else if _, err := safeRegular(filepath.Join(root, generations, name+".ready")); err != nil {
		return "", errors.New("活动库缺少已验证的恢复记录。请检查回退备份。")
	}
	if err := syncDir(filepath.Join(root, generations)); err != nil {
		return "", err
	}
	return dir, nil
}

func (s Store) ProbeDestination(path string) (Destination, error) {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".zip") || !validZIPName(filepath.Base(path)) {
		return Destination{}, errors.New("请选择绝对路径下的 .zip 文件。")
	}
	// Resolve both roots so an alias outside the library cannot point back into it.
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return Destination{}, err
	}
	root, err := filepath.EvalSymlinks(s.Root)
	if err != nil {
		return Destination{}, err
	}
	// SameFile also handles case-insensitive macOS and Windows aliases.
	rootInfo, err := os.Stat(root)
	if err != nil {
		return Destination{}, err
	}
	for dir := parent; ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil {
			return Destination{}, err
		}
		if os.SameFile(rootInfo, info) || strings.EqualFold(root, dir) {
			return Destination{}, errors.New("请选择 Shionari 数据目录之外的保存位置。")
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	d := Destination{Path: filepath.Join(parent, filepath.Base(path))}
	d.original, err = safeRegular(d.Path)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return d, err
}

func validZIPName(name string) bool {
	if strings.ContainsAny(name, `<>:"/\|?*`) {
		return false
	}
	for _, r := range name {
		if r < 32 {
			return false
		}
	}
	base, _, _ := strings.Cut(name, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "", "CON", "AUX", "PRN", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	for _, prefix := range []string{"COM", "LPT"} {
		if suffix, ok := strings.CutPrefix(base, prefix); ok && suffix != "" && strings.Contains("0123456789¹²³", suffix) && len([]rune(suffix)) == 1 {
			return false
		}
	}
	return true
}

func (d Destination) verify(replace bool) error {
	current, err := safeRegular(d.Path)
	if !replace {
		if errors.Is(err, os.ErrNotExist) && d.original == nil {
			return nil
		}
	} else if err == nil && d.original != nil && os.SameFile(d.original, current) &&
		d.original.Size() == current.Size() && d.original.ModTime().Equal(current.ModTime()) {
		return nil
	}
	return errors.New("目标文件已变化，或尚未确认覆盖。请重新选择保存位置。")
}

func (s Store) folder(name string) (string, error) {
	path := filepath.Join(s.Root, name)
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	if err := plainDirectory(path); err != nil {
		return "", err
	}
	if err := syncDir(s.Root); err != nil {
		return "", err
	}
	return path, nil
}

func (s Store) stage(prefix string) (string, error) {
	path, err := s.folder(stagingDir)
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(path, prefix)
}

func (s Store) point(name string) error {
	if s.fault == nil {
		return nil
	}
	return s.fault(name)
}

func CurrentWorkCount(ctx context.Context, db *sql.DB) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	return checkIdle(ctx, tx)
}

func (s Store) Create(ctx context.Context, db *sql.DB, dst Destination, overwrite bool) (Result, error) {
	checked, err := s.ProbeDestination(dst.Path)
	if err != nil || checked.Path != dst.Path {
		return Result{}, errors.Join(err, errors.New("目标目录已变化，请重新选择。"))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()
	if _, err := checkIdle(ctx, tx); err != nil {
		return Result{}, err
	}
	return s.snapshot(ctx, tx, dst, overwrite)
}

func (s Store) snapshot(ctx context.Context, guard *sql.Tx, dst Destination, overwrite bool) (Result, error) {
	return s.snapshotVersion(ctx, guard, dst, overwrite, storage.SchemaVersion())
}

func (s Store) snapshotVersion(ctx context.Context, guard *sql.Tx, dst Destination, overwrite bool, version int) (Result, error) {
	source := filepath.Join(s.Active, DatabaseName)
	original, err := databaseFiles(source, false)
	if err != nil {
		return Result{}, err
	}
	if err := dst.verify(overwrite); err != nil {
		return Result{}, err
	}
	var bytesUsed int64
	if err := guard.QueryRowContext(ctx, "SELECT (SELECT page_count FROM pragma_page_count) * (SELECT page_size FROM pragma_page_size)").Scan(&bytesUsed); err != nil {
		return Result{}, err
	}
	if bytesUsed > maxDatabase {
		return Result{}, errors.New("数据库超过备份大小限制。")
	}
	stage, err := s.stage("snapshot-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(stage)
	snapshot := filepath.Join(stage, DatabaseName)
	if err := s.point("snapshot"); err != nil {
		return Result{}, err
	}
	if err := recheckDatabase(source, original); err != nil {
		return Result{}, err
	}
	if _, err := databaseFiles(snapshot, true); err != nil {
		return Result{}, err
	}
	src, err := storage.OpenReadOnly(source)
	if err != nil {
		return Result{}, err
	}
	_, err = src.ExecContext(ctx, "VACUUM INTO ?", snapshot)
	if err := errors.Join(err, src.Close()); err != nil {
		return Result{}, err
	}
	if _, err := databaseFiles(snapshot, false); err != nil {
		return Result{}, err
	}
	if version < oldestSchema {
		if err := storage.PrepareRollbackSnapshot(ctx, snapshot); err != nil {
			return Result{}, err
		}
		version = 8
	}
	data, err := databaseCatalog(ctx, snapshot, version)
	if err != nil {
		return Result{}, err
	}

	f, err := os.CreateTemp(filepath.Dir(dst.Path), ".shionari-backup-*.tmp")
	if err != nil {
		return Result{}, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	err = s.writeArchive(ctx, f, snapshot, data)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return Result{}, err
	}
	if _, err := inspectZIP(ctx, tmp, ""); err != nil {
		return Result{}, err
	}
	if err := s.point("publish-backup"); err != nil {
		return Result{}, err
	}
	if err := dst.verify(overwrite); err != nil {
		return Result{}, err
	}
	if _, err := privateFile(tmp); err != nil {
		return Result{}, err
	}
	if err := recheckDatabase(source, original); err != nil {
		return Result{}, err
	}
	if err := syncDir(filepath.Dir(dst.Path)); err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := move(tmp, dst.Path, overwrite); err != nil {
		return Result{}, err
	}
	result := Result{Path: dst.Path}
	if err := syncDir(filepath.Dir(dst.Path)); err != nil {
		result.Warning = "备份已写出并校验，但未能确认目录已同步到磁盘。"
	}
	return result, nil
}

type limitedWriter struct {
	w    io.Writer
	left int64
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, errors.New("ZIP 压缩文件超过大小限制。")
	}
	n, err := w.w.Write(p)
	w.left -= int64(n)
	return n, err
}

func (s Store) writeArchive(ctx context.Context, f *os.File, snapshot string, counts catalog) error {
	if err := s.point("write-archive"); err != nil {
		return err
	}
	z := zip.NewWriter(&limitedWriter{w: f, left: maxZIP})
	m := Manifest{FormatVersion: FormatVersion, CreatedAt: time.Now().UTC(), AppVersion: s.Version,
		SchemaVersion: counts.version, Works: counts.works, Sessions: counts.sessions,
		Covers: counts.covers, Backgrounds: counts.backgrounds, Resources: len(counts.refs)}
	left := int64(maxExpanded - maxManifest)
	add := func(name string, r io.Reader) error {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		n, hash, err := transfer(ctx, w, r, min(left, payloadLimit(name)))
		if err != nil {
			return err
		}
		left -= n
		m.Files = append(m.Files, Payload{Path: name, Bytes: n, SHA256: hash})
		return nil
	}
	dbFile, err := os.Open(snapshot)
	if err != nil {
		return err
	}
	if err := errors.Join(add(databaseEntry, dbFile), dbFile.Close()); err != nil {
		return err
	}
	if len(counts.refs) != 0 {
		root, err := managedRoot(s.Active)
		if err != nil {
			return err
		}
		defer root.Close()
		var names []string
		for name := range counts.refs {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			data, err := readImage(root, name)
			if err != nil {
				return err
			}
			if err := add(name, bytes.NewReader(data)); err != nil {
				return err
			}
		}
	}
	manifest, err := z.Create(manifestEntry)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(&limitedWriter{w: manifest, left: maxManifest}).Encode(m); err != nil {
		return err
	}
	return z.Close()
}

func (s Store) Preview(ctx context.Context, path string) (*Stage, error) {
	folder, err := s.stage("restore-")
	if err != nil {
		return nil, err
	}
	stage := &Stage{dir: folder}
	ok := false
	defer func() {
		if !ok {
			_ = stage.Close()
		}
	}()
	if err := s.point("extract"); err != nil {
		return nil, err
	}
	stage.Manifest, err = inspectZIP(ctx, path, folder)
	if err != nil {
		return nil, err
	}
	if err := s.point("validate-schema"); err != nil {
		return nil, err
	}
	if err := stage.validate(ctx); err != nil {
		return nil, err
	}
	if stage.Manifest.SchemaVersion < storage.SchemaVersion() {
		if err := s.point("migrate-stage"); err != nil {
			return nil, err
		}
		if err := stage.migrate(ctx); err != nil {
			return nil, fmt.Errorf("旧版备份迁移失败：%w", err)
		}
	}

	ok = true
	return stage, nil
}

// After the original archive passed validation, seal the migrated staging
// payload independently. Neither the original ZIP nor its manifest is written.
func (stage *Stage) migrate(ctx context.Context) error {
	path := filepath.Join(stage.dir, DatabaseName)
	if _, err := databaseFiles(path, false); err != nil {
		return err
	}
	if err := storage.MigrateSnapshot(ctx, path); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	n, hash, err := transfer(ctx, io.Discard, f, maxDatabase)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	for i, payload := range stage.Manifest.Files {
		if payload.Path == databaseEntry {
			stage.Manifest.Files[i] = Payload{Path: databaseEntry, Bytes: n, SHA256: hash}
			break
		}
	}
	stage.Manifest.SchemaVersion = storage.SchemaVersion()
	return stage.validate(ctx)
}

func (stage *Stage) validate(ctx context.Context) error {
	if _, err := databaseFiles(filepath.Join(stage.dir, DatabaseName), false); err != nil {
		return err
	}
	items, err := os.ReadDir(stage.dir)
	if err != nil || len(items) != 2 || items[0].Name() != "covers" || !items[0].IsDir() || items[1].Name() != DatabaseName {
		return errors.New("恢复暂存目录结构发生变化，请重新选择。")
	}
	images, err := os.ReadDir(filepath.Join(stage.dir, "covers"))
	if err != nil || len(images) != stage.Manifest.Resources {
		return errors.New("恢复暂存图片集合发生变化，请重新选择。")
	}
	for _, p := range stage.Manifest.Files {
		path := localPath(stage.dir, p.Path)
		info, err := safeRegular(path)
		if err != nil || info.Size() != p.Bytes {
			return errors.New("已验证的备份文件发生变化，请重新选择。")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		n, hash, err := transfer(ctx, io.Discard, f, p.Bytes)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		if n != p.Bytes || hash != p.SHA256 {
			return errors.New("已验证的备份内容发生变化，请重新选择。")
		}
	}
	c, err := databaseCatalog(ctx, filepath.Join(stage.dir, DatabaseName), stage.Manifest.SchemaVersion)
	if err != nil {
		return err
	}
	m := stage.Manifest
	if c.works != m.Works || c.sessions != m.Sessions || c.covers != m.Covers ||
		c.backgrounds != m.Backgrounds || len(c.refs) != m.Resources {
		return errors.New("备份清单与数据库中的作品、会话或图片数量不一致。")
	}
	root, err := managedRoot(stage.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, p := range m.Files {
		if p.Path == databaseEntry {
			continue
		}
		if !c.refs[p.Path] {
			return errors.New("备份清单中的图片与数据库引用不一致。")
		}
		if _, err := readImage(root, p.Path); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) Restore(ctx context.Context, db *sql.DB, stage *Stage) (result RestoreResult, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if _, err := checkIdle(ctx, tx); err != nil {
		return result, err
	}
	if err := stage.validate(ctx); err != nil {
		return result, err
	}
	if err := s.point("rollback-snapshot"); err != nil {
		return result, err
	}
	rollbacks, err := s.folder(rollbacksDir)
	if err != nil {
		return result, err
	}
	id := randomID()
	rollback := filepath.Join(rollbacks, "Shionari-Before-Restore-"+time.Now().UTC().Format("20060102-150405")+"-"+id+".zip")
	checkpoint, err := s.snapshot(ctx, tx, Destination{Path: rollback}, false)
	if err != nil {
		return result, err
	}
	if checkpoint.Warning != "" {
		return result, errors.New(checkpoint.Warning)
	}
	parent, err := s.folder(generations)
	if err != nil {
		return result, err
	}
	if err := errors.Join(syncDir(filepath.Join(stage.dir, "covers")), syncDir(stage.dir)); err != nil {
		return result, err
	}
	name := "gen-" + id
	target := filepath.Join(parent, name)
	if err := move(stage.dir, target, false); err != nil {
		return result, err
	}
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, os.RemoveAll(target))
		}
	}()
	if err := s.point("generation-installed"); err != nil {
		return result, err
	}
	if err := syncDir(parent); err != nil {
		return result, err
	}
	if err := s.point("reopen"); err != nil {
		return result, err
	}
	if err := (&Stage{Manifest: stage.Manifest, dir: target}).validate(ctx); err != nil {
		return result, err
	}
	pending := filepath.Join(parent, name+".pending")
	record, err := os.CreateTemp(parent, ".shionari-pending-*.tmp")
	if err != nil {
		return result, err
	}
	defer os.Remove(record.Name())
	defer func() {
		if !committed {
			_ = os.Remove(pending)
		}
	}()
	err = json.NewEncoder(&limitedWriter{w: record, left: maxManifest}).Encode(stage.Manifest)
	if err == nil {
		err = record.Sync()
	}
	if err := errors.Join(err, record.Close()); err != nil {
		return result, err
	}
	if err := move(record.Name(), pending, false); err != nil {
		return result, err
	}
	if err := syncDir(parent); err != nil {
		return result, err
	}
	pointer, err := os.CreateTemp(s.Root, ".shionari-pointer-*.tmp")
	if err != nil {
		return result, err
	}
	defer os.Remove(pointer.Name())
	_, err = io.WriteString(pointer, name+"\n")
	if err == nil {
		err = pointer.Sync()
	}
	if err := errors.Join(err, pointer.Close()); err != nil {
		return result, err
	}
	if err := s.point("before-commit"); err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := move(pointer.Name(), filepath.Join(s.Root, pointerName), true); err != nil {
		return result, err
	}
	committed = true
	result.RollbackPath = rollback
	if err := errors.Join(syncDir(s.Root), s.point("after-commit")); err != nil {
		result.Warning = "已切换活动库，但提交后的同步或清理未能确认。请保留回退备份并重启检查。"
	}
	return result, nil
}

func randomID() string {
	var id [16]byte
	rand.Read(id[:])
	return fmt.Sprintf("%x", id)
}
