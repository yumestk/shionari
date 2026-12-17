package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

const (
	CoverPrefix   = "/covers/"
	MaxCoverBytes = 10 << 20
	maxCoverSide  = 4096
	maxCoverArea  = 12_000_000
)

var coverName = regexp.MustCompile(`^[0-9a-f]{32}-([0-9a-f]{64})\.(jpeg|png|webp)$`)

// ManagedImageReference parses the only relative image reference accepted by the library.
func ManagedImageReference(ref string) (digest, format string, ok bool) {
	name, prefixed := strings.CutPrefix(ref, "covers/")
	if !prefixed {
		return "", "", false
	}
	parts := coverName.FindStringSubmatch(name)
	if parts == nil {
		return "", "", false
	}
	return parts[1], parts[2], true
}

func coverFile(ref string) (string, bool) {
	name, ok := strings.CutPrefix(ref, "covers/")
	return name, ok && coverName.MatchString(name)
}

func coverInputError(message string) InputError {
	return InputError{Code: "INVALID_COVER", Field: "cover", Message: message}
}

func readCoverSource(source string) ([]byte, string, error) {
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return nil, "", coverInputError("无法读取所选图片。请确认文件仍存在且可访问。")
	}
	if info.Size() > MaxCoverBytes {
		return nil, "", coverInputError("封面文件不能超过 10 MiB。")
	}
	file, err := os.Open(source)
	if err != nil {
		return nil, "", coverInputError("无法读取所选图片。请确认文件仍存在且可访问。")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxCoverBytes+1))
	if err != nil {
		return nil, "", coverInputError("读取所选图片失败。")
	}
	format, err := ValidateCover(data)
	return data, format, err
}

func ValidateCover(data []byte) (string, error) {
	if len(data) > MaxCoverBytes {
		return "", coverInputError("封面文件不能超过 10 MiB。")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", coverInputError("请选择有效的 JPEG、PNG 或 WebP 静态图片。")
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxCoverSide ||
		config.Height > maxCoverSide || config.Width*config.Height > maxCoverArea {
		return "", coverInputError("封面每边最多 4096 像素，总像素数不能超过 1200 万。")
	}
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return "", coverInputError("图片无法完整解码。请选择未损坏的静态图片。")
	}
	return format, nil
}

// A separate root confines reads and writes to the managed cover directory.
func (l *Library) openCovers(create bool) (*os.Root, error) {
	root, err := os.OpenRoot(l.dataDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		if err := root.Mkdir("covers", 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	info, err := root.Lstat("covers")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("managed cover path is not a directory")
	}
	return root.OpenRoot("covers")
}

func storeCover(root *os.Root, name string, data []byte) error {
	stage := name + ".tmp"
	file, err := root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(stage)
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return root.Rename(stage, name)
}

func randomCoverID() [16]byte {
	var id [16]byte
	rand.Read(id[:])
	return id
}

func (l *Library) SetCover(ctx context.Context, workID, source string) (WorkSummary, error) {
	data, format, err := readCoverSource(source)
	if err != nil {
		return WorkSummary{}, err
	}
	return l.saveCover(ctx, workID, data, format, nil)
}

func (l *Library) SetDownloadedCover(ctx context.Context, work WorkSummary, data []byte) (WorkSummary, error) {
	format, err := ValidateCover(data)
	if err != nil {
		return WorkSummary{}, err
	}
	return l.saveCover(ctx, work.ID, data, format, &work)
}

type imageColumn string

const (
	coverColumn      imageColumn = "cover_ref"
	backgroundColumn imageColumn = "background_ref"
)

func (l *Library) SetBackground(ctx context.Context, workID, source string) (WorkSummary, error) {
	data, format, err := readCoverSource(source)
	if err != nil {
		var invalid InputError
		if errors.As(err, &invalid) {
			invalid.Code, invalid.Field = "INVALID_BACKGROUND", "background"
			invalid.Message = strings.ReplaceAll(invalid.Message, "封面", "背景")
			return WorkSummary{}, invalid
		}
		return WorkSummary{}, err
	}
	return l.saveImage(ctx, workID, backgroundColumn, data, format, nil)
}

func (l *Library) RemoveBackground(ctx context.Context, workID string) (WorkSummary, error) {
	return l.changeImage(ctx, workID, backgroundColumn, nil, nil, false, nil)
}

func (l *Library) saveCover(ctx context.Context, workID string, data []byte, format string, expected *WorkSummary) (WorkSummary, error) {
	return l.saveImage(ctx, workID, coverColumn, data, format, expected)
}

func (l *Library) saveImage(ctx context.Context, workID string, column imageColumn, data []byte, format string, expected *WorkSummary) (WorkSummary, error) {
	name := fmt.Sprintf("%x-%x.%s", randomCoverID(), sha256.Sum256(data), format)
	ref := "covers/" + name
	return l.changeImage(ctx, workID, column, &ref, data, false, expected)
}

func (l *Library) RemoveCover(ctx context.Context, workID string) (WorkSummary, error) {
	return l.changeImage(ctx, workID, coverColumn, nil, nil, false, nil)
}

func (l *Library) Delete(ctx context.Context, workID string) error {
	_, err := l.changeImage(ctx, workID, coverColumn, nil, nil, true, nil)
	return err
}

func (l *Library) changeImage(ctx context.Context, workID string, column imageColumn, ref *string, data []byte, deleting bool, expected *WorkSummary) (work WorkSummary, err error) {
	id, err := parseID(workID)
	if err != nil {
		return WorkSummary{}, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	var old, paired *string
	var stored *string
	defer func() {
		_ = tx.Rollback()
		if err == nil {
			l.pruneAfterChange(ctx, old)
			if deleting {
				l.pruneAfterChange(ctx, paired)
			}
		} else if stored != nil {
			// A commit error can be ambiguous. Check the committed reference
			// under a new write lock before removing the candidate.
			l.pruneAfterChange(ctx, stored)
		}
	}()
	if err := tx.QueryRowContext(ctx, "SELECT "+string(column)+", background_ref FROM "+tablePrefix+"works WHERE id = ?", id).Scan(&old, &paired); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrWorkNotFound
		}
		return WorkSummary{}, err
	}
	if expected != nil {
		current, err := getWork(ctx, tx, id)
		if err != nil {
			return WorkSummary{}, err
		}
		if !reflect.DeepEqual(current.VNDB, expected.VNDB) || !reflect.DeepEqual(current.CoverRef, expected.CoverRef) {
			return WorkSummary{}, errors.New("work metadata or cover changed during download")
		}
	}
	if deleting {
		locked, err := launchOccupied(ctx, tx, id)
		if err != nil {
			return WorkSummary{}, err
		}
		if locked {
			return WorkSummary{}, ErrLaunchOccupied
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+tablePrefix+"works WHERE id = ?", id); err != nil {
			return WorkSummary{}, err
		}
		return WorkSummary{}, tx.Commit()
	}
	if ref != nil {
		root, err := l.openCovers(true)
		if err != nil {
			return WorkSummary{}, err
		}
		err = storeCover(root, strings.TrimPrefix(*ref, "covers/"), data)
		root.Close()
		if err != nil {
			return WorkSummary{}, err
		}
		stored = ref
	}
	if _, err := tx.ExecContext(ctx, "UPDATE "+tablePrefix+"works SET "+string(column)+" = ? WHERE id = ?", ref, id); err != nil {
		return WorkSummary{}, err
	}
	work, err = getWork(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	return work, tx.Commit()
}

func (l *Library) pruneAfterChange(ctx context.Context, ref *string) {
	if ref == nil {
		return
	}
	name, ok := coverFile(*ref)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := l.pruneCovers(ctx, name); err != nil {
		log.Printf("prune managed cover: %v", err)
	}
}

func (l *Library) CleanCovers(ctx context.Context) error {
	return l.pruneCovers(ctx)
}

func (l *Library) pruneCovers(ctx context.Context, names ...string) error {
	// Serialize garbage collection with cover writes across app processes.
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	root, err := l.openCovers(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	if len(names) == 0 {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
	}
	for _, name := range names {
		if !coverName.MatchString(strings.TrimSuffix(name, ".tmp")) {
			continue
		}
		var inUse bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+tablePrefix+"works WHERE cover_ref = ? OR background_ref = ?)", "covers/"+name, "covers/"+name).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			continue
		}
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return tx.Commit()
}

func (l *Library) ServeCover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name, ok := strings.CutPrefix(r.URL.Path, CoverPrefix)
	parts := coverName.FindStringSubmatch(name)
	if !ok || parts == nil {
		http.NotFound(w, r)
		return
	}
	var inUse bool
	err := l.db.QueryRowContext(r.Context(), "SELECT EXISTS (SELECT 1 FROM "+tablePrefix+"works WHERE cover_ref = ? OR background_ref = ?)", "covers/"+name, "covers/"+name).Scan(&inUse)
	if err != nil || !inUse {
		http.NotFound(w, r)
		return
	}
	data, err := l.readManagedCover(name)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != parts[1] {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/"+parts[2])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func (l *Library) readManagedCover(name string) ([]byte, error) {
	root, err := l.openCovers(false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxCoverBytes {
		return nil, errors.New("invalid managed cover")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxCoverBytes+1))
	if len(data) > MaxCoverBytes {
		return nil, errors.New("managed cover exceeds size limit")
	}
	return data, err
}
