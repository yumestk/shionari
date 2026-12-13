package backup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestPerformanceBackup(t *testing.T) {
	root := os.Getenv("SHIONARI_PERF_BACKUP_COPY")
	if root == "" {
		t.Skip("set SHIONARI_PERF_BACKUP_COPY to a fresh, disposable copy")
	}
	if !filepath.IsAbs(root) {
		t.Fatal("backup copy requires an absolute path")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), ".shionari-perflab-root")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "perflab-fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Works   int
		Mode    string
		TotalMs int64
		Images  map[string]struct{ Count int }
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Works < 1 {
		t.Fatalf("invalid fixture: %v", err)
	}
	images := 0
	for _, group := range fixture.Images {
		images += group.Count
	}
	ctx := context.Background()
	start := time.Now()
	logPhase := func(phase string, start time.Time) {
		t.Helper()
		t.Logf("PERF phase=%s elapsed_ms=%.3f", phase, float64(time.Since(start).Microseconds())/1000)
	}
	lease, err := OpenLease(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	active, err := lease.ResolveActive(ctx, root)
	if err != nil || active != root {
		t.Fatalf("expected fresh original directory: %s %v", active, err)
	}
	db, err := storage.Open(ctx, filepath.Join(active, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	logPhase("open", start)
	var previous string
	var at time.Time
	store := Store{Root: root, Active: active, Version: "0.1.0-dev", fault: func(point string) error {
		if previous != "" {
			logPhase(previous+"->"+point, at)
		}
		previous, at = point, time.Now()
		return nil
	}}
	path := root + "-export.zip"
	dst, err := store.ProbeDestination(path)
	if err != nil {
		t.Fatal(err)
	}
	maintain := func(fn func() error) error {
		unlock, err := lease.Exclusive()
		if err != nil {
			return err
		}
		defer func() {
			if err := unlock(false); err != nil {
				t.Error(err)
			}
		}()
		return fn()
	}
	start = time.Now()
	err = maintain(func() error { _, err := store.Create(ctx, db, dst, false); return err })
	logPhase("create", start)
	if images > maxEntries-2 || fixture.Mode == "anomalies" {
		if err == nil {
			t.Fatal("invalid backup was accepted")
		}
		if images > maxEntries-2 && !strings.Contains(err.Error(), "图片数量超过备份上限") {
			t.Fatal(err)
		}
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Fatalf("unexpected archive: %v", statErr)
		}
		if current, activeErr := ActiveDirectory(ctx, root); activeErr != nil || current != root {
			t.Fatalf("archive rejection changed active library: %s %v", current, activeErr)
		}
		t.Logf("PERF rejected=%q", err)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	previous = ""
	start = time.Now()
	stage, err := store.Preview(ctx, path)
	logPhase("preview-extract-validate", start)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.Close()
	if stage.Manifest.Works != fixture.Works || stage.Manifest.Resources != images {
		t.Fatal("backup manifest does not match the fixture")
	}
	var payload int64
	for _, file := range stage.Manifest.Files {
		payload += file.Bytes
	}
	t.Logf("PERF archive_bytes=%d expanded_payload_bytes=%d compression_ratio=%.6f", info.Size(), payload, float64(info.Size())/float64(payload))
	previous = ""
	start = time.Now()
	var restore RestoreResult
	err = maintain(func() error {
		var err error
		restore, err = store.Restore(ctx, db, stage)
		return err
	})
	logPhase("restore", start)
	if err != nil || restore.Warning != "" || restore.RollbackPath == "" {
		t.Fatalf("%+v %v", restore, err)
	}
	if _, err := os.Stat(restore.RollbackPath); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("SHIONARI_PERF_LEAVE_PENDING") == "1" {
		pointer, err := os.ReadFile(filepath.Join(root, pointerName))
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSpace(string(pointer))
		if !strings.HasPrefix(name, "gen-") || filepath.Base(name) != name {
			t.Fatalf("invalid active generation pointer: %q", name)
		}
		generation := filepath.Join(root, generations, name)
		if _, err := os.Stat(generation + ".pending"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(generation + ".ready"); !os.IsNotExist(err) {
			t.Fatalf("generation already resolved: %v", err)
		}
		t.Log("PERF pending_generation_left_for_native_first_launch")
		return
	}
	start = time.Now()
	resolved, err := lease.ResolveActive(ctx, root)
	if err != nil || resolved == active {
		t.Fatalf("active generation not switched: %s %v", resolved, err)
	}
	restored, err := storage.Open(ctx, filepath.Join(resolved, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	profile, err := library.New(restored, resolved).Profile(ctx, 2026, time.UTC, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if err != nil || profile.WorkCount != fixture.Works || profile.TotalMs != fixture.TotalMs {
		t.Fatalf("restored profile: count %d, total %d: %v", profile.WorkCount, profile.TotalMs, err)
	}
	logPhase("reopen-and-reconcile", start)
	t.Logf("PERF restored_works=%d restored_total_ms=%d resources=%d", profile.WorkCount, profile.TotalMs, images)
}
