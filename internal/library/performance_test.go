package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/storage"
)

func performanceLibrary(t testing.TB) (*Library, int) {
	t.Helper()
	dir := os.Getenv("SHIONARI_PERF_FIXTURE")
	if dir == "" {
		t.Skip("set SHIONARI_PERF_FIXTURE to a generated fixture")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "perflab-fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Works int }
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Works < 1 {
		t.Fatalf("invalid fixture: %v", err)
	}
	db, err := storage.OpenReadOnly(filepath.Join(dir, "shionari.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(db, dir), fixture.Works
}

func BenchmarkPerformanceLibrary(b *testing.B) {
	lib, works := performanceLibrary(b)
	ctx := context.Background()
	zone := time.FixedZone("UTC+08", 8*3600)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, zone)
	marshal := func(b *testing.B, value any) {
		b.Helper()
		payload, err := json.Marshal(value)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(len(payload)), "payload-B")
		b.ResetTimer()
		for b.Loop() {
			if _, err := json.Marshal(value); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(len(payload)), "payload-B")
	}
	b.Run("List", func(b *testing.B) {
		for b.Loop() {
			result, err := lib.List(ctx)
			if err != nil || len(result) != works {
				b.Fatalf("list length %d: %v", len(result), err)
			}
		}
	})
	b.Run("ListJSON", func(b *testing.B) {
		result, err := lib.List(ctx)
		if err != nil {
			b.Fatal(err)
		}
		marshal(b, result)
	})
	b.Run("Detail", func(b *testing.B) {
		for b.Loop() {
			if _, err := lib.Get(ctx, strconv.Itoa(works)); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("HistoryDense", func(b *testing.B) {
		for b.Loop() {
			if _, err := lib.PlayHistory(ctx, strconv.Itoa(works)); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, year := range []int{2026, 2024} {
		b.Run(fmt.Sprint("Profile", year), func(b *testing.B) {
			for b.Loop() {
				if _, err := lib.Profile(ctx, year, zone, now); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprint("ProfileJSON", year), func(b *testing.B) {
			result, err := lib.Profile(ctx, year, zone, now)
			if err != nil {
				b.Fatal(err)
			}
			marshal(b, result)
		})
	}
	for _, phase := range []struct {
		name string
		run  func(*Profile, *sql.Tx) error
	}{
		{"ProfileSpansAndManual", func(p *Profile, tx *sql.Tx) error { return p.readSpans(ctx, tx, zone) }},
		{"ProfileRecent", func(p *Profile, tx *sql.Tx) error { return p.readRecent(ctx, tx, zone) }},
	} {
		b.Run(phase.name, func(b *testing.B) {
			for b.Loop() {
				tx, err := lib.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
				if err != nil {
					b.Fatal(err)
				}
				p := Profile{Year: 2024, CurrentYear: 2026}
				err = phase.run(&p, tx)
				_ = tx.Rollback()
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

var performanceQueries = []struct{ name, sql string }{
	{"list", workSelect + ` ORDER BY created_at_utc_ms DESC, works.id DESC`},
	{"profile_spans", `SELECT w.id, w.title, p.start_utc_ms, p.credited_ms
		FROM play_sessions s JOIN play_spans p ON p.session_id=s.id
		JOIN works w ON w.id=s.work_id WHERE s.closed_at_utc_ms IS NOT NULL`},
	{"profile_manual", `SELECT m.played_date, m.credited_ms, w.id, w.title
		FROM manual_play_records m JOIN works w ON w.id=m.work_id`},
	{"profile_recent_auto", `WITH recent AS (
			SELECT s.id, s.work_id, s.last_confirmed_at_utc_ms, s.rowid AS ordinal
			FROM play_sessions s WHERE s.closed_at_utc_ms IS NOT NULL
			AND EXISTS (SELECT 1 FROM play_spans p WHERE p.session_id=s.id)
			ORDER BY s.last_confirmed_at_utc_ms DESC, s.rowid DESC LIMIT 5
		)
		SELECT r.id, w.id, w.title, w.cover_ref, r.last_confirmed_at_utc_ms, SUM(p.credited_ms)
		FROM recent r JOIN works w ON w.id=r.work_id JOIN play_spans p ON p.session_id=r.id
		GROUP BY r.id ORDER BY r.last_confirmed_at_utc_ms DESC, r.ordinal DESC`},
	{"profile_recent_manual", `SELECT m.id,w.id,w.title,w.cover_ref,m.played_date,m.credited_ms
		FROM manual_play_records m JOIN works w ON w.id=m.work_id ORDER BY m.played_date DESC,m.id DESC LIMIT 5`},
}

func TestPerformanceQueryPlans(t *testing.T) {
	lib, _ := performanceLibrary(t)
	for _, query := range performanceQueries {
		t.Run(query.name, func(t *testing.T) {
			rows, err := lib.db.Query("EXPLAIN QUERY PLAN " + query.sql)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var id, parent, unused int
				var text string
				if err := rows.Scan(&id, &parent, &unused, &text); err != nil {
					t.Fatal(err)
				}
				t.Logf("%d %d %s", id, parent, text)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPerformanceExportWorks(t *testing.T) {
	output := os.Getenv("SHIONARI_PERF_WORKS_JSON")
	if output == "" {
		t.Skip("set SHIONARI_PERF_WORKS_JSON to an unused output path")
	}
	lib, _ := performanceLibrary(t)
	result, err := lib.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(result); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkPerformanceStatisticsSQL(b *testing.B) {
	lib, _ := performanceLibrary(b)
	ctx := context.Background()
	for _, query := range performanceQueries {
		if query.name == "list" {
			continue
		}
		b.Run(query.name, func(b *testing.B) {
			for b.Loop() {
				rows, err := lib.db.QueryContext(ctx, query.sql)
				if err != nil {
					b.Fatal(err)
				}
				for rows.Next() {
					// Rows.Next executes the SQLite VM and driver conversion.
					// The production profile aggregation and DTO scan are excluded.
				}
				if err := rows.Err(); err != nil {
					b.Fatal(err)
				}
				if err := rows.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
