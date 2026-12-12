package launch

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func BenchmarkPerformanceStatuses(b *testing.B) {
	dir := os.Getenv("SHIONARI_PERF_FIXTURE")
	if dir == "" {
		b.Skip("set SHIONARI_PERF_FIXTURE to a generated fixture")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "perflab-fixture.json"))
	if err != nil {
		b.Fatal(err)
	}
	var info struct{ Works int }
	if err := json.Unmarshal(raw, &info); err != nil || info.Works < 1 {
		b.Fatalf("invalid fixture: %v", err)
	}
	db, err := storage.OpenReadOnly(filepath.Join(dir, "shionari.sqlite"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	service := New(library.New(db, dir), nil)
	defer service.Close()
	for b.Loop() {
		statuses, err := service.Statuses(context.Background())
		if err != nil || len(statuses) != info.Works {
			b.Fatalf("status count %d: %v", len(statuses), err)
		}
	}
}
