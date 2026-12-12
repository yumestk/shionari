// Package dictionary imports English JMdict XML and provides comparable local indexes.
package dictionary

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	_ "modernc.org/sqlite"
)

type Spelling struct {
	Text     string   `xml:"keb"`
	Info     []string `xml:"ke_inf"`
	Priority []string `xml:"ke_pri"`
}

type Reading struct {
	Text     string    `xml:"reb"`
	NoKanji  *struct{} `xml:"re_nokanji"`
	Restrict []string  `xml:"re_restr"`
	Info     []string  `xml:"re_inf"`
	Priority []string  `xml:"re_pri"`
}

type Gloss struct {
	Text     string `xml:",chardata"`
	Language string `xml:"lang,attr"`
	Type     string `xml:"g_type,attr"`
}

type Sense struct {
	Spellings []string `xml:"stagk"`
	Readings  []string `xml:"stagr"`
	POS       []string `xml:"pos"`
	Field     []string `xml:"field"`
	Misc      []string `xml:"misc"`
	Dialect   []string `xml:"dial"`
	Note      []string `xml:"s_inf"`
	CrossRefs []string `xml:"xref"`
	Antonyms  []string `xml:"ant"`
	Gloss     []Gloss  `xml:"gloss"`
}

type Entry struct {
	ID        int        `xml:"ent_seq"`
	Spellings []Spelling `xml:"k_ele"`
	Readings  []Reading  `xml:"r_ele"`
	Senses    []Sense    `xml:"sense"`
}

type Metadata struct {
	Source      string
	SHA256      string
	Entries     int
	Keys        int
	Attribution string
	License     string
}

type Hit struct {
	Key   string
	Entry Entry
}

const Attribution = "JMdict © Electronic Dictionary Research and Development Group"
const License = "https://www.edrdg.org/edrdg/licence.html (CC BY-SA 4.0)"
const OfficialSource = "https://www.edrdg.org/pub/Nihongo/JMdict_e.gz"
const schemaVersion = 1

var entityDeclaration = regexp.MustCompile(`<!ENTITY\s+([A-Za-z0-9_-]+)\s+["']`)

func Build(ctx context.Context, input, output, source string) (Metadata, error) {
	var meta Metadata
	file, err := os.Open(input)
	if err != nil {
		return meta, err
	}
	defer file.Close()
	hash := sha256.New()
	gz, err := gzip.NewReader(io.TeeReader(file, hash))
	if err != nil {
		return meta, err
	}
	defer gz.Close()

	temp, err := os.CreateTemp(filepath.Dir(output), ".jmdict-*")
	if err != nil {
		return meta, err
	}
	path := temp.Name()
	defer os.Remove(path)
	if err = temp.Close(); err != nil {
		return meta, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return meta, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return meta, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		PRAGMA user_version=1;
		CREATE TABLE entry(id INTEGER PRIMARY KEY, payload BLOB NOT NULL);
		CREATE TABLE term(key TEXT NOT NULL, id INTEGER NOT NULL, PRIMARY KEY(key,id)) WITHOUT ROWID;
		CREATE TABLE meta(payload TEXT NOT NULL);
	`)
	if err != nil {
		return meta, err
	}
	insertEntry, err := tx.PrepareContext(ctx, "INSERT INTO entry VALUES (?,?)")
	if err != nil {
		return meta, err
	}
	defer insertEntry.Close()
	insertTerm, err := tx.PrepareContext(ctx, "INSERT INTO term VALUES (?,?)")
	if err != nil {
		return meta, err
	}
	defer insertTerm.Close()

	meta = Metadata{Source: source, Attribution: Attribution, License: License}
	decoder := xml.NewDecoder(gz)
	decoder.Entity = make(map[string]string)
	var rootSeen bool
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return meta, fmt.Errorf("read JMdict: %w", err)
		}
		switch token := token.(type) {
		case xml.Directive:
			for _, match := range entityDeclaration.FindAllSubmatch(token, -1) {
				code := string(match[1])
				decoder.Entity[code] = code
			}
		case xml.StartElement:
			if token.Name.Local == "JMdict" {
				rootSeen = true
			}
			if token.Name.Local != "entry" {
				continue
			}
			var entry Entry
			if err := decoder.DecodeElement(&entry, &token); err != nil {
				return meta, err
			}
			var pos []string
			for i := range entry.Senses {
				s := &entry.Senses[i]
				if len(s.POS) > 0 {
					pos = s.POS
				} else {
					s.POS = pos
				}
				glosses := s.Gloss[:0]
				for _, gloss := range s.Gloss {
					if gloss.Language == "" || gloss.Language == "eng" {
						glosses = append(glosses, gloss)
					}
				}
				s.Gloss = glosses
			}
			payload, err := json.Marshal(entry)
			if err != nil {
				return meta, err
			}
			if _, err := insertEntry.ExecContext(ctx, entry.ID, payload); err != nil {
				return meta, err
			}
			keys := make(map[string]bool, len(entry.Spellings)+len(entry.Readings))
			for _, k := range entry.Spellings {
				keys[k.Text] = true
			}
			for _, r := range entry.Readings {
				keys[r.Text] = true
			}
			for _, key := range slices.Sorted(maps.Keys(keys)) {
				if _, err := insertTerm.ExecContext(ctx, key, entry.ID); err != nil {
					return meta, err
				}
				meta.Keys++
			}
			meta.Entries++
		}
	}
	if !rootSeen || meta.Entries == 0 {
		return meta, fmt.Errorf("input is not an English JMdict archive")
	}
	meta.SHA256 = fmt.Sprintf("%x", hash.Sum(nil))
	payload, err := json.Marshal(meta)
	if err != nil {
		return meta, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO meta VALUES (?)", payload); err != nil {
		return meta, err
	}
	if err := tx.Commit(); err != nil {
		return meta, err
	}
	if err := db.Close(); err != nil {
		return meta, err
	}
	return meta, os.Rename(path, output)
}

// Index loads the same SQLite artifact for both alternatives. The optional map
// copies term postings and raw entry JSON at startup.
type Index struct {
	db      *sql.DB
	terms   map[string][]int
	entries map[int][]byte
	Meta    Metadata
}

func Open(ctx context.Context, path, backend string) (*Index, error) {
	if backend != "sqlite" && backend != "memory" {
		return nil, fmt.Errorf("unknown index %q", backend)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String() + "?mode=ro&immutable=1"
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(filepath.ToSlash(path), "/") {
		uri = (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path)}).String() + "?mode=ro&immutable=1"
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	index := &Index{db: db}
	if err := index.load(ctx, backend); err != nil {
		db.Close()
		return nil, err
	}
	return index, nil
}

func (i *Index) Close() error { return i.db.Close() }

func (i *Index) load(ctx context.Context, backend string) error {
	var version int
	if err := i.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != schemaVersion {
		return fmt.Errorf("index schema %d, want %d", version, schemaVersion)
	}
	var meta []byte
	if err := i.db.QueryRowContext(ctx, "SELECT payload FROM meta").Scan(&meta); err != nil {
		return err
	}
	if err := json.Unmarshal(meta, &i.Meta); err != nil {
		return err
	}
	if backend == "sqlite" {
		return nil
	}
	i.terms = make(map[string][]int, i.Meta.Keys)
	i.entries = make(map[int][]byte, i.Meta.Entries)
	entries, err := i.db.QueryContext(ctx, "SELECT id,payload FROM entry")
	if err != nil {
		return err
	}
	defer entries.Close()
	for entries.Next() {
		var id int
		var payload []byte
		if err := entries.Scan(&id, &payload); err != nil {
			return err
		}
		i.entries[id] = payload
	}
	if err := entries.Err(); err != nil {
		return err
	}
	terms, err := i.db.QueryContext(ctx, "SELECT key,id FROM term ORDER BY key,id")
	if err != nil {
		return err
	}
	defer terms.Close()
	for terms.Next() {
		var key string
		var id int
		if err := terms.Scan(&key, &id); err != nil {
			return err
		}
		i.terms[key] = append(i.terms[key], id)
	}
	return terms.Err()
}

// Find performs dictionary retrieval and entry decoding once per distinct ID.
// All keys are generated from real character prefixes or token forms.
func (i *Index) Find(ctx context.Context, keys []string) ([]Hit, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	hits := make([]Hit, 0)
	decoded := make(map[int]Entry)
	add := func(key string, id int, payload []byte) error {
		entry, exists := decoded[id]
		if !exists {
			if err := json.Unmarshal(payload, &entry); err != nil {
				return err
			}
			decoded[id] = entry
		}
		hits = append(hits, Hit{key, entry})
		return nil
	}
	if i.terms != nil {
		for _, key := range keys {
			for _, id := range i.terms[key] {
				if err := add(key, id, i.entries[id]); err != nil {
					return nil, err
				}
			}
		}
		return hits, ctx.Err()
	}
	args := make([]any, len(keys))
	for n, key := range keys {
		args[n] = key
	}
	query := "SELECT term.key,term.id,entry.payload FROM term JOIN entry USING(id) WHERE term.key IN (?" + strings.Repeat(",?", len(keys)-1) + ")"
	rows, err := i.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var id int
		var payload []byte
		if err := rows.Scan(&key, &id, &payload); err != nil {
			return nil, err
		}
		if err := add(key, id, payload); err != nil {
			return nil, err
		}
	}
	return hits, rows.Err()
}
