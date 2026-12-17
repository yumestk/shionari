//go:build phase7qa

package library_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

type ledger struct {
	t    *testing.T
	db   *sql.DB
	a, b *library.Library
}

func testLedger(t *testing.T) ledger {
	t.Helper()
	dir := t.TempDir()
	open := func() *sql.DB {
		db, err := storage.Open(t.Context(), filepath.Join(dir, "ledger.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	return ledger{t, db, library.New(db, dir), library.New(open(), dir)}
}
func (l ledger) check(err error) {
	l.t.Helper()
	if err != nil {
		l.t.Fatal(err)
	}
}
func (l ledger) reserve(stage string) library.Launch {
	ctx := l.t.Context()
	path := "game.exe"
	work, err := l.a.Create(ctx, library.WorkInput{Title: "合成", LaunchPath: &path})
	l.check(err)
	run, _, err := l.a.ReserveLaunch(ctx, work.ID, library.ProcessIdentity{PID: 2, Created: 22})
	l.check(err)
	if stage != "starting" {
		l.check(l.a.PrepareLaunch(ctx, run.Token, library.ProcessIdentity{PID: 3, Created: 33}))
	}
	if stage == "running" {
		l.check(l.a.ActivateLaunch(ctx, run.Token))
	}
	return l.read(run.Token)
}
func (l ledger) read(token string) library.Launch {
	runs, err := l.b.Launches(l.t.Context())
	l.check(err)
	for _, run := range runs {
		if run.Token == token {
			return run
		}
	}
	l.t.Fatal("missing token")
	return library.Launch{}
}
func (l ledger) bind(run library.Launch, pid uint32) library.Launch {
	l.check(l.a.BindPlayTarget(l.t.Context(), run, library.PlayBinding{ProcessIdentity: library.ProcessIdentity{PID: pid, Created: 333}, Image: "game.exe", Scope: "boot/user"}))
	return l.read(run.Token)
}
func claim(ctx context.Context, lib *library.Library, run library.Launch, id string, dead bool, at int64) (bool, error) {
	return lib.SyncPlay(ctx, run, library.PlayOwner{ID: id, Token: run.Token, Epoch: run.Epoch, ProcessIdentity: library.ProcessIdentity{PID: 10, Created: 11}},
		func() (int64, bool) { return at, true }, func(library.ProcessIdentity) bool { return dead })
}
func checkpoint(run library.Launch, id string, at int64) library.PlayCheckpoint {
	return library.PlayCheckpoint{PlayOwner: library.PlayOwner{ID: id, Token: run.Token, Epoch: run.Epoch, ProcessIdentity: library.ProcessIdentity{PID: 10, Created: 11}}, Sequence: 1, Start: at, Credited: 5000, Confirmed: at + 5000, UptimeMS: at + 5000}
}

func TestPhase7StopAllStages(t *testing.T) {
	l := testLedger(t)
	ctx := t.Context()
	var request library.StopRequest
	pending := l.reserve("starting")
	assigned := l.reserve("assigned")
	active := l.bind(l.reserve("running"), 3)
	ok, err := claim(ctx, l.a, active, "old", false, 1000)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	point := checkpoint(active, "old", 1000)
	l.check(l.a.CheckpointPlay(ctx, point))
	_, err = l.db.Exec("CREATE TRIGGER stop_fault BEFORE UPDATE OF stopped ON v9_launches BEGIN SELECT RAISE(ABORT, 'stop failed'); END")
	l.check(err)
	if l.b.StopAllPlay(ctx, &request) == nil {
		t.Fatal("ignored stop fault")
	}
	h, err := l.a.PlayHistory(ctx, active.WorkID)
	l.check(err)
	if h.Current == nil || h.Current.CreditedMs != 5000 || l.read(active.Token).Stopped {
		t.Fatal("partial stop", h)
	}
	_, err = l.db.Exec("DROP TRIGGER stop_fault")
	l.check(err)
	l.check(l.b.StopAllPlay(ctx, &request))
	l.check(l.b.StopAllPlay(ctx, &request))
	l.check(l.a.PrepareLaunch(ctx, pending.Token, library.ProcessIdentity{PID: 7, Created: 77}))
	l.check(l.a.ActivateLaunch(ctx, pending.Token))
	l.check(l.a.ActivateLaunch(ctx, assigned.Token))
	for _, r := range []library.Launch{active, pending, assigned} {
		got := l.read(r.Token)
		if !got.Stopped || got.Phase != "running" {
			t.Fatal("stop lost or game released", got)
		}
		if err := l.a.BindPlayTarget(ctx, got, active.Target); !errors.Is(err, library.ErrLaunchChanged) {
			t.Fatal("resurrected", err)
		}
		if ok, err := claim(ctx, l.a, got, "revive", true, 12000); ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if err := l.a.ReleaseObservedLaunch(ctx, active, library.PlaySettlement{Reason: library.PlayJobEmpty}); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal("obsolete release", err)
	}
	h, err = l.a.PlayHistory(ctx, active.WorkID)
	l.check(err)
	if h.Current != nil || h.SettledMs != 5000 || len(h.History) != 1 || *h.History[0].EndReason != library.PlayManagerClosed {
		t.Fatal(h)
	}
	next := l.bind(l.reserve("running"), 4)
	if ok, err := claim(ctx, l.b, next, "later", false, 20000); !ok || err != nil {
		t.Fatal("new launch inherited stop", ok, err)
	}
	// Replay a committed request after its acknowledgement was lost.
	l.check(l.b.StopAllPlay(ctx, &request))
	if got := l.read(next.Token); got.Stopped || got.SessionID != "later" {
		t.Fatal("replayed stop affected a later launch", got)
	}
}

func TestPhase7HandoffAndRetarget(t *testing.T) {
	l := testLedger(t)
	ctx := t.Context()
	r := l.reserve("running")
	if ok, err := claim(ctx, l.a, r, "unverified", false, 0); ok || err != nil {
		t.Fatal(ok, err)
	}
	r = l.bind(r, 3)
	var wg sync.WaitGroup
	winners := make(chan string, 2)
	for name, lib := range map[string]*library.Library{"a": l.a, "b": l.b} {
		wg.Go(func() {
			ok, err := claim(ctx, lib, r, name, false, 1000)
			if err != nil {
				t.Error(err)
			}
			if ok {
				winners <- name
			}
		})
	}
	wg.Wait()
	close(winners)
	if len(winners) != 1 {
		t.Fatal("claim count", len(winners))
	}
	point := checkpoint(r, <-winners, 1000)
	l.check(l.a.CheckpointPlay(ctx, point))
	r = l.read(r.Token)
	if r.FloorMS != 6000 {
		t.Fatal("lost floor", r)
	}
	if ok, err := claim(ctx, l.b, r, "takeover", true, 30000); !ok || err != nil {
		t.Fatal(err, ok)
	}
	fresh := checkpoint(r, "takeover", 30000)
	rewind := fresh
	rewind.UptimeMS = 5000
	if err := l.b.CheckpointPlay(ctx, rewind); !errors.Is(err, library.ErrPlayChanged) {
		t.Fatal("backdated", err)
	}
	l.check(l.b.CheckpointPlay(ctx, fresh))
	r = l.read(r.Token)
	replacement := l.bind(r, 4)
	if replacement.Epoch <= r.Epoch || replacement.FloorMS != 35000 {
		t.Fatal("stale epoch", replacement)
	}
	if ok, err := claim(ctx, l.a, r, "late", true, 45000); ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := claim(ctx, l.a, replacement, "new", false, 45000); !ok || err != nil {
		t.Fatal(ok, err)
	}
	fresh.Revision++
	fresh.Credited += 1000
	fresh.Confirmed++
	fresh.UptimeMS++
	if err := l.b.CheckpointPlay(ctx, fresh); !errors.Is(err, library.ErrPlayChanged) {
		t.Fatal("late credit", err)
	}
	if err := l.a.ReleaseObservedLaunch(ctx, r, library.PlaySettlement{Reason: library.PlayJobEmpty}); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal("late settlement", err)
	}
	h, err := l.b.PlayHistory(ctx, r.WorkID)
	l.check(err)
	if h.Current == nil || h.Current.ID != "new" || h.Current.CreditedMs != 0 || h.SettledMs != 10000 || len(h.History) != 2 {
		t.Fatal(h)
	}
}

func TestPhase7StaleAuthorityCannotSettle(t *testing.T) {
	ctx := t.Context()
	l := testLedger(t)
	r := l.bind(l.reserve("running"), 31)
	ok, err := claim(ctx, l.a, r, "first", false, 1000)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	point := checkpoint(r, "first", 1000)
	bad := point
	bad.Epoch++
	if err := l.a.CheckpointPlay(ctx, bad); !errors.Is(err, library.ErrPlayChanged) {
		t.Fatal("wrong epoch checkpoint", err)
	}
	if err := l.a.CloseOwnedPlay(ctx, bad.PlayOwner, library.PlayInterrupted, nil, nil); !errors.Is(err, library.ErrPlayChanged) {
		t.Fatal("wrong epoch close", err)
	}
	l.check(l.a.CheckpointPlay(ctx, point))
	old := l.read(r.Token)
	ok, err = claim(ctx, l.b, old, "second", true, 20000)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	current := l.read(r.Token)
	if err := l.a.ReleaseLaunch(ctx, old.Token); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal("unguarded release", err)
	}
	for _, stale := range []struct {
		run  library.Launch
		tail *library.PlayCheckpoint
	}{{old, nil}, {old, &point}, {current, &point}} {
		err := l.a.ReleaseObservedLaunch(ctx, stale.run, library.PlaySettlement{Reason: library.PlayJobEmpty, Point: stale.tail})
		if !errors.Is(err, library.ErrLaunchChanged) {
			t.Fatal("stale settlement", err)
		}
	}
	h, err := l.b.PlayHistory(ctx, r.WorkID)
	l.check(err)
	if h.Current == nil || h.Current.ID != "second" || h.SettledMs != 5000 {
		t.Fatal(h)
	}
	l.check(l.b.ReleaseObservedLaunch(ctx, current, library.PlaySettlement{Reason: library.PlayJobEmpty}))
}
