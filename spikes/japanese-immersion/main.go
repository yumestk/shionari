package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/yumestk/shionari-immersion-spike/dictionary"
	"github.com/yumestk/shionari-immersion-spike/lookup"
	"github.com/yumestk/shionari-immersion-spike/reading"
)

//go:embed all:frontend/dist
var assets embed.FS

type Reader struct {
	engine     *lookup.Engine
	index      *dictionary.Index
	store      *sql.DB
	window     *application.WebviewWindow
	indexError string
	qaPath     string
	session    *reading.Manager
}

type Status struct {
	Ready   bool   `json:"ready"`
	Message string `json:"message"`
	Entries int    `json:"entries"`
}

type SaveRequest struct {
	Ref      *reading.Ref `json:"ref"`
	Text     string       `json:"text"`
	Position int          `json:"position"`
	ID       int          `json:"id"`
	Sense    int          `json:"sense"`
	Lemma    string       `json:"lemma"`
	Reading  string       `json:"reading"`
}

type Saved struct {
	Key      int64  `json:"key"`
	ID       int    `json:"id"`
	Surface  string `json:"surface"`
	Lemma    string `json:"lemma"`
	Reading  string `json:"reading"`
	Gloss    string `json:"gloss"`
	Text     string `json:"text"`
	Position int    `json:"position"`
	Sense    int    `json:"sense"`
	At       string `json:"at"`
}

func (r *Reader) Status() Status {
	if r.engine == nil {
		return Status{Message: r.indexError}
	}
	return Status{true, "JMdict 可用", r.index.Meta.Entries}
}

func (r *Reader) Lookup(ctx context.Context, text string, position int, ref *reading.Ref) (lookup.Result, error) {
	if ref != nil {
		if err := r.session.PinLine(*ref, text); err != nil {
			return lookup.Result{}, err
		}
	}
	result, err := r.lookupText(ctx, text, position)
	if err == nil && ref != nil && !r.session.Current(ref.Token) {
		return lookup.Result{}, fmt.Errorf("阅读来源已切换")
	}
	return result, err
}

func (r *Reader) lookupText(ctx context.Context, text string, position int) (lookup.Result, error) {
	if r.engine == nil {
		return lookup.Result{}, fmt.Errorf("词典尚未就绪")
	}
	return r.engine.Lookup(ctx, text, position, "C")
}

func (r *Reader) ReadingSnapshot() reading.Snapshot { return r.session.Snapshot() }

func (r *Reader) StartReading(c reading.Config) (reading.Snapshot, error) { return r.session.Start(c) }

func (r *Reader) StopReading() reading.Snapshot { return r.session.Stop() }

func (r *Reader) PasteReading(work, text string) (reading.Snapshot, error) {
	return r.session.Paste(work, text)
}

func (r *Reader) QAWindowClose() error {
	if r.qaPath == "" {
		return fmt.Errorf("native QA disabled")
	}
	r.window.Close()
	return nil
}

// QAAppend stores small batches outside the final Wails bridge response.
func (r *Reader) QAAppend(kind, payload string) error {
	if r.qaPath == "" {
		return fmt.Errorf("native QA disabled")
	}
	var name string
	switch kind {
	case "painted":
		name = "painted.ndjson"
	case "samples":
		name = "samples.ndjson"
	default:
		return fmt.Errorf("unknown native QA evidence kind")
	}
	if len(payload) > 12*1024 || !json.Valid([]byte(payload)) || strings.ContainsRune(payload, '\n') {
		return fmt.Errorf("invalid native QA evidence batch")
	}
	file, err := os.OpenFile(filepath.Join(filepath.Dir(r.qaPath), name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(payload + "\n")
	return err
}

func (r *Reader) QACommitTimings() error {
	if r.qaPath == "" {
		return fmt.Errorf("native QA disabled")
	}
	raw, err := json.Marshal(r.session.Timings())
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(filepath.Dir(r.qaPath), "commit-us.json"), append(raw, '\n'), 0600)
}

func (r *Reader) QAStats() (map[string]uint64, error) {
	if r.qaPath == "" {
		return nil, fmt.Errorf("native QA disabled")
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return map[string]uint64{"goroutines": uint64(runtime.NumGoroutine()), "heapAlloc": stats.HeapAlloc, "heapInuse": stats.HeapInuse}, nil
}

func (r *Reader) Annotate(text string) ([]lookup.Annotation, error) {
	if r.engine == nil {
		return nil, fmt.Errorf("词典尚未就绪")
	}
	return r.engine.Annotate(text)
}

func (r *Reader) PickText() (string, error) {
	path, err := application.Get().Dialog.OpenFile().AttachToWindow(r.window).
		SetTitle("打开 UTF-8 文本").AddFilter("纯文本", "*.txt").PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("无法打开文本文件")
	}
	defer file.Close()
	const limit = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return "", fmt.Errorf("无法读取文本文件")
	}
	if len(data) > limit || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", fmt.Errorf("请选择 64 KiB 内的 UTF-8 纯文本")
	}
	return strings.TrimPrefix(string(data), "\ufeff"), nil
}

func (r *Reader) Save(ctx context.Context, req SaveRequest) error {
	result, err := r.lookupText(ctx, req.Text, req.Position)
	if err != nil {
		return err
	}
	for _, c := range result.Candidates {
		if c.ID != req.ID {
			continue
		}
		for _, variant := range append([]lookup.Variant{c.Variant}, c.Variants...) {
			if variant.Lemma != req.Lemma || variant.Reading != req.Reading {
				continue
			}
			for _, sense := range variant.Senses {
				if sense.Index != req.Sense {
					continue
				}
				persist := func() error {
					_, err := r.store.ExecContext(ctx, `
				INSERT INTO saved(entry_id,surface,lemma,reading,gloss,text,pos,sense,at)
				VALUES (?,?,?,?,?,?,?,?,?) ON CONFLICT(entry_id,text,pos,lemma,reading,sense) DO NOTHING
			`, c.ID, c.Surface, variant.Lemma, variant.Reading, strings.Join(sense.Gloss, "; "), req.Text, req.Position, req.Sense, time.Now().UTC().Format(time.RFC3339))
					return err
				}
				if req.Ref != nil {
					return r.session.WithLine(*req.Ref, req.Text, persist)
				}
				return persist()
			}
		}
	}
	return fmt.Errorf("词条或义项已变化，请重新查词")
}

func (r *Reader) ListSaved(ctx context.Context) ([]Saved, error) {
	rows, err := r.store.QueryContext(ctx, "SELECT key,entry_id,surface,lemma,reading,gloss,text,pos,sense,at FROM saved ORDER BY key DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]Saved, 0)
	for rows.Next() {
		var item Saved
		if err := rows.Scan(&item.Key, &item.ID, &item.Surface, &item.Lemma, &item.Reading, &item.Gloss, &item.Text, &item.Position, &item.Sense, &item.At); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *Reader) DeleteSaved(ctx context.Context, key int64) error {
	_, err := r.store.ExecContext(ctx, "DELETE FROM saved WHERE key = ?", key)
	return err
}

// RecordQA is available only when the binary is launched with an explicit
// output path. The native smoke test sends synthetic input and timing data.
func (r *Reader) RecordQA(payload string) error {
	if r.qaPath == "" {
		return fmt.Errorf("native QA disabled")
	}
	if len(payload) > 1024*1024 || !json.Valid([]byte(payload)) {
		return fmt.Errorf("invalid QA data")
	}
	tmp := r.qaPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(payload+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, r.qaPath)
}

const savedSchema = `CREATE TABLE saved (
		key INTEGER PRIMARY KEY, entry_id INTEGER NOT NULL, surface TEXT NOT NULL, lemma TEXT NOT NULL,
		reading TEXT NOT NULL, gloss TEXT NOT NULL, text TEXT NOT NULL, pos INTEGER NOT NULL, sense INTEGER NOT NULL, at TEXT NOT NULL,
		UNIQUE(entry_id,text,pos,lemma,reading,sense)
	)`

func initStore(store *sql.DB) error {
	tx, err := store.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 1 {
		return tx.Commit()
	}
	if version != 0 {
		return fmt.Errorf("unexpected saved schema %d", version)
	}
	var legacy int
	if err := tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='saved'").Scan(&legacy); err != nil {
		return err
	}
	if legacy != 0 {
		if _, err := tx.Exec("ALTER TABLE saved RENAME TO saved_before_variants"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(savedSchema); err != nil {
		return err
	}
	if legacy != 0 {
		if _, err := tx.Exec("INSERT INTO saved SELECT * FROM saved_before_variants; DROP TABLE saved_before_variants"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("PRAGMA user_version=1"); err != nil {
		return err
	}
	return tx.Commit()
}

func run() error {
	dir := flag.String("data", "", "path to isolated spike data directory")
	qa := flag.String("qa", "", "native QA mode: exercise, reopen, stream, or live")
	qaURL := flag.String("qa-url", "", "native QA loopback endpoint")
	qaSeconds := flag.Int("qa-seconds", 0, "native QA stream duration")
	qaResult := flag.String("qa-result", "", "native QA JSON output path")
	narrow := flag.Bool("narrow", false, "open at narrow reading window width")
	flag.Parse()
	if *qa != "" && *qa != "exercise" && *qa != "reopen" && *qa != "stream" && *qa != "live" {
		return fmt.Errorf("unknown native QA mode")
	}
	if (*qa != "") != (*qaResult != "") {
		return fmt.Errorf("provide both -qa and -qa-result")
	}
	if *dir == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		*dir = filepath.Join(config, "ShionariImmersionSpike01")
	}
	if err := os.MkdirAll(*dir, 0700); err != nil {
		return err
	}
	store, err := sql.Open("sqlite", filepath.Join(*dir, "immersion-saved.sqlite"))
	if err != nil {
		return err
	}
	defer store.Close()
	store.SetMaxOpenConns(1)
	if err := initStore(store); err != nil {
		return err
	}
	r := &Reader{store: store, qaPath: *qaResult, indexError: "未找到有效词典，请先构建实验索引"}
	index, err := dictionary.Open(context.Background(), filepath.Join(*dir, "jmdict.sqlite"), "sqlite")
	if err == nil {
		defer index.Close()
		r.index = index
		r.engine, err = lookup.New(index)
	}
	if err != nil {
		log.Printf("dictionary: %v", err)
	} else {
		log.Printf("JMdict ready: %d entries %s", index.Meta.Entries, index.Meta.SHA256)
	}
	app := application.New(application.Options{
		Name:     "Shionari Reading Spike 02",
		Services: []application.Service{application.NewService(r)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	width, height := 860, 640
	if *narrow {
		width, height = 410, 650
	}
	page := "/"
	if *qa != "" {
		page += "?" + url.Values{"qa": {*qa}, "endpoint": {*qaURL}, "seconds": {fmt.Sprint(*qaSeconds)}}.Encode()
	}
	r.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Shionari Reading Spike 02", URL: page, Width: width, Height: height, MinWidth: 340, MinHeight: 470,
		BackgroundColour: application.NewRGB(16, 26, 39),
	})
	application.RegisterEvent[uint64]("reading:changed")
	r.session = reading.New(func(revision uint64) { r.window.EmitEvent("reading:changed", revision) })
	defer r.session.Close()
	if *qa == "stream" {
		r.session.EnableTimings()
	}
	if _, err := r.session.Start(reading.Config{Work: "rain", Kind: "manual"}); err != nil {
		return err
	}
	return app.Run()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
