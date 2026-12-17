package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

var ErrRunning = errors.New("仍有启动占位、活动游戏或待恢复会话。请关闭游戏并处理跟踪状态后重试。")

type catalog struct {
	version                              int
	works, sessions, covers, backgrounds int
	refs                                 map[string]bool
}

func resourceName(ref string) (string, string, bool) {
	return library.ManagedImageReference(ref)
}

func checkIdle(ctx context.Context, tx *sql.Tx) (int, error) {
	return checkIdleAt(ctx, tx, storage.SchemaVersion())
}

func tablePrefix(version int) string {
	if version >= 9 {
		return storage.TablePrefix
	}
	return ""
}

func checkIdleAt(ctx context.Context, tx *sql.Tx, version int) (int, error) {
	prefix := tablePrefix(version)
	query := "SELECT (SELECT count(*) FROM " + prefix + "works), 0"
	if version >= 4 {
		query += " OR EXISTS(SELECT 1 FROM " + prefix + "launches)"
	}
	if version >= 5 {
		query += " OR EXISTS(SELECT 1 FROM " + prefix + "play_sessions WHERE closed_at_utc_ms IS NULL)"
	}
	var count int
	var occupied bool
	err := tx.QueryRowContext(ctx, query).Scan(&count, &occupied)
	if err == nil && occupied {
		return 0, ErrRunning
	}
	return count, err
}

func cleanText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

func databaseCatalog(ctx context.Context, path string, expectedVersion int) (catalog, error) {
	file, err := os.Open(path)
	if err != nil {
		return catalog{}, err
	}
	var header [100]byte
	_, err = io.ReadFull(file, header[:])
	if err := errors.Join(err, file.Close()); err != nil {
		return catalog{}, err
	}
	if string(header[:16]) != "SQLite format 3\x00" || header[18] != 1 || header[19] != 1 {
		return catalog{}, errors.New("备份必须包含可独立读取的 SQLite 数据库。")
	}
	db, err := storage.OpenImmutable(path)
	if err != nil {
		return catalog{}, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return catalog{}, err
	}
	_, err = sqlite.Limit(conn, sqlitelib.SQLITE_LIMIT_LENGTH, 8<<20)
	conn.Close()
	if err != nil {
		return catalog{}, err
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return catalog{}, err
	}
	if version != expectedVersion {
		return catalog{}, errors.New("备份数据库版本不受支持。")
	}
	if err := storage.MatchesSchema(ctx, db, version); err != nil {
		return catalog{}, err
	}
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&integrity); err != nil {
		return catalog{}, err
	}
	if integrity != "ok" {
		return catalog{}, errors.New("备份数据库完整性校验失败。")
	}
	foreign, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return catalog{}, err
	}
	broken := foreign.Next()
	err = errors.Join(foreign.Err(), foreign.Close())
	if err != nil || broken {
		return catalog{}, errors.Join(err, errors.New("备份数据库外键校验失败。"))
	}
	prefix := tablePrefix(version)
	var weird bool
	var sessions int
	// Limits match the valid date/duration arithmetic used by play summaries.
	// Historical session identity is retained but no open session is accepted.
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM `+prefix+`play_sessions),
		EXISTS(SELECT 1 FROM `+prefix+`launches)
		OR EXISTS(SELECT 1 FROM `+prefix+`play_sessions WHERE closed_at_utc_ms IS NULL OR length(id)=0
			OR abs(started_at_utc_ms)>8640000000000000 OR abs(last_confirmed_at_utc_ms)>8640000000000000
			OR abs(closed_at_utc_ms)>8640000000000000)
		OR EXISTS(SELECT 1 FROM `+prefix+`play_spans WHERE start_utc_ms < -62135596800000
			OR start_utc_ms > 253402300799999 OR credited_ms > 253402300799999-start_utc_ms)
		OR (SELECT coalesce(sum(credited_ms),0) FROM `+prefix+`play_spans)>9007199254740991`).Scan(&sessions, &weird); err != nil {
		return catalog{}, err
	}
	if weird {
		return catalog{}, errors.New("备份包含运行中或无效的游玩记录。")
	}

	if version >= 8 {
		var credit int64
		if err := db.QueryRowContext(ctx, `SELECT
			(SELECT coalesce(sum(credited_ms),0) FROM `+prefix+`play_spans) +
			(SELECT coalesce(sum(credited_ms),0) FROM `+prefix+`manual_play_records) +
			(SELECT coalesce(sum(historical_play_ms),0) FROM `+prefix+`works)`).Scan(&credit); err != nil {
			return catalog{}, err
		}
		if credit > library.MaxPlayTotalMS {
			return catalog{}, errors.New("备份游玩时长超出支持范围。")
		}
	}

	rows, err := db.QueryContext(ctx, `SELECT w.id,w.title,w.synopsis,c.exe_path,w.vndb_id,w.vndb_original_title,
		w.vndb_released,w.vndb_aliases,w.vndb_developers,w.cover_ref,w.background_ref
		FROM `+prefix+`works w LEFT JOIN `+prefix+`launch_configs c ON c.work_id=w.id`)
	if err != nil {
		return catalog{}, err
	}
	defer rows.Close()
	result := catalog{version: version, sessions: sessions, refs: make(map[string]bool)}
	covers, backgrounds := make(map[string]bool), make(map[string]bool)
	for rows.Next() {
		var id int64
		var title, synopsis, original, release, aliases, developers string
		var exe, vn, cover, background *string
		if err := rows.Scan(&id, &title, &synopsis, &exe, &vn, &original, &release, &aliases, &developers, &cover, &background); err != nil {
			return catalog{}, err
		}
		if id < 1 || strings.TrimSpace(title) == "" || !cleanText(title) || !cleanText(synopsis) ||
			exe != nil && (strings.TrimSpace(*exe) == "" || !cleanText(*exe)) ||
			vn != nil && (strings.TrimSpace(*vn) == "" || !cleanText(*vn)) ||
			!cleanText(original) || !cleanText(release) {
			return catalog{}, errors.New("备份包含无效的作品资料或启动路径。")
		}
		for _, text := range []string{aliases, developers} {
			var values []string
			if err := json.Unmarshal([]byte(text), &values); err != nil {
				return catalog{}, errors.New("作品的 VNDB 元数据格式无效。")
			}
			for _, value := range values {
				if !cleanText(value) {
					return catalog{}, errors.New("作品的 VNDB 元数据含无效字符。")
				}
			}
		}
		for index, ref := range []*string{cover, background} {
			if ref == nil {
				continue
			}
			if _, _, ok := resourceName(*ref); !ok {
				return catalog{}, errors.New("备份数据库包含不安全的图片引用。")
			}
			result.refs[*ref] = true
			if index == 0 {
				covers[*ref] = true
			} else {
				backgrounds[*ref] = true
			}
		}
		if len(result.refs) > maxEntries-2 {
			return catalog{}, errors.New("所引用的图片数量超过备份上限。")
		}
		result.works++
	}
	result.covers, result.backgrounds = len(covers), len(backgrounds)
	return result, rows.Err()
}

func managedRoot(dir string) (*os.Root, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat("covers")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("受管图片目录无效。")
	}
	return root.OpenRoot("covers")
}

// At most one already bounded image is held in memory for complete decoding.
func readImage(root *os.Root, ref string) ([]byte, error) {
	hash, format, ok := resourceName(ref)
	if !ok {
		return nil, errors.New("无效的图片路径。")
	}
	name := strings.TrimPrefix(ref, "covers/")
	info, err := root.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("备份引用的图片缺失或不可读取：%w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > library.MaxCoverBytes {
		return nil, errors.New("受管图片类型或大小无效。")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, library.MaxCoverBytes+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	actual, err := library.ValidateCover(data)
	if err != nil || actual != format || fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
		return nil, errors.New("受管图片损坏或内容与引用不一致。")
	}
	return data, nil
}
