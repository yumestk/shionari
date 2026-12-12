package lookup

import (
	"slices"
	"testing"

	"github.com/yumestk/shionari-immersion-spike/dictionary"
)

func TestNormalizedOffsets(t *testing.T) {
	text := "𠮷ホ\u3099タン"
	normalized, starts, ends := normalizedSentence(text)
	if normalized != "𠮷ボタン" || !slices.Equal(starts, []int{0, 1, 3, 4}) || !slices.Equal(ends, []int{1, 3, 4, 5}) {
		t.Fatalf("%q %v %v", normalized, starts, ends)
	}
	s, err := parse(text)
	if err != nil || !slices.Equal(s.offsets, []int{0, 2, 3, 4, 5, 6}) {
		t.Fatalf("%v %v", s.offsets, err)
	}
}

func TestLookupKeepsReadingRestrictedSenses(t *testing.T) {
	entry := dictionary.Entry{
		ID: 1, Spellings: []dictionary.Spelling{{Text: "明日"}},
		Readings: []dictionary.Reading{{Text: "あした"}, {Text: "あす"}},
		Senses: []dictionary.Sense{
			{Gloss: []dictionary.Gloss{{Text: "tomorrow"}}},
			{Readings: []string{"あす"}, Gloss: []dictionary.Gloss{{Text: "near future"}}},
		},
	}
	s, err := parse("明日")
	if err != nil {
		t.Fatal(err)
	}
	got, ok := materialize(s, probe{key: "明日", end: 2, reading: "あした"}, entry)
	if !ok || got.Reading != "あした" || len(got.Senses) != 1 ||
		len(got.Variants) != 1 || got.Variants[0].Reading != "あす" || len(got.Variants[0].Senses) != 2 {
		t.Fatalf("%+v", got)
	}
}
