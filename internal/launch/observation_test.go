package launch

import (
	"testing"
	"time"
)

func TestV8CountsWholeJob(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	j := &fakeJob{count: 2}
	s := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	requireState(t, s, w.ID, Running)
	clock.advance(t, 7, s)
	j.update(1, nil)
	clock.advance(t, 11, s)
	j.update(0, nil)
	requireState(t, s, w.ID, Idle)
	if h := playHistory(t, lib, w.ID); h.SettledMs != 18000 || len(h.History) != 1 {
		t.Fatalf("v8 Job timing changed: %+v", h)
	}
}

func TestReplayCannotExtendPlay(t *testing.T) {
	for _, tc := range []struct {
		name          string
		uptime, awake time.Duration
	}{
		{"both backwards", -time.Second, -time.Second},
		{"awake backwards", 0, -time.Second},
		{"duplicate uptime", 0, 4 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := openTestLibrary(t, t.TempDir())
			clock := newManualPlayClock()
			s := playTestService(t, lib, gamePlatform(31, &fakeJob{count: 1}), clock)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, s, w.ID)
			requireState(t, s, w.ID, Running)
			clock.advance(t, 2, s)
			last := clock.point
			clock.tick(tc.uptime, tc.uptime, tc.awake)
			requireState(t, s, w.ID, Running)
			clock.point = last
			s.Close()
			if h := playHistory(t, lib, w.ID); h.SettledMs != 2000 || len(h.History) != 1 || h.History[0].ConfirmedAtUtcMs != last.utc {
				t.Fatalf("replayed clock: %+v", h)
			}
		})
	}
}

func TestClockRollbackAtSettlement(t *testing.T) {
	for _, event := range []string{"close", "empty", "poll"} {
		t.Run(event, func(t *testing.T) {
			lib := openTestLibrary(t, t.TempDir())
			clock := newManualPlayClock()
			j := &fakeJob{count: 1}
			s := playTestService(t, lib, gamePlatform(31, j), clock)
			w := createTestWork(t, lib, "game")
			startPlayFixture(t, s, w.ID)
			requireState(t, s, w.ID, Running)
			clock.advance(t, 2, s)
			clock.tick(-6*time.Second, time.Second, time.Second)
			switch event {
			case "empty":
				j.update(0, nil)
				requireState(t, s, w.ID, Idle)
			case "poll":
				requireState(t, s, w.ID, Running)
				clock.advance(t, 1, s)
			}
			s.Close()
			h := playHistory(t, lib, w.ID)
			want := int64(2000)
			if event == "poll" {
				want += 1000
			}
			if h.SettledMs != want || h.Current != nil {
				t.Fatalf("settlement: %+v", h)
			}
			for _, row := range h.History {
				if row.ConfirmedAtUtcMs < row.StartedAtUtcMs || *row.ClosedAtUtcMs < row.ConfirmedAtUtcMs {
					t.Fatalf("backward settlement: %+v, closed at %d", row, *row.ClosedAtUtcMs)
				}
			}
		})
	}
}

func TestClaimRejectsOlderClock(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	s := playTestService(t, lib, gamePlatform(31, &fakeJob{count: 1}), clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	old := clock.point
	clock.tick(30*time.Second, 30*time.Second, 30*time.Second)
	s.clock = func() playSample {
		now := clock.point
		clock.point = old
		return now
	}
	requireState(t, s, w.ID, Running)
	clock.advance(t, 1, s)
	s.Close()
	if h := playHistory(t, lib, w.ID); len(h.History) != 0 || h.Current != nil {
		t.Fatalf("old baseline accepted: %+v", h)
	}
}

func TestRollbackPastCheckpoint(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	s := playTestService(t, lib, gamePlatform(31, &fakeJob{count: 1}), clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	requireState(t, s, w.ID, Running)
	clock.advance(t, 6, s)
	last := clock.point.utc
	clock.tick(-3*time.Second, time.Second, time.Second)
	requireState(t, s, w.ID, Running)
	clock.advance(t, 1, s)
	s.Close()
	h := playHistory(t, lib, w.ID)
	if len(h.History) != 2 || h.SettledMs != 7000 ||
		h.History[1].ConfirmedAtUtcMs != last || h.History[1].CreditedMs != 6000 ||
		h.History[0].StartedAtUtcMs != last-3000 || h.History[0].CreditedMs != 1000 {
		t.Fatalf("rollback crossed a checkpoint: %+v", h)
	}
}

func TestClockDiscontinuityDoesNotBlockOtherLaunches(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	c := newManualPlayClock()
	j := &fakeJob{count: 1}
	s := playTestService(t, lib, gamePlatform(31, j), c)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	requireState(t, s, w.ID, Running)
	c.advance(t, 5, s)
	c.tick(time.Second, time.Hour, time.Second)
	requireState(t, s, w.ID, Running)
	c.tick(time.Second, 2*time.Second-time.Hour, time.Second)
	requireState(t, s, w.ID, Running)
	other := createTestWork(t, lib, "second")
	startPlayFixture(t, s, other.ID)
	requireState(t, s, other.ID, Running)
	c.advance(t, 6, s)
	s.Close()
	h, k := playHistory(t, lib, w.ID), playHistory(t, lib, other.ID)
	t.Logf("settled=%d other=%d", h.SettledMs, k.SettledMs)
	if k.SettledMs != 6000 {
		t.Fatal("one incoherent sample suppresses new launches")
	}
}

func TestResumeAfterSleepWithClockCorrection(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	c := newManualPlayClock()
	s := playTestService(t, lib, gamePlatform(31, &fakeJob{count: 1}), c)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, s, w.ID)
	requireState(t, s, w.ID, Running)
	c.advance(t, 6, s)
	c.tick(56*time.Second, 60*time.Second, time.Second)
	requireState(t, s, w.ID, Running)
	c.advance(t, 12, s)
	s.Close()
	h := playHistory(t, lib, w.ID)
	// The first consistent post-sleep sample is the new baseline.
	if h.Current != nil || h.SettledMs != 17000 || len(h.History) != 2 || h.History[1].CreditedMs != 6000 {
		t.Fatal("lost a valid interval or counted the gap", h)
	}
}
