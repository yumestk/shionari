// Package lookup resolves a UTF-16 hover offset to dictionary candidates.
package lookup

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"
	"github.com/yumestk/shionari-immersion-spike/dictionary"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
)

const MaxRunes = 4096
const maxSpan = 16

type Engine struct {
	dict      *dictionary.Index
	tokenizer *tokenizer.Tokenizer
}

func New(dict *dictionary.Index) (*Engine, error) {
	t, err := tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
	if err != nil {
		return nil, err
	}
	return &Engine{dict, t}, nil
}

type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type Variant struct {
	Lemma   string    `json:"lemma"`
	Reading string    `json:"reading"`
	POS     []string  `json:"pos"`
	Senses  []Meaning `json:"senses"`
}

type Candidate struct {
	Range
	ID      int    `json:"id"`
	Surface string `json:"surface"`
	Variant
	Variants []Variant `json:"variants,omitempty"`
	Reasons  []string  `json:"reasons"`
	Score    int       `json:"score"`
}

type Meaning struct {
	Index int      `json:"index"`
	Gloss []string `json:"gloss"`
	POS   []string `json:"pos"`
	Notes []string `json:"notes"`
}

type Timings struct {
	MorphCandidates time.Duration
	Dictionary      time.Duration
	Ranking         time.Duration
	Total           time.Duration
	Keys            int
}

type Result struct {
	Candidates []Candidate `json:"candidates"`
	Timings    Timings     `json:"-"`
}

type Annotation struct {
	Range
	Reading string `json:"reading"`
}

type sentence struct {
	runes   []rune
	offsets []int
}

func parse(text string) (sentence, error) {
	if len(text) > MaxRunes*utf8.UTFMax || !utf8.ValidString(text) {
		return sentence{}, fmt.Errorf("invalid or oversized UTF-8 sentence")
	}
	s := sentence{runes: []rune(text), offsets: []int{0}}
	if len(s.runes) > MaxRunes {
		return sentence{}, fmt.Errorf("sentence exceeds %d Unicode code points", MaxRunes)
	}
	offset := 0
	for _, r := range s.runes {
		offset++
		if r > 0xffff {
			offset++
		}
		s.offsets = append(s.offsets, offset)
	}
	return s, nil
}

func japanese(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || strings.ContainsRune("々〆ー", r)
}

func continuation(r rune) bool {
	return japanese(r) || unicode.IsMark(r) || r == 0xff9e || r == 0xff9f
}

func containsKanji(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Han) || r == '々' })
}

func normalize(s string) string { return norm.NFC.String(width.Fold.String(s)) }

func hira(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 0x60
		}
		return r
	}, normalize(s))
}

type morph struct {
	start, end                            int
	surface, lemma, reading, pos, subtype string
}

// normalizedSentence maps each normalized rune to the original NFC segment.
// Combining characters can collapse into one rune without shifting later spans.
func normalizedSentence(text string) (string, []int, []int) {
	if norm.NFC.IsNormalString(text) {
		return text, nil, nil
	}
	var iter norm.Iter
	iter.InitString(norm.NFC, text)
	var normalized strings.Builder
	var starts, ends []int
	var offset int
	for !iter.Done() {
		pos := iter.Pos()
		part := iter.Next()
		after := offset + utf8.RuneCountInString(text[pos:iter.Pos()])
		for range utf8.RuneCount(part) {
			starts = append(starts, offset)
			ends = append(ends, after)
		}
		offset = after
		normalized.Write(part)
	}
	return normalized.String(), starts, ends
}

func (e *Engine) analyze(text string) []morph {
	normalized, starts, ends := normalizedSentence(text)
	raw := e.tokenizer.Tokenize(normalized)
	tokens := make([]morph, 0, len(raw))
	for _, t := range raw {
		lemma, _ := t.BaseForm()
		reading, _ := t.Reading()
		pos := t.POS()
		tag, subtype := "", ""
		if len(pos) > 0 {
			tag = pos[0]
		}
		if len(pos) > 1 {
			subtype = pos[1]
		}
		start, end := t.Start, t.End
		if start >= end {
			continue
		}
		if starts != nil {
			start, end = starts[start], ends[end-1]
		}
		tokens = append(tokens, morph{start, end, t.Surface, lemma, hira(reading), tag, subtype})
	}
	return tokens
}

func (e *Engine) Annotate(text string) ([]Annotation, error) {
	s, err := parse(text)
	if err != nil {
		return nil, err
	}
	var output []Annotation
	for _, t := range e.analyze(text) {
		if t.reading != "" && t.reading != "*" && containsKanji(t.surface) && t.subtype != "固有名詞" && t.end <= len(s.runes) {
			output = append(output, Annotation{Range{s.offsets[t.start], s.offsets[t.end]}, t.reading})
		}
	}
	return output, nil
}

type probe struct {
	key                  string
	start, end           int
	reason, reading, pos string
	weight               int
}

func addToken(out []probe, t morph, end int, group bool) []probe {
	if group {
		if t.lemma != "" && t.lemma != "*" {
			return append(out, probe{normalize(t.lemma), t.start, end, "词典形及后续助动成分", "", t.pos, 44})
		}
		return out
	}
	out = append(out, probe{normalize(t.surface), t.start, t.end, "分词表面形", t.reading, t.pos, 48})
	if t.lemma != "" && t.lemma != "*" && t.lemma != t.surface {
		out = append(out, probe{normalize(t.lemma), t.start, t.end, "分词词典形", "", t.pos, 55})
	}
	if !containsKanji(t.surface) && t.reading != "" && t.reading != "*" && t.reading != t.surface {
		out = append(out, probe{t.reading, t.start, t.end, "分词读音", t.reading, t.pos, 14})
	}
	return out
}

func joinable(t morph) bool {
	return t.pos == "助動詞" || (t.pos == "動詞" && (t.subtype == "非自立" || t.subtype == "接尾")) ||
		(t.pos == "助詞" && t.subtype == "接続助詞" && (t.surface == "て" || t.surface == "で"))
}

func candidates(s sentence, offset int, strategy string, tokens []morph) []probe {
	var probes []probe
	starts, ends := make(map[int]morph), make(map[int]bool)
	for i, t := range tokens {
		starts[t.start] = t
		ends[t.end] = true
		if offset >= t.start && offset < t.end {
			probes = addToken(probes, t, t.end, false)
		}
		if strategy != "C" || (t.pos != "動詞" && t.pos != "形容詞") || t.start > offset || t.end >= t.start+maxSpan {
			continue
		}
		last := t.end
		for _, next := range tokens[i+1:] {
			if next.start != last || next.end-t.start > maxSpan || !joinable(next) {
				break
			}
			last = next.end
		}
		if last > t.end && offset < last {
			p := addToken(nil, t, last, true)
			// The narrower candidate remains ahead for casual te-clause
			// boundaries unless the analysis supports an inflection span.
			if len(p) > 0 {
				if offset >= t.end {
					p[0].weight += 25
				} else if t.surface == t.lemma {
					p[0].weight -= 16
				}
			}
			probes = append(probes, p...)
		}
	}
	if strategy == "A" {
		return probes
	}

	for start := offset; start >= 0 && offset-start < maxSpan && continuation(s.runes[start]); start-- {
		if !japanese(s.runes[start]) {
			continue
		}
		for end := start + 1; end <= len(s.runes) && end-start <= maxSpan && continuation(s.runes[end-1]); end++ {
			if end <= offset || (end < len(s.runes) && unicode.IsMark(s.runes[end])) {
				continue
			}
			text := string(s.runes[start:end])
			p := probe{key: normalize(text), start: start, end: end, reason: "原文前缀", weight: 24}
			if t, ok := starts[start]; ok && ends[end] {
				p.reason = "贴合分词边界的原文前缀"
				p.weight += 28
				if t.pos == "名詞" && t.end < end && containsKanji(text) {
					p.weight += 14
				}
				if t.end == end {
					p.pos = t.pos
					p.reading = t.reading
				}
			}
			probes = append(probes, p)
		}
	}
	return probes
}

func posGroup(raw string) string {
	switch {
	case strings.HasPrefix(raw, "v1"), strings.HasPrefix(raw, "v2"), strings.HasPrefix(raw, "v4"), strings.HasPrefix(raw, "v5"), strings.HasPrefix(raw, "vs"), strings.HasPrefix(raw, "vk"), strings.HasPrefix(raw, "vi"), strings.HasPrefix(raw, "vt"), raw == "vz":
		return "動詞"
	case strings.HasPrefix(raw, "adj-i"):
		return "形容詞"
	case raw == "n", strings.HasPrefix(raw, "n-"), raw == "pn":
		return "名詞"
	case strings.HasPrefix(raw, "prt"):
		return "助詞"
	case strings.HasPrefix(raw, "adv"):
		return "副詞"
	case raw == "int":
		return "感動詞"
	case raw == "aux-v":
		return "助動詞"
	case raw == "conj":
		return "接続詞"
	default:
		return ""
	}
}

func spellingPairs(entry dictionary.Entry, key string) [][2]string {
	var pairs [][2]string
	for _, r := range entry.Readings {
		if r.Text == key && (r.NoKanji != nil || len(entry.Spellings) == 0) {
			pairs = append(pairs, [2]string{"", r.Text})
		}
		if r.NoKanji != nil {
			continue
		}
		for _, k := range entry.Spellings {
			if key != k.Text && key != r.Text {
				continue
			}
			if len(r.Restrict) > 0 && !slices.Contains(r.Restrict, k.Text) {
				continue
			}
			pairs = append(pairs, [2]string{k.Text, r.Text})
		}
	}
	return pairs
}

func priority(entry dictionary.Entry, pair [2]string) int {
	for _, k := range entry.Spellings {
		if k.Text == pair[0] && len(k.Priority) > 0 {
			return 4
		}
	}
	for _, r := range entry.Readings {
		if r.Text == pair[1] && len(r.Priority) > 0 {
			return 4
		}
	}
	return 0
}

func materialize(s sentence, p probe, entry dictionary.Entry) (Candidate, bool) {
	var best Candidate
	var variants []Variant
	for _, pair := range spellingPairs(entry, p.key) {
		var meanings []Meaning
		var pos []string
		posMatch := false
		kanaUsual := false
		for i, sense := range entry.Senses {
			if len(sense.Spellings) > 0 && !slices.Contains(sense.Spellings, pair[0]) {
				continue
			}
			if len(sense.Readings) > 0 && !slices.Contains(sense.Readings, pair[1]) {
				continue
			}
			if slices.Contains(sense.Misc, "uk") {
				kanaUsual = true
			}
			if len(sense.Gloss) == 0 {
				continue
			}
			var glosses []string
			for _, g := range sense.Gloss {
				glosses = append(glosses, g.Text)
			}
			notes := slices.Concat(sense.Note, sense.Field, sense.Misc, sense.Dialect)
			meanings = append(meanings, Meaning{i, glosses, sense.POS, notes})
			for _, tag := range sense.POS {
				if !slices.Contains(pos, tag) {
					pos = append(pos, tag)
				}
				if p.pos != "" && posGroup(tag) == p.pos {
					posMatch = true
				}
			}
		}
		if len(meanings) == 0 {
			continue
		}
		lemma := pair[0]
		if lemma == "" {
			lemma = pair[1]
		}
		score := p.weight + min(8, p.end-p.start)*6
		reasons := []string{p.reason}
		if p.key != lemma {
			score -= 3
			reasons = append(reasons, "假名索引")
		}
		if kanaUsual && p.key == pair[1] && !containsKanji(p.key) {
			lemma = p.key
			score += 3
		}
		if p.reading != "" && p.reading == hira(pair[1]) {
			score += 9
			reasons = append(reasons, "读音相符")
		}
		if posMatch {
			score += 12
			reasons = append(reasons, "词性相符")
		}
		if p.pos != "" && !posMatch {
			score -= 5
		}
		if bonus := priority(entry, pair); bonus > 0 {
			score += bonus
			reasons = append(reasons, "词典优先标记")
		}
		var variantLemma = lemma
		if pair[0] != "" {
			variantLemma = pair[0]
		}
		variant := Variant{variantLemma, pair[1], pos, meanings}
		if !slices.ContainsFunc(variants, func(prior Variant) bool {
			return prior.Lemma == variant.Lemma && prior.Reading == variant.Reading && slices.EqualFunc(prior.Senses, variant.Senses, func(a, b Meaning) bool { return a.Index == b.Index })
		}) {
			variants = append(variants, variant)
		}
		c := Candidate{Range{s.offsets[p.start], s.offsets[p.end]}, entry.ID, string(s.runes[p.start:p.end]), Variant{lemma, pair[1], pos, meanings}, nil, reasons, score}
		if best.ID == 0 || precedes(c, best) {
			best = c
		}
	}
	for _, v := range variants {
		if (v.Lemma == best.Lemma || v.Reading == best.Lemma) && v.Reading == best.Reading &&
			slices.EqualFunc(v.Senses, best.Senses, func(a, b Meaning) bool { return a.Index == b.Index }) {
			continue
		}
		best.Variants = append(best.Variants, v)
	}
	return best, best.ID != 0
}

func precedes(a, b Candidate) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if a.Start != b.Start {
		return a.Start < b.Start
	}
	if a.End != b.End {
		return a.End > b.End
	}
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	if a.Lemma != b.Lemma {
		return a.Lemma < b.Lemma
	}
	return a.Reading < b.Reading
}

func (e *Engine) Lookup(ctx context.Context, text string, position int, strategy string) (result Result, err error) {
	started := time.Now()
	defer func() { result.Timings.Total = time.Since(started) }()
	result.Candidates = make([]Candidate, 0)
	if strategy != "A" && strategy != "B" && strategy != "C" {
		return result, fmt.Errorf("unknown lookup strategy %q", strategy)
	}
	s, err := parse(text)
	if err != nil {
		return result, err
	}
	offset, ok := slices.BinarySearch(s.offsets, position)
	if !ok || offset == len(s.runes) {
		return result, fmt.Errorf("offset is not a character start")
	}
	if !continuation(s.runes[offset]) {
		return result, nil
	}
	var tokens []morph
	if strategy != "B" {
		tokens = e.analyze(text)
	}
	probes := candidates(s, offset, strategy, tokens)
	byKey := make(map[string][]probe)
	var keys []string
	for _, p := range probes {
		if p.key == "" {
			continue
		}
		if byKey[p.key] == nil {
			keys = append(keys, p.key)
		}
		byKey[p.key] = append(byKey[p.key], p)
	}
	result.Timings.Keys = len(keys)
	result.Timings.MorphCandidates = time.Since(started)
	start := time.Now()
	hits, err := e.dict.Find(ctx, keys)
	result.Timings.Dictionary = time.Since(start)
	if err != nil {
		return result, err
	}
	start = time.Now()
	best := make(map[int]Candidate)
	for _, hit := range hits {
		for _, p := range byKey[hit.Key] {
			c, ok := materialize(s, p, hit.Entry)
			if !ok {
				continue
			}
			if prior, found := best[c.ID]; !found || precedes(c, prior) {
				best[c.ID] = c
			}
		}
	}
	for _, c := range best {
		result.Candidates = append(result.Candidates, c)
	}
	sort.Slice(result.Candidates, func(i, j int) bool { return precedes(result.Candidates[i], result.Candidates[j]) })
	if len(result.Candidates) > 8 {
		result.Candidates = result.Candidates[:8]
	}
	result.Timings.Ranking = time.Since(start)
	return result, nil
}
