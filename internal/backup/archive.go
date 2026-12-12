package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

const (
	oldestSchema  = 7
	FormatVersion = 1
	DatabaseName  = "shionari.sqlite"
	databaseEntry = "database/" + DatabaseName
	manifestEntry = "manifest.json"

	maxZIP       = 2 << 30
	maxExpanded  = 2 << 30
	maxDatabase  = 512 << 20
	maxManifest  = 2 << 20
	maxEntries   = 5002
	maxDirectory = 4 << 20
)

type Payload struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	FormatVersion int       `json:"formatVersion"`
	CreatedAt     time.Time `json:"createdAt"`
	AppVersion    string    `json:"appVersion"`
	SchemaVersion int       `json:"schemaVersion"`
	Works         int       `json:"works"`
	Sessions      int       `json:"sessions"`
	Resources     int       `json:"resources"`
	Covers        int       `json:"covers"`
	Backgrounds   int       `json:"backgrounds"`
	Files         []Payload `json:"files"`
}

func payloadLimit(name string) int64 {
	if name == databaseEntry {
		return maxDatabase
	}
	if _, _, ok := resourceName(name); ok {
		return library.MaxCoverBytes
	}
	return 0
}

func lowerHex(s string, size int) bool {
	if len(s) != size || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (m Manifest) validate() error {
	if m.FormatVersion != FormatVersion || (m.SchemaVersion < oldestSchema || m.SchemaVersion > storage.SchemaVersion()) {
		return errors.New("不支持此备份格式或数据库版本。")
	}
	_, offset := m.CreatedAt.Zone()
	if m.CreatedAt.IsZero() || offset != 0 || strings.TrimSpace(m.AppVersion) == "" || len(m.AppVersion) > 128 ||
		m.Works < 0 || m.Sessions < 0 || m.Covers < 0 || m.Backgrounds < 0 ||
		len(m.Files) < 1 || len(m.Files) >= maxEntries || m.Resources != len(m.Files)-1 {
		return errors.New("备份清单中的日期、版本或数量无效。")
	}
	return nil
}

func decodeManifest(raw []byte) (Manifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := uniqueJSON(decoder, 0); err != nil {
		return Manifest{}, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Manifest{}, errors.New("备份清单包含多余内容。")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return Manifest{}, err
	}
	for _, key := range []string{"formatVersion", "createdAt", "appVersion", "schemaVersion", "works", "sessions", "resources", "covers", "backgrounds", "files"} {
		if value, ok := fields[key]; !ok || bytes.Equal(value, []byte("null")) {
			return Manifest{}, fmt.Errorf("备份清单缺少必需字段：%s", key)
		}
	}
	var m Manifest
	decoder = json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("无法读取备份清单：%w", err)
	}
	return m, m.validate()
}

func uniqueJSON(d *json.Decoder, depth int) error {
	if depth > 8 {
		return errors.New("备份清单嵌套过深。")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	keys := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			name = strings.ToLower(name)
			if !ok || keys[name] {
				return errors.New("备份清单包含重复字段。")
			}
			keys[name] = true
		}
		if err := uniqueJSON(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// Limit the central directory before archive/zip allocates entries. Our format
// never emits ZIP64, split archives, prefixes or ZIP comments.
func checkCentralDirectory(r io.ReaderAt, size int64) error {
	var end [22]byte
	if size < int64(len(end)) || size > maxZIP {
		return errors.New("ZIP 文件大小超出范围。")
	}
	if _, err := r.ReadAt(end[:], size-int64(len(end))); err != nil {
		return err
	}
	get16 := binary.LittleEndian.Uint16
	get32 := binary.LittleEndian.Uint32
	count := get16(end[10:12])
	length := int64(get32(end[12:16]))
	offset := int64(get32(end[16:20]))
	if get32(end[:4]) != 0x06054b50 || get32(end[4:8]) != 0 || get16(end[8:10]) != count ||
		count < 2 || count > maxEntries || length < int64(count)*46 || length > maxDirectory ||
		offset+length+22 != size || get16(end[20:22]) != 0 {
		return errors.New("ZIP 目录损坏或超出限制。")
	}
	// A lying count must not allow archive/zip to allocate beyond our limit.
	at := offset
	for range int(count) {
		var header [46]byte
		if at+46 > size-22 {
			return errors.New("ZIP 条目数量与目录不一致。")
		}
		if _, err := r.ReadAt(header[:], at); err != nil {
			return err
		}
		nameLen := int64(get16(header[28:30]))
		if get32(header[:4]) != 0x02014b50 || nameLen < 1 || nameLen > 128 {
			return errors.New("ZIP 中包含无效条目。")
		}
		at += 46 + nameLen + int64(get16(header[30:32])) + int64(get16(header[32:34]))
	}
	if at != size-22 {
		return errors.New("ZIP 目录与声明的条目数量不一致。")
	}
	return nil
}

type readContext struct {
	ctx context.Context
	r   io.Reader
}

func (r readContext) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(buffer)
}

func transfer(ctx context.Context, dst io.Writer, source io.Reader, limit int64) (int64, string, error) {
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, sum), io.LimitReader(readContext{ctx, source}, limit+1))
	if n > limit {
		return n, "", errors.New("解压或读取文件时超过大小限制。")
	}
	return n, hex.EncodeToString(sum.Sum(nil)), err
}

func safeRegular(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("需要普通文件。")
	}
	return info, nil
}

func localPath(dir, name string) string {
	if name == databaseEntry {
		return filepath.Join(dir, DatabaseName)
	}
	return filepath.Join(dir, filepath.FromSlash(name))
}

// inspectZIP can verify without extracting, or unpack into a private, empty
// directory with only the two allowed payload shapes.
func inspectZIP(ctx context.Context, path, staging string) (Manifest, error) {
	info, err := safeRegular(path)
	if err != nil {
		return Manifest{}, err
	}
	if info.Size() > maxZIP {
		return Manifest{}, errors.New("ZIP 文件超过大小限制。")
	}
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return Manifest{}, err
	}
	if !info.Mode().IsRegular() {
		return Manifest{}, errors.New("需要普通 ZIP 文件。")
	}
	if err := checkCentralDirectory(f, info.Size()); err != nil {
		return Manifest{}, err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return Manifest{}, err
	}
	entries := make(map[string]*zip.File, len(z.File))
	folded := make(map[string]bool, len(z.File))
	var total int64
	for _, entry := range z.File {
		limit := payloadLimit(entry.Name)
		if entry.Name == manifestEntry {
			limit = maxManifest
		}
		name := strings.ToLower(entry.Name)
		if limit == 0 || folded[name] || !entry.Mode().IsRegular() || entry.Flags&1 != 0 ||
			(entry.Method != zip.Store && entry.Method != zip.Deflate) ||
			entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > uint64(limit) {
			return Manifest{}, errors.New("ZIP 包含不允许、重复或过大的条目。")
		}
		folded[name] = true
		total += int64(entry.UncompressedSize64)
		if total > maxExpanded {
			return Manifest{}, errors.New("ZIP 解压总大小超过限制。")
		}
		entries[entry.Name] = entry
	}
	manifestFile := entries[manifestEntry]
	if manifestFile == nil || entries[databaseEntry] == nil {
		return Manifest{}, errors.New("ZIP 缺少清单或数据库。")
	}
	var raw bytes.Buffer
	if err := extractEntry(ctx, manifestFile, &raw, int64(manifestFile.UncompressedSize64), ""); err != nil {
		return Manifest{}, err
	}
	m, err := decodeManifest(raw.Bytes())
	if err != nil {
		return Manifest{}, err
	}
	if len(entries) != len(m.Files)+1 {
		return Manifest{}, errors.New("ZIP 文件与清单数量不一致。")
	}
	if staging != "" {
		if err := os.Mkdir(filepath.Join(staging, "covers"), 0700); err != nil {
			return Manifest{}, err
		}
	}
	for _, payload := range m.Files {
		entry := entries[payload.Path]
		if entry == nil || payload.Path == manifestEntry || payload.Bytes < 1 ||
			uint64(payload.Bytes) != entry.UncompressedSize64 || !lowerHex(payload.SHA256, 64) {
			return Manifest{}, errors.New("ZIP 文件与清单不一致。")
		}
		delete(entries, payload.Path)
		if staging == "" {
			err = extractEntry(ctx, entry, io.Discard, payload.Bytes, payload.SHA256)
		} else {
			err = writeExtracted(ctx, localPath(staging, payload.Path), entry, payload)
		}
		if err != nil {
			return Manifest{}, err
		}
	}
	return m, nil
}

func extractEntry(ctx context.Context, f *zip.File, dst io.Writer, size int64, hash string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	n, digest, err := transfer(ctx, dst, rc, size)
	if err := errors.Join(err, rc.Close()); err != nil {
		return err
	}
	if n != size || hash != "" && hash != digest {
		return fmt.Errorf("文件的大小或 SHA-256 校验失败：%s", f.Name)
	}
	return nil
}

func writeExtracted(ctx context.Context, path string, entry *zip.File, payload Payload) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = extractEntry(ctx, entry, f, payload.Bytes, payload.SHA256)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
