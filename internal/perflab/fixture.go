package perflab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

const Marker = "perflab-fixture.json"
const Seed = 260113

type Scale struct{ Works, Records int }

var Scales = map[string]Scale{
	"small": {50, 500}, "medium": {500, 5000},
	"large": {2000, 50000}, "stress": {10000, 100000},
}

type Fixture struct {
	Scale
	Mode, Tier                            string
	Seed, Schema, Manual, Sessions, Spans int
	DatabaseBytes, ImageBytes             int64
	Images                                map[string]ImageGroup
	TotalMs                               int64
	Integrity                             string
	ForeignKeyViolations                  int
}

type ImageGroup struct {
	Count int
	Bytes int64
}

func Generate(ctx context.Context, dir, tier, mode string) (Fixture, error) {
	scale, ok := Scales[tier]
	if !ok {
		return Fixture{}, fmt.Errorf("unknown scale %q", tier)
	}
	switch mode {
	case "db", "mixed", "images", "anomalies", "images-jpeg", "images-png", "images-hd":
	default:
		return Fixture{}, fmt.Errorf("unknown mode %q", mode)
	}
	if strings.HasPrefix(mode, "images") {
		scale.Records = 0
	}
	f := Fixture{Scale: scale, Mode: mode, Tier: tier, Seed: Seed,
		Schema: storage.SchemaVersion(), Images: map[string]ImageGroup{}}
	// The target must be new. A failed generation leaves no marker.
	if err := os.Mkdir(dir, 0700); err != nil {
		return f, err
	}
	if err := os.Mkdir(filepath.Join(dir, "covers"), 0700); err != nil {
		return f, err
	}
	dbpath := filepath.Join(dir, backup.DatabaseName)
	db, err := storage.Open(ctx, dbpath)
	if err != nil {
		return f, err
	}
	defer db.Close()
	if err := f.seed(ctx, db, dir); err != nil {
		return f, err
	}
	if err := f.check(ctx, db); err != nil {
		return f, err
	}
	if err := db.Close(); err != nil {
		return f, err
	}
	info, err := os.Stat(dbpath)
	if err != nil {
		return f, err
	}
	f.DatabaseBytes = info.Size()
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return f, err
	}
	return f, os.WriteFile(filepath.Join(dir, Marker), append(raw, '\n'), 0600)
}

func (f *Fixture) seed(ctx context.Context, db *sql.DB, dir string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	insert, err := tx.PrepareContext(ctx, `INSERT INTO works
		(id,title,synopsis,created_at_utc_ms,progress,favorite,cover_ref,background_ref,
		vndb_id,vndb_original_title,vndb_aliases,vndb_developers,vndb_released,
		personal_rating,completed_date,historical_play_ms)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer insert.Close()
	rng := rand.New(rand.NewSource(Seed))
	for id := 1; id <= f.Works; id++ {
		title := fmt.Sprintf("%s %05d", []string{"海 Umi 潮", "記憶 星の旅人 Memory of Tides", "晚霞と夏 The Long Road across the Sea"}[id%3], id)
		synopsis := strings.Repeat("合成故事。星のない夏。A fictional story by the sea. ", rng.Intn(60))
		progress := []string{"unplayed", "playing", "completed", "on_hold"}[id%4]
		var rating, date, historical any
		if id%3 != 0 {
			rating = rng.Intn(101)
		}
		if progress == "completed" {
			date = []string{"2022", "2023-07", "2024-03-15"}[id%3]
		}
		if id%5 == 0 {
			historical = int64(60000 * (1 + rng.Intn(1200)))
			f.TotalMs += historical.(int64)
		}
		var cover, background *string
		if f.Mode != "db" && id%10 != 0 {
			cover, err = f.image(dir, id, false)
			if err != nil {
				return err
			}
		}
		if f.Mode != "db" && (id%83 == 0 || id > f.Works-3) {
			background, err = f.image(dir, id, true)
			if err != nil {
				return err
			}
		}
		if _, err := insert.ExecContext(ctx, id, title, synopsis, int64(1600000000000)+int64(id)*3600000,
			progress, id%3 == 0, cover, background, fmt.Sprintf("v%d", 900000+id), "架空の原題",
			`["Mock alias"]`, `["Synthetic Studio"]`, "2022-09-01", rating, date, historical); err != nil {
			return err
		}
		if id%4 != 0 {
			if _, err := tx.ExecContext(ctx, "INSERT INTO launch_configs VALUES(?,?)", id,
				fmt.Sprintf(`C:\Shionari Synthetic Games\潮 %05d\Game.exe`, id)); err != nil {
				return err
			}
		}
	}
	if err := f.records(ctx, tx, rng); err != nil {
		return err
	}
	return tx.Commit()
}

func (f *Fixture) records(ctx context.Context, tx *sql.Tx, rng *rand.Rand) error {
	// The first seven years are evenly spaced. The last records exercise
	// recent sorting and explicitly include a span crossing New Year.
	for i := 0; i < f.Records; i++ {
		id := i%f.Works + 1
		if i%7 == 0 {
			id = f.Works
		}
		var base time.Time
		if i >= f.Records-30 {
			base = time.Date(2025, 12, 26, 0, 0, 0, 0, time.UTC).Add(time.Duration(i-(f.Records-30)) * 4 * time.Hour)
		} else {
			base = time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(int64(i)*7*365*24*60/int64(f.Records)) * time.Minute)
		}
		if i >= f.Records-10 {
			id = f.Works - (f.Records - 1 - i)
		}
		crossYear := i == f.Records-1
		if crossYear {
			base = time.Date(2025, 12, 31, 15, 58, 0, 0, time.UTC)
		}
		if i%3 == 0 && !crossYear {
			ms := int64(60000 * (1 + rng.Intn(200)))
			if _, err := tx.ExecContext(ctx, "INSERT INTO manual_play_records(work_id,played_date,credited_ms) VALUES(?,?,?)", id, base.Format(time.DateOnly), ms); err != nil {
				return err
			}
			f.Manual++
			f.TotalMs += ms
			continue
		}
		start := base.UnixMilli()
		// Stress spacing is about 36 minutes. Each automatic session ends
		// before its successor in the timeline.
		ms := int64(60000 * (1 + rng.Intn(10)))
		if crossYear {
			ms = 6 * 60000
		}
		end := start + 2*ms + 60000
		key := fmt.Sprintf("%032x", i+1)
		if _, err := tx.ExecContext(ctx, "INSERT INTO play_sessions VALUES(?,?,?,1,1,?,?,?,'job_empty',2)", key, id, key, start, end, end); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO play_spans VALUES(?,1,?,?),(?,2,?,?)", key, start, ms, key, start+ms+60000, ms); err != nil {
			return err
		}
		f.Sessions++
		f.Spans += 2
		f.TotalMs += 2 * ms
	}
	return nil
}

func (f *Fixture) check(ctx context.Context, db *sql.DB) error {
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&f.Integrity); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&f.ForeignKeyViolations); err != nil {
		return err
	}
	if f.Integrity != "ok" || f.ForeignKeyViolations != 0 {
		return fmt.Errorf("fixture failed SQLite checks: %+v", f)
	}
	var records, spans, works int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM works),
		(SELECT count(*) FROM play_sessions)+(SELECT count(*) FROM manual_play_records),
		(SELECT count(*) FROM play_spans)`).Scan(&works, &records, &spans); err != nil {
		return err
	}
	if works != f.Works || records != f.Records || spans != f.Spans {
		return fmt.Errorf("wrong fixture counts: %d works, %d records, %d spans", works, records, spans)
	}
	if f.Records > 0 {
		var historicalYears, crossYear int
		if err := db.QueryRowContext(ctx, `SELECT
			(SELECT COUNT(DISTINCT substr(played_date, 1, 4)) FROM manual_play_records),
			(SELECT count(*) FROM play_spans WHERE start_utc_ms < 1767196800000
			  AND start_utc_ms+credited_ms > 1767196800000)`).Scan(&historicalYears, &crossYear); err != nil {
			return err
		}
		if historicalYears < 7 || crossYear < 1 {
			return fmt.Errorf("fixture lacks civil time coverage: %d manual years, %d crossing spans", historicalYears, crossYear)
		}
	}
	return storage.MatchesSchema(ctx, db, f.Schema)
}

func (f *Fixture) image(dir string, id int, background bool) (*string, error) {
	width := []int{144, 240, 360, 540, 720}[id%5]
	height := width * 3 / 2
	format := "jpeg"
	if id%7 == 0 {
		format = "png"
	}
	switch f.Mode {
	case "images-jpeg":
		width, height, format = 360, 540, "jpeg"
	case "images-png":
		width, height, format = 360, 540, "png"
	case "images-hd":
		width, height = 720, 1080
	}
	assetID := id
	if background {
		width = []int{1280, 1920, 2560}[id%3]
		height = width * 9 / 16
		assetID += 10000
	}
	pixels := image.NewRGBA(image.Rect(0, 0, width, height))
	var noise = uint32(Seed + assetID)
	for y := range height {
		for x := range width {
			i := y*pixels.Stride + x*4
			noise ^= noise << 13
			noise ^= noise >> 17
			noise ^= noise << 5
			n := int(noise & 31)
			pixels.Pix[i] = byte((x*123/width + y*88/height + assetID*17 + n) & 255)
			pixels.Pix[i+1] = byte((y*170/height + (x/9+y/21)%13*9 + assetID*29 + n) & 255)
			pixels.Pix[i+2] = byte((x*147/width + (x/17+y/11)%19*7 + assetID*43 + n) & 255)
			pixels.Pix[i+3] = 255
		}
	}
	var data bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&data, pixels, &jpeg.Options{Quality: 80 + id%14})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&data, pixels)
	}
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data.Bytes())
	ref := fmt.Sprintf("covers/%032x-%x.%s", assetID, digest, format)
	if f.Mode == "anomalies" && id == f.Works && background {
		return &ref, nil
	}
	if f.Mode == "anomalies" && id == f.Works-1 && background {
		data.Truncate(16)
	} else if data.Len() > library.MaxCoverBytes {
		return nil, fmt.Errorf("oversize fixture image: %s", ref)
	}
	if err := os.WriteFile(filepath.Join(dir, ref), data.Bytes(), 0600); err != nil {
		return nil, err
	}
	kind := "cover"
	if background {
		kind = "background"
	}
	group := fmt.Sprintf("%s-%dx%d-%s", kind, width, height, format)
	g := f.Images[group]
	g.Count++
	g.Bytes += int64(data.Len())
	f.Images[group] = g
	f.ImageBytes += int64(data.Len())
	return &ref, nil
}
