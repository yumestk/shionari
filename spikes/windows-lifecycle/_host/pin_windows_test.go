package launch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
	"golang.org/x/sys/windows"
)

// Use production launch and reservation checks without the automatic credit policy.
func TestW23Occupancy(t *testing.T) {
	root := os.Getenv("SHIONARI_DATA_DIR")
	dir := filepath.Dir(root)
	if !filepath.IsAbs(root) || filepath.Base(root) != "isolated" {
		t.Fatal("expected synthetic lab")
	}
	if _, err := os.Stat(filepath.Join(dir, "w23.synthetic")); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	lease, err := backup.OpenLease(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	db, err := storage.Open(ctx, filepath.Join(root, backup.DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, root)
	path := filepath.Join(dir, "合成 作品", "entry.exe")
	work, err := lib.Create(ctx, library.WorkInput{Title: "Relay", Progress: "unplayed", LaunchPath: &path})
	if err != nil {
		t.Fatal(err)
	}
	s := newService(lib, nativePlatform(), nil)
	// Drive real refreshes on demand so the two orderings are deterministic.
	s.cancel()
	<-s.done
	defer s.Close()
	if _, err := os.Stat(filepath.Join(dir, "whole")); err == nil {
		s = New(lib, nil)
		defer s.Close()
	}
	if err = s.Start(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Start(ctx, work.ID); err == nil {
		t.Fatal("duplicate start admitted")
	}
	for deadline := time.Now().Add(70 * time.Second); time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		if _, err := os.Stat(filepath.Join(dir, "observe-zero")); err == nil {
			if _, err := s.Statuses(ctx); err != nil {
				t.Fatal(err)
			}
		}
		runs, err := lib.Launches(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 0 {
			return
		}
	}
	t.Fatal("reservation not released")
}

// Added to the test binary by go test -overlay. No service watcher runs here.
func TestW23Pinned(t *testing.T) {
	ctx := t.Context()
	root := os.Getenv("SHIONARI_DATA_DIR")
	dir := filepath.Dir(root)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if !filepath.IsAbs(root) || filepath.Base(root) != "isolated" {
		t.Fatal("expected synthetic lab")
	}
	_, err := os.Stat(filepath.Join(dir, "w23.synthetic"))
	must(err)
	raw, err := os.ReadFile(filepath.Join(dir, "target.json"))
	must(err)
	var proof struct {
		library.ProcessIdentity
		Token, Image string
		Confirmed    bool
	}
	must(json.Unmarshal(raw, &proof))
	lease, err := backup.OpenLease(root)
	must(err)
	defer lease.Close()
	active, err := lease.ResolveActive(ctx, root)
	must(err)
	db, err := storage.Open(ctx, filepath.Join(active, backup.DatabaseName))
	must(err)
	defer db.Close()
	lib := library.New(db, active)
	runs, err := lib.Launches(ctx)
	must(err)
	if len(runs) != 1 {
		t.Fatal("expected one reservation")
	}
	run := runs[0]
	if !proof.Confirmed || run.Token != proof.Token || run.Phase != "running" {
		t.Log("reject binding")
		return
	}
	h, state := openIdentity(proof.ProcessIdentity)
	if state != alive {
		t.Log("reject identity")
		return
	}
	defer windows.CloseHandle(h)
	path := make([]uint16, 32768)
	n := uint32(len(path))
	must(windows.QueryFullProcessImageName(h, 0, &path[0], &n))
	if !strings.EqualFold(windows.UTF16ToString(path[:n]), proof.Image) {
		t.Log("reject image")
		return
	}
	live := func() bool {
		event, err := windows.WaitForSingleObject(h, 0)
		return err == nil && event == uint32(windows.WAIT_TIMEOUT)
	}
	s := Service{lib: lib, os: nativePlatform(), clock: nativePlayClock}
	me, err := s.os.identity()
	must(err)
	timer := playTimer{owner: library.PlayOwner{ID: testToken(), Token: run.Token, ProcessIdentity: me}}
	var first playSample
	claimed, err := lib.SyncPlay(ctx, run, timer.owner, func() (int64, bool) {
		first = s.samplePlay()
		return first.utc, first.valid && live()
	}, s.ownerGone)
	must(err)
	if !claimed {
		t.Log("reject claim")
		return
	}
	timer.claimed = true
	timer.beginSpan(first)
	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); {
		<-ticker.C
		now := s.samplePlay()
		if !now.valid || !live() {
			break
		}
		must(s.advancePlay(ctx, &timer, now))
	}
	// Negative control: let a separate zero observer settle first.
	if _, err := os.Stat(filepath.Join(dir, "observer-first")); err == nil {
		for deadline := time.Now().Add(4 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			left, err := lib.Launches(ctx)
			must(err)
			if len(left) == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("observer did not settle")
			}
		}
	}
	// Loss of one target is not evidence of zero members. Keep the launch.
	must(lib.CloseOwnedPlay(ctx, timer.owner, library.PlayInterrupted, nil, timer.checkpoint()))
	t.Log("target stopped")
}
