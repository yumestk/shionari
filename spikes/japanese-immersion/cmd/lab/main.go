// lab builds the index and reproduces the spike measurements outside the GUI.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/yumestk/shionari-immersion-spike/dictionary"
	"github.com/yumestk/shionari-immersion-spike/lookup"
)

type Case struct {
	ID       string
	Category string
	Text     string
	Position int
	Start    int
	End      int
	Accept   []string
	Note     string
	EntryIDs []int
}

func units(text string) int { return len(utf16.Encode([]rune(text))) }

func corpus(path, split, labels string) ([]Case, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	ids := make(map[int][]int)
	if labels != "" {
		data, err := os.ReadFile(labels)
		if err != nil {
			return nil, "", err
		}
		for i, row := range strings.Split(string(data), "\n") {
			if row == "" || strings.HasPrefix(row, "#") {
				continue
			}
			line, list, ok := strings.Cut(row, "\t")
			n, err := strconv.Atoi(line)
			if !ok || err != nil || n < 1 {
				return nil, "", fmt.Errorf("invalid entry ID line %d", i+1)
			}
			for _, id := range strings.Split(list, "|") {
				value, err := strconv.Atoi(id)
				if err != nil || value <= 0 {
					return nil, "", fmt.Errorf("invalid entry ID %q", id)
				}
				ids[n] = append(ids[n], value)
			}
		}
	}
	var cases []Case
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 5 || len(fields) > 6 {
			return nil, "", fmt.Errorf("invalid corpus line %d", i+1)
		}
		if fields[0] != split {
			continue
		}
		word, text := strings.ReplaceAll(fields[2], "↵", "\n"), strings.ReplaceAll(fields[4], "↵", "\n")
		before, after, ok := strings.Cut(text, word)
		if !ok || strings.Contains(after, word) {
			return nil, "", fmt.Errorf("ambiguous span on line %d", i+1)
		}
		start := units(before)
		inside := []rune(word)
		positions := []int{start}
		if len(inside) > 1 {
			positions = append(positions, start+units(string(inside[:len(inside)-1])))
		}
		note := ""
		if len(fields) == 6 {
			note = fields[5]
		}
		for n, pos := range positions {
			cases = append(cases, Case{fmt.Sprintf("%d-%d", i+1, n+1), fields[1], text, pos, start, start + units(word), strings.Split(fields[3], "|"), note, ids[i+1]})
		}
	}
	if len(cases) == 0 {
		return nil, "", fmt.Errorf("empty split %q", split)
	}
	return cases, fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func correct(test Case, c lookup.Candidate) bool {
	if len(test.EntryIDs) > 0 {
		return slices.Contains(test.EntryIDs, c.ID)
	}
	for _, a := range test.Accept {
		lemma, reading, _ := strings.Cut(a, "@")
		if lemma == c.Lemma && (reading == "" || reading == c.Reading) {
			return true
		}
	}
	return false
}

type Counts struct {
	Cases           int
	Positive        int
	Top1            int
	Top3            int
	Lemma           int
	Span            int
	NoMatch         int
	PositiveMiss    int
	NegativeCorrect int
}

type Judgement struct {
	ID       string
	Strategy string
	Category string
	Position int
	Top      []string
	TopSpan  *lookup.Range
	Rank     int
	TopLemma bool
	Span     bool
	Empty    bool
	Negative bool
}

func (m *Counts) add(j Judgement) {
	m.Cases++
	if j.Empty {
		m.NoMatch++
	}
	if j.Negative {
		if j.Empty {
			m.NegativeCorrect++
		}
		return
	}
	m.Positive++
	if j.Empty {
		m.PositiveMiss++
	}
	if j.Rank == 1 {
		m.Top1++
	}
	if j.Rank > 0 && j.Rank <= 3 {
		m.Top3++
	}
	if j.TopLemma {
		m.Lemma++
	}
	if j.Span {
		m.Span++
	}
}

func eval(ctx context.Context, e *lookup.Engine, cases []Case, hash, split string, meta dictionary.Metadata) error {
	type Strategy struct {
		Total      Counts
		ByCategory map[string]*Counts
	}
	stats := make(map[string]*Strategy)
	var raw []Judgement
	for _, strategy := range []string{"A", "B", "C"} {
		s := &Strategy{ByCategory: make(map[string]*Counts)}
		stats[strategy] = s
		for _, tc := range cases {
			result, err := e.Lookup(ctx, tc.Text, tc.Position, strategy)
			if err != nil {
				return fmt.Errorf("%s/%s: %w", strategy, tc.ID, err)
			}
			j := Judgement{ID: tc.ID, Strategy: strategy, Category: tc.Category, Position: tc.Position, Empty: len(result.Candidates) == 0, Negative: tc.Accept[0] == "-"}
			for rank, c := range result.Candidates {
				if rank < 3 {
					j.Top = append(j.Top, fmt.Sprintf("%d/%s@%s", c.ID, c.Lemma, c.Reading))
				}
				sameSpan := c.Start == tc.Start && c.End == tc.End
				lemma, _, _ := strings.Cut(tc.Accept[0], "@")
				lemmaCorrect := false
				for _, a := range tc.Accept {
					l, _, _ := strings.Cut(a, "@")
					if l == c.Lemma {
						lemmaCorrect = true
					}
				}
				if rank == 0 {
					j.TopSpan = &c.Range
					j.TopLemma = lemma != "-" && lemmaCorrect
					j.Span = sameSpan
				}
				if j.Rank == 0 && correct(tc, c) {
					j.Rank = rank + 1
				}
			}
			if s.ByCategory[tc.Category] == nil {
				s.ByCategory[tc.Category] = &Counts{}
			}
			s.ByCategory[tc.Category].add(j)
			s.Total.add(j)
			raw = append(raw, j)
		}
	}
	return emit(map[string]any{"index": meta, "split": split, "corpus_sha256": hash, "strategies": stats, "rows": raw, "entry_id_cases": countEntryIDCases(cases)})
}

func countEntryIDCases(cases []Case) int {
	count := 0
	for _, c := range cases {
		if len(c.EntryIDs) > 0 {
			count++
		}
	}
	return count
}

func percentiles(values []int64) map[string]int64 {
	slices.Sort(values)
	pick := func(p float64) int64 { return values[int(math.Ceil(p*float64(len(values))))-1] }
	return map[string]int64{"p50": pick(.5), "p95": pick(.95), "p99": pick(.99), "max": values[len(values)-1]}
}

func residentBytes() int64 {
	if runtime.GOOS != "darwin" {
		return 0
	}
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		return 0
	}
	kib, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0
	}
	return kib * 1024
}

func bench(ctx context.Context, path, backend string, cases []Case, count int) error {
	if count < 100 {
		return fmt.Errorf("use at least 100 benchmark queries")
	}
	start := time.Now()
	index, err := dictionary.Open(ctx, path, backend)
	if err != nil {
		return err
	}
	defer index.Close()
	opened := time.Since(start)
	start = time.Now()
	e, err := lookup.New(index)
	if err != nil {
		return err
	}
	morphInit := time.Since(start)
	start = time.Now()
	if _, err := e.Lookup(ctx, cases[0].Text, cases[0].Position, "C"); err != nil {
		return err
	}
	first := time.Since(start)
	var baseline runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&baseline)
	baselineResident := residentBytes()

	metrics := make(map[string][]int64)
	record := func(label string, d time.Duration) { metrics[label] = append(metrics[label], d.Nanoseconds()) }
	random := rand.New(rand.NewPCG(171, 46))
	start = time.Now()
	for n := 0; n < count; n++ {
		tc := cases[random.IntN(len(cases))]
		r, err := e.Lookup(ctx, tc.Text, tc.Position, "C")
		if err != nil {
			return err
		}
		record("morph_and_candidates", r.Timings.MorphCandidates)
		record("dictionary_in_lookup", r.Timings.Dictionary)
		record("rank", r.Timings.Ranking)
		record("full", r.Timings.Total)
	}
	burst := time.Since(start)
	for n := 0; n < count; n++ {
		tc := cases[n%len(cases)]
		var key string
		for _, choice := range tc.Accept {
			if choice != "-" {
				key, _, _ = strings.Cut(choice, "@")
				break
			}
		}
		if key == "" {
			continue
		}
		var prefixes []string
		for i := range key {
			if i > 0 {
				prefixes = append(prefixes, key[:i])
			}
		}
		prefixes = append(prefixes, key)
		start = time.Now()
		if _, err := index.Find(ctx, []string{key}); err != nil {
			return err
		}
		record("exact_index", time.Since(start))
		start = time.Now()
		if _, err := index.Find(ctx, prefixes); err != nil {
			return err
		}
		record("batched_prefix_index", time.Since(start))
	}
	long := strings.Repeat("誰にも見せるつもりのない絵を見られてしまった。", 40)
	for n := 0; n < 100; n++ {
		start = time.Now()
		if _, err := e.Annotate(long); err != nil {
			return err
		}
		record("long_morph_and_annotation", time.Since(start))
	}
	var stable runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&stable)
	finalResident := residentBytes()
	p := make(map[string]map[string]int64)
	for label, values := range metrics {
		p[label] = percentiles(slices.Clone(values))
	}
	return emit(map[string]any{
		"backend": backend, "index": index.Meta, "queries": count, "os": runtime.GOOS, "arch": runtime.GOARCH, "go": runtime.Version(),
		"index_open_ns": opened.Nanoseconds(), "tokenizer_init_ns": morphInit.Nanoseconds(), "first_query_ns": first.Nanoseconds(),
		"burst_ns": burst.Nanoseconds(), "go_heap_after_first_gc_bytes": baseline.HeapAlloc, "go_heap_after_burst_gc_bytes": stable.HeapAlloc,
		"rss_after_first_gc_bytes": baselineResident, "rss_after_burst_gc_bytes": finalResident,
		"long_sentence_runes": len([]rune(long)), "percentiles_ns": p, "samples_ns": metrics,
	})
}

func emit(data any) error {
	w := bufio.NewWriter(os.Stdout)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		return err
	}
	return w.Flush()
}

func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("use lab build, eval, bench or cases")
	}
	f := flag.NewFlagSet(os.Args[1], flag.ContinueOnError)
	indexPath := f.String("index", "data/jmdict.sqlite", "dictionary index")
	source := f.String("source", dictionary.OfficialSource, "JMdict origin recorded in the index")
	input := f.String("input", "data/JMdict_e.gz", "official English gzipped JMdict")
	corpusPath := f.String("corpus", "corpus/dialogue.tsv", "labelled source")
	labels := f.String("entry-ids", "corpus/entry-ids.tsv", "optional entry ID adjudication, empty for lexical labels")
	query := f.String("text", "", "original sentence (lookup)")
	position := f.Int("position", 0, "UTF-16 cursor offset (lookup)")
	method := f.String("strategy", "C", "A, B, or C (lookup)")
	split := f.String("split", "dev", "dev or holdout")
	backend := f.String("backend", "sqlite", "sqlite or memory")
	count := f.Int("queries", 2000, "uncached queries")
	if err := f.Parse(os.Args[2:]); err != nil {
		return err
	}
	ctx := context.Background()
	if os.Args[1] == "build" {
		if err := os.MkdirAll(filepath.Dir(*indexPath), 0700); err != nil {
			return err
		}
		start := time.Now()
		meta, err := dictionary.Build(ctx, *input, *indexPath, *source)
		if err != nil {
			return err
		}
		info, err := os.Stat(*indexPath)
		if err != nil {
			return err
		}
		return emit(map[string]any{"metadata": meta, "build_ns": time.Since(start).Nanoseconds(), "index_bytes": info.Size()})
	}
	if os.Args[1] == "lookup" {
		d, err := dictionary.Open(ctx, *indexPath, *backend)
		if err != nil {
			return err
		}
		defer d.Close()
		e, err := lookup.New(d)
		if err != nil {
			return err
		}
		result, err := e.Lookup(ctx, *query, *position, *method)
		if err != nil {
			return err
		}
		return emit(result)
	}
	cases, hash, err := corpus(*corpusPath, *split, *labels)
	if err != nil {
		return err
	}
	switch os.Args[1] {
	case "cases":
		return emit(cases)
	case "bench":
		return bench(ctx, *indexPath, *backend, cases, *count)
	case "eval":
		d, err := dictionary.Open(ctx, *indexPath, *backend)
		if err != nil {
			return err
		}
		defer d.Close()
		e, err := lookup.New(d)
		if err != nil {
			return err
		}
		return eval(ctx, e, cases, hash, *split, d.Meta)
	default:
		return fmt.Errorf("unknown subcommand")
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
