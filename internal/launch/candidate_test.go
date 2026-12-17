//go:build phase7qa

package launch

import (
	"errors"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

func soleRun(t *testing.T, lib *library.Library) library.Launch {
	t.Helper()
	runs, err := lib.Launches(t.Context())
	if err != nil || len(runs) != 1 {
		t.Fatal(runs, err)
	}
	return runs[0]
}

func TestCandidateDirectEntryAndStop(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	j := &fakeJob{count: 1}
	s := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "game.exe")
	var current library.PlayBinding
	window := false
	s.inspect = func(p library.ProcessIdentity, requireWindow bool) (library.PlayBinding, bool) {
		return current, current.ProcessIdentity == p && (!requireWindow || window)
	}
	if err := s.Start(t.Context(), w.ID); err != nil {
		t.Fatal(err)
	}
	run := soleRun(t, lib)
	j.liveMember = run.Root
	current = library.PlayBinding{ProcessIdentity: run.Root, Image: "game.exe", Scope: "same boot"}
	if status := testStatus(t, s, w.ID); status.State != Running || status.Detail == "" {
		t.Fatal(status)
	}
	window = true
	current.Image = "another.exe"
	requireState(t, s, w.ID, Running)
	current.Image = "game.exe"
	j.update(2, nil)
	requireState(t, s, w.ID, Running)
	j.update(1, nil)
	j.liveMember = library.ProcessIdentity{}
	requireState(t, s, w.ID, Running)
	if soleRun(t, lib).Target.PID != 0 || playHistory(t, lib, w.ID).Current != nil {
		t.Fatal("unverified entry bound")
	}
	j.liveMember = run.Root
	requireState(t, s, w.ID, Running)
	if bound := soleRun(t, lib); bound.Target != current || bound.Epoch != 1 {
		t.Fatalf("target %+v", bound)
	}
	window = false
	if status := testStatus(t, s, w.ID); status.State != Running || status.Detail != "" {
		t.Fatal(status)
	}
	clock.advance(t, 6, s)
	if h := playHistory(t, lib, w.ID); h.Current == nil || h.Current.CreditedMs != 5000 || soleRun(t, lib).FloorMS != 5000 {
		t.Fatal(h)
	}
	if err := lib.StopAllPlay(t.Context(), &library.StopRequest{}); err != nil {
		t.Fatal(err)
	}
	clock.advance(t, 6, s)
	if status := testStatus(t, s, w.ID); status.State != Running || status.Detail == "" {
		t.Fatal(status)
	}
	s.Close()
	if h := playHistory(t, lib, w.ID); h.Current != nil || h.SettledMs != 5000 || len(h.History) != 1 || !soleRun(t, lib).Stopped {
		t.Fatal(h)
	}
}

func TestCandidateChildRecovery(t *testing.T) {
	dir := t.TempDir()
	lib := openTestLibrary(t, dir)
	clock := newManualPlayClock()
	child := library.PlayBinding{ProcessIdentity: library.ProcessIdentity{PID: 91, Created: 99}, Image: "child.exe", Scope: "same boot"}
	j := &fakeJob{count: 1, liveMember: child.ProcessIdentity}
	a := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "launcher.exe")
	if err := a.Start(t.Context(), w.ID); err != nil {
		t.Fatal(err)
	}
	if err := lib.BindPlayTarget(t.Context(), soleRun(t, lib), child); err != nil {
		t.Fatal(err)
	}
	current := child
	inspect := func(p library.ProcessIdentity, window bool) (library.PlayBinding, bool) {
		return current, !window && p == child.ProcessIdentity
	}
	a.inspect = inspect
	requireState(t, a, w.ID, Running)
	clock.advance(t, 7, a)
	if r := soleRun(t, lib); r.FloorMS != 5000 {
		t.Fatal(r)
	}

	os := gamePlatform(32, j)
	lookup := errors.New("access denied")
	os.recover = func(string) (job, error) { return nil, lookup }
	os.live = func(id library.ProcessIdentity) identityState {
		if id == child.ProcessIdentity {
			return alive
		}
		return os.ownerState(id)
	}
	b := playTestService(t, openTestLibrary(t, dir), os, clock)
	b.inspect = inspect
	clock.tick(30*time.Second, 30*time.Second, 30*time.Second)
	requireState(t, b, w.ID, Interrupted)
	lookup = errJobMissing
	for _, mutate := range []func(*library.PlayBinding){
		func(p *library.PlayBinding) { p.Scope = "" },
		func(p *library.PlayBinding) { p.Scope = "new boot" },
		func(p *library.PlayBinding) { p.Image = "other.exe" },
		func(p *library.PlayBinding) { p.Created++ },
		func(p *library.PlayBinding) { p.PID++ },
	} {
		current = child
		mutate(&current)
		status := testStatus(t, b, w.ID)
		if status.RecoveryKey != "" || status.State != Interrupted || playHistory(t, lib, w.ID).Current != nil {
			t.Fatalf("untrusted recovery %+v", status)
		}
	}
	current = child
	requireState(t, b, w.ID, Running)
	h := playHistory(t, lib, w.ID)
	if h.Current == nil || h.Current.CreditedMs != 0 || h.Current.StartedAtUtcMs != clock.point.utc || h.SettledMs != 5000 {
		t.Fatal(h)
	}
	clock.advance(t, 2, b)
	current = library.PlayBinding{}
	requireState(t, b, w.ID, Interrupted)
	b.Close()
	a.Close()
	if h := playHistory(t, lib, w.ID); h.SettledMs != 7000 || len(h.History) != 2 || h.Current != nil {
		t.Fatal(h)
	}
	if r := soleRun(t, lib); r.Target != child {
		t.Fatal(r)
	}
}

func TestCandidateRejectsClockBelowPriorCheckpoint(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	j := &fakeJob{count: 1}
	a := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "game")
	if err := a.Start(t.Context(), w.ID); err != nil {
		t.Fatal(err)
	}
	run := soleRun(t, lib)
	target := library.PlayBinding{ProcessIdentity: run.Root, Image: "game", Scope: "machine"}
	j.liveMember = target.ProcessIdentity
	if err := lib.BindPlayTarget(t.Context(), run, target); err != nil {
		t.Fatal(err)
	}
	a.inspect = func(library.ProcessIdentity, bool) (library.PlayBinding, bool) { return target, true }
	requireState(t, a, w.ID, Running)
	clock.advance(t, 6, a)
	a.Close()
	clock = newManualPlayClock()
	b := playTestService(t, lib, gamePlatform(32, j), clock)
	b.inspect = a.inspect
	requireState(t, b, w.ID, Running)
	if h := playHistory(t, lib, w.ID); h.Current != nil || h.SettledMs != 6000 {
		t.Fatal(h)
	}
	clock.advance(t, 7, b)
	b.Close()
	if h := playHistory(t, lib, w.ID); h.SettledMs != 7000 {
		t.Fatal(h)
	}
}

func TestCandidateReplayHandoff(t *testing.T) {
	for _, mode := range []string{"normal", "replay"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			lib := openTestLibrary(t, dir)
			c := newManualPlayClock()
			j := &fakeJob{count: 1}
			a := playTestService(t, lib, gamePlatform(31, j), c)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, a, w.ID)
			requireState(t, a, w.ID, Running)
			c.advance(t, 5, a)
			if mode == "replay" {
				c.tick(-time.Second, -time.Second, -time.Second)
			}
			b := playTestService(t, openTestLibrary(t, dir), gamePlatform(32, j), c)
			requireState(t, b, w.ID, Running)
			c.advance(t, 1, b)
			b.Close()
			h := playHistory(t, lib, w.ID)
			t.Logf("settled=%d segments=%+v", h.SettledMs, h.History)
			if mode == "replay" && h.SettledMs != 5000 {
				t.Fatal("replayed [4,5]")
			}
			if mode == "normal" && h.SettledMs != 6000 {
				t.Fatal("failed control")
			}
		})
	}
}

func TestCandidateSampleDuringClaimAndRetarget(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	w := createTestWork(t, lib, "game.exe")
	run := storedLaunch(t, lib, w.ID, "running")
	current := library.PlayBinding{ProcessIdentity: run.Root, Image: "game.exe", Scope: "boot"}
	if err := lib.BindPlayTarget(t.Context(), run, current); err != nil {
		t.Fatal(err)
	}
	j := &fakeJob{count: 2, liveMember: run.Root}
	s := playTestService(t, lib, gamePlatform(31, j), clock)
	s.inspect = func(id library.ProcessIdentity, _ bool) (library.PlayBinding, bool) {
		return current, id == current.ProcessIdentity
	}
	samples := 0
	s.clock = func() playSample {
		samples++
		if samples == 2 {
			j.liveMember = library.ProcessIdentity{}
		}
		return clock.point
	}
	requireState(t, s, w.ID, Running)
	if h := playHistory(t, lib, w.ID); h.Current != nil || len(h.History) > 0 {
		t.Fatal("stale claim", h)
	}
	j.liveMember = run.Root
	requireState(t, s, w.ID, Running)
	clock.advance(t, 6, s)
	first := soleRun(t, lib)
	current.PID++
	if err := lib.BindPlayTarget(t.Context(), first, current); err != nil {
		t.Fatal(err)
	}
	second := soleRun(t, lib)
	if recoveryKey(first) == recoveryKey(second) {
		t.Fatal("reused recovery key after target switch")
	}
	current = first.Target
	if status := testStatus(t, s, w.ID); status.State != Running || status.Detail == "" {
		t.Fatal(status)
	}
	if h := playHistory(t, lib, w.ID); h.Current != nil || h.SettledMs != 5000 {
		t.Fatal("revoked target resumed", h)
	}
	current = second.Target
	j.liveMember = current.ProcessIdentity
	requireState(t, s, w.ID, Running)
	clock.advance(t, 2, s)
	s.Close()
	if h := playHistory(t, lib, w.ID); len(h.History) != 2 || h.SettledMs != 7000 {
		t.Fatal("unexpected target tail", h)
	}
}

func TestStopBeforeEmptyDoesNotStrandLaunch(t *testing.T) {
	for _, action := range []string{"stop", "retarget"} {
		t.Run(action, func(t *testing.T) {
			dir := t.TempDir()
			lib := openTestLibrary(t, dir)
			clock := newManualPlayClock()
			j := &fakeJob{count: 1}
			s := playTestService(t, lib, gamePlatform(31, j), clock)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, s, w.ID)
			requireState(t, s, w.ID, Running)
			clock.advance(t, 7, s)
			other := openTestLibrary(t, dir)
			if action == "retarget" {
				run := soleRun(t, other)
				target := run.Target
				target.PID++
				if err := other.BindPlayTarget(t.Context(), run, target); err != nil {
					t.Fatal(err)
				}
			} else if err := other.StopAllPlay(t.Context(), &library.StopRequest{}); err != nil {
				t.Fatal(err)
			}
			j.update(0, nil)
			requireState(t, s, w.ID, Idle)
			if h := playHistory(t, lib, w.ID); h.Current != nil || h.SettledMs != 5000 || len(h.History) != 1 {
				t.Fatal(h)
			}
		})
	}
}

func TestSubmillisecondTail(t *testing.T) {
	for _, mode := range []string{"same_ms", "next_ms", "same_ms_close"} {
		t.Run(mode, func(t *testing.T) {
			lib := openTestLibrary(t, t.TempDir())
			c := newManualPlayClock()
			c.tick(0, 800*time.Microsecond, 800*time.Microsecond)
			j := &fakeJob{count: 1}
			s := playTestService(t, lib, gamePlatform(31, j), c)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, s, w.ID)
			requireState(t, s, w.ID, Running)
			c.advance(t, 4, s)
			step := time.Second + 600*time.Microsecond
			c.tick(time.Second+time.Millisecond, step, step)
			requireState(t, s, w.ID, Running)
			if r := soleRun(t, lib); r.FloorMS != 5001 {
				t.Fatal(r)
			}
			delta, want := 500*time.Microsecond, int64(5000)
			if mode == "next_ms" {
				delta, want = time.Millisecond, 5001
			}
			c.tick(0, delta, delta)
			requireState(t, s, w.ID, Running)
			if mode == "same_ms_close" {
				s.Close()
			} else {
				j.update(0, nil)
				requireState(t, s, w.ID, Idle)
			}
			if h := playHistory(t, lib, w.ID); h.Current != nil || h.SettledMs != want || len(h.History) != 1 {
				t.Fatal(h)
			}
		})
	}
}
