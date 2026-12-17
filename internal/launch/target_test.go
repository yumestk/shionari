package launch

import (
	"errors"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

func TestTargetNeedsConfirmedLiveMember(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	j := &fakeJob{count: 2}
	s := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	runs, err := lib.Launches(t.Context())
	if err != nil || len(runs) != 1 {
		t.Fatal(runs, err)
	}
	run := runs[0]
	child := library.ProcessIdentity{PID: 313, Created: 42}
	target := playTarget{token: run.Token, role: gameRole, process: child}
	current := target
	s.confirmedTarget = func(library.Launch) playTarget { return current }
	j.liveMember = child
	for _, denied := range []playTarget{
		{},
		{token: run.Token, role: unconfirmedRole, process: child},
		{token: run.Token, role: wholeJob, process: child},
		{token: run.Token, role: helperRole, process: child},
		{token: "previous", role: gameRole, process: child},
		{token: run.Token, role: gameRole, process: library.ProcessIdentity{PID: child.PID, Created: 41}},
		{token: run.Token, role: gameRole, process: run.Root},
	} {
		current = denied
		requireState(t, s, w.ID, Running)
		clock.advance(t, 1, s)
		if h := playHistory(t, lib, w.ID); h.Current != nil || len(h.History) != 0 {
			t.Fatalf("unverified target %+v opened history: %+v", denied, h)
		}
	}
	current = target
	j.memberErr = errors.New("identity unavailable")
	requireState(t, s, w.ID, Running)
	if h := playHistory(t, lib, w.ID); h.Current != nil {
		t.Fatal(h)
	}
	j.memberErr = nil
	requireState(t, s, w.ID, Running)
	start := clock.point.utc
	clock.advance(t, 7, s)
	j.liveMember = library.ProcessIdentity{PID: 111, Created: 123}
	j.update(1, nil)
	clock.advance(t, 11, s)
	requireState(t, s, w.ID, Running)
	if err := s.Start(t.Context(), w.ID); !errors.Is(err, library.ErrLaunchOccupied) {
		t.Fatal("helper lost reservation", err)
	}
	j.update(0, nil)
	requireState(t, s, w.ID, Idle)
	h := playHistory(t, lib, w.ID)
	if h.Current != nil || h.SettledMs != 7000 || len(h.History) != 1 ||
		h.History[0].StartedAtUtcMs != start || h.History[0].ConfirmedAtUtcMs != start+7000 ||
		*h.History[0].EndReason != library.PlayInterrupted {
		t.Fatalf("helper inherited time: %+v", h)
	}
}

func TestTargetRecheckedOnClaim(t *testing.T) {
	for _, event := range []string{"reclassified", "left job", "switched"} {
		t.Run(event, func(t *testing.T) {
			dir := t.TempDir()
			lib := openTestLibrary(t, dir)
			clock := newManualPlayClock()
			j := &fakeJob{count: 2}
			first := gamePlatform(31, j)
			a := playTestService(t, lib, first, clock)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, a, w.ID)
			requireState(t, a, w.ID, Running)
			clock.advance(t, 7, a)

			j.liveMember = library.ProcessIdentity{PID: 11, Created: 12}
			role := gameRole
			child := j.liveMember
			second := gamePlatform(32, j)
			second.live = func(id library.ProcessIdentity) identityState {
				if id == first.owner {
					switch event {
					case "reclassified":
						role = helperRole
					case "left job":
						j.liveMember = library.ProcessIdentity{}
					case "switched":
						child.PID++
						j.liveMember = child
					}
				}
				return second.ownerState(id)
			}
			b := playTestService(t, openTestLibrary(t, dir), second, clock)
			b.confirmedTarget = func(run library.Launch) playTarget { return playTarget{token: run.Token, role: role, process: child} }
			requireState(t, b, w.ID, Running)
			h := playHistory(t, lib, w.ID)
			if h.Current != nil || h.SettledMs != 5000 || len(h.History) != 1 {
				t.Fatalf("stale claim: %+v", h)
			}
		})
	}
}

func TestTargetChangeCannotExtendTail(t *testing.T) {
	for _, event := range []string{"lost at close", "switch at close", "new session", "unchanged"} {
		t.Run(event, func(t *testing.T) {
			lib := openTestLibrary(t, t.TempDir())
			clock := newManualPlayClock()
			j := &fakeJob{count: 2}
			s := playTestService(t, lib, gamePlatform(31, j), clock)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, s, w.ID)
			child := library.ProcessIdentity{PID: 11, Created: 12}
			j.liveMember = child
			s.confirmedTarget = func(run library.Launch) playTarget {
				return playTarget{token: run.Token, role: gameRole, process: child}
			}
			requireState(t, s, w.ID, Running)
			clock.advance(t, 7, s)
			clock.tick(time.Second, time.Second, time.Second)
			want, rows := int64(7000), 1
			switch event {
			case "lost at close":
				j.liveMember = library.ProcessIdentity{}
			case "switch at close", "new session":
				child.Created++
				j.liveMember = child
				if event == "new session" {
					requireState(t, s, w.ID, Running)
					clock.advance(t, 2, s)
					want, rows = 9000, 2
				}
			case "unchanged":
				want = 8000
			}
			s.Close()
			s.Close()
			h := playHistory(t, lib, w.ID)
			if h.Current != nil || len(h.History) != rows || h.SettledMs != want {
				t.Fatalf("wrong tail: %+v", h)
			}
		})
	}
}

func TestStaleClockCannotMaskLostTarget(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	j := &fakeJob{count: 2}
	s := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	s.confirmedTarget = func(run library.Launch) playTarget {
		j.liveMember = run.Root
		return playTarget{token: run.Token, role: gameRole, process: run.Root}
	}
	requireState(t, s, w.ID, Running)
	clock.advance(t, 2, s)
	j.memberErr = errors.New("membership unavailable")
	clock.tick(-time.Second, -time.Second, -time.Second)
	requireState(t, s, w.ID, Running)
	if h := playHistory(t, lib, w.ID); h.Current != nil || h.SettledMs != 2000 {
		t.Fatalf("stale clock suppressed membership loss: %+v", h)
	}
	j.memberErr = nil
	clock.advance(t, 2, s)
	s.Close()
	h := playHistory(t, lib, w.ID)
	if h.SettledMs != 3000 || len(h.History) != 2 {
		t.Fatalf("recovery reused old baseline: %+v", h)
	}
}

func TestKnownChildPreventsRelease(t *testing.T) {
	for _, mode := range []string{"missing", "empty", "unknown", "gone"} {
		t.Run(mode, func(t *testing.T) {
			lib := openTestLibrary(t, t.TempDir())
			w := createTestWork(t, lib, "game")
			storedLaunch(t, lib, w.ID, "running")
			j := &fakeJob{}
			child := library.ProcessIdentity{PID: 313, Created: 42}
			os := gamePlatform(31, j)
			if mode != "empty" {
				os.recover = func(string) (job, error) { return nil, errJobMissing }
			}
			os.live = func(id library.ProcessIdentity) identityState {
				if id == child && mode == "unknown" {
					return unknown
				}
				if id == child && mode != "gone" {
					return alive
				}
				return gone
			}
			s := playTestService(t, lib, os, newManualPlayClock())
			s.confirmedTarget = func(run library.Launch) playTarget {
				return playTarget{token: run.Token, role: gameRole, process: child}
			}
			status := testStatus(t, s, w.ID)
			var reason string
			var err error
			if status.RecoveryKey != "" {
				reason, err = s.Recover(t.Context(), w.ID, status.RecoveryKey, true, false)
			}
			runs, readErr := lib.Launches(t.Context())
			if readErr != nil {
				t.Fatal(readErr)
			}
			t.Logf("status=%s offered=%v reason=%v err=%v reservations=%d", status.State, status.RecoveryKey != "", reason, err, len(runs))
			if mode != "gone" && len(runs) != 1 {
				t.Fatal("released without proof that known child is gone")
			}
			if mode == "gone" && len(runs) != 0 {
				t.Fatal("failed control")
			}
		})
	}
}
func TestSampleDuringTargetExit(t *testing.T) {
	for _, mode := range []string{"alive", "gone", "gone_on_poll"} {
		t.Run(mode, func(t *testing.T) {
			lib := openTestLibrary(t, t.TempDir())
			c := newManualPlayClock()
			child := library.ProcessIdentity{PID: 313, Created: 42}
			j := &fakeJob{count: 2, liveMember: child}
			s := playTestService(t, lib, gamePlatform(31, j), c)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, s, w.ID)
			s.confirmedTarget = func(run library.Launch) playTarget {
				return playTarget{token: run.Token, role: gameRole, process: child}
			}
			requireState(t, s, w.ID, Running)
			c.advance(t, 5, s)
			s.clock = func() playSample {
				if mode != "alive" {
					j.liveMember = library.ProcessIdentity{}
					j.update(1, nil)
				}
				c.tick(1500*time.Millisecond, 1500*time.Millisecond, 1500*time.Millisecond)
				return c.point
			}
			if mode == "gone_on_poll" {
				requireState(t, s, w.ID, Running)
				s.clock = func() playSample { return c.point }
			}
			s.Close()
			h := playHistory(t, lib, w.ID)
			t.Logf("settled=%d, reason=%s", h.SettledMs, *h.History[0].EndReason)
			if mode != "alive" && h.SettledMs != 5000 {
				t.Fatal("credited after target exit")
			}
			if mode == "alive" && h.SettledMs != 6500 {
				t.Fatal("failed control")
			}
		})
	}
}
