package launch

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

type manualPlayClock struct{ point playSample }

func newManualPlayClock() *manualPlayClock {
	return &manualPlayClock{playSample{utc: time.Date(2026, time.December, 31, 23, 59, 58, 0, time.UTC).UnixMilli(), valid: true}}
}

func (c *manualPlayClock) tick(wall, uptime, awake time.Duration) {
	c.point.utc += wall.Milliseconds()
	c.point.uptime += uptime
	c.point.awake += awake
}

func (c *manualPlayClock) advance(t *testing.T, seconds int, services ...*Service) {
	t.Helper()
	for i := 0; i < seconds; i++ {
		c.tick(time.Second, time.Second, time.Second)
		for _, s := range services {
			_, err := s.refresh(context.Background())
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func playTestService(t *testing.T, lib *library.Library, os fakePlatform, clock *manualPlayClock) *Service {
	t.Helper()
	s := newServiceWithClock(lib, os, nil, func() playSample { return clock.point })
	s.cancel()
	<-s.done
	t.Cleanup(s.Close)
	return s
}

func gamePlatform(pid uint32, j *fakeJob) fakePlatform {
	return fakePlatform{
		owner: library.ProcessIdentity{PID: pid, Created: int64(pid) * 10},
		create: func(_ string, _ string, prepare func(library.ProcessIdentity) error) (job, bool, error) {
			err := prepare(library.ProcessIdentity{PID: pid + 1000, Created: 123})
			return j, err != nil, err
		},
		recover: func(string) (job, error) { return j, nil },
	}
}

func playHistory(t *testing.T, lib *library.Library, id string) library.PlayHistory {
	t.Helper()
	history, err := lib.PlayHistory(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return history
}

func startPlayFixture(t *testing.T, s *Service, id string) {
	t.Helper()
	if err := s.Start(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func TestPlayClockAndJobLifetime(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	clock := newManualPlayClock()
	job := &fakeJob{count: 3}
	os := gamePlatform(31, job)
	s := playTestService(t, lib, os, clock)
	a := createTestWork(t, lib, "game")
	b := createTestWork(t, lib, "same game")
	failed := createTestWork(t, lib, "invalid")
	if err := s.Start(t.Context(), failed.ID); err == nil {
		t.Fatal("missing launch accepted")
	}
	startPlayFixture(t, s, a.ID)
	startPlayFixture(t, s, b.ID)
	if record := playHistory(t, lib, a.ID); record.Current != nil {
		t.Fatal("launch without Job observation produced a session")
	}
	requireState(t, s, a.ID, Running)
	start := clock.point.utc
	clock.advance(t, 3, s)
	job.update(1, nil) // Launcher and intermediate member have exited.
	clock.advance(t, 4, s)
	for _, id := range []string{a.ID, b.ID} {
		record := playHistory(t, lib, id)
		if record.Current == nil || record.Current.CreditedMs != 5000 || record.SettledMs != 0 ||
			record.Current.StartedAtUtcMs != start || record.Current.ConfirmedAtUtcMs != start+5000 {
			t.Fatalf("unexpected checkpoint %+v", record)
		}
	}
	for _, gap := range []struct{ wall, uptime, awake time.Duration }{
		{time.Second, time.Second, 500 * time.Millisecond},  // sleep, despite short gap
		{5 * time.Second, time.Second, time.Second},         // wall jump forward
		{-time.Second, time.Second, time.Second},            // wall jump backward
		{3 * time.Second, 3 * time.Second, 3 * time.Second}, // absent observation
	} {
		clock.tick(gap.wall, gap.uptime, gap.awake)
		requireState(t, s, a.ID, Running)
		clock.advance(t, 1, s)
	}
	job.update(0, nil)
	clock.tick(time.Second, time.Second, time.Second) // endpoint is zero, so no credit
	requireState(t, s, a.ID, Idle)
	record := playHistory(t, lib, a.ID)
	if record.Current != nil || len(record.History) != 1 || *record.History[0].EndReason != library.PlayJobEmpty ||
		record.SettledMs != 11000 || record.LastPlayedAtUtcMs == nil {
		t.Fatalf("bad settlement: %+v", record)
	}
	if record := playHistory(t, lib, b.ID); record.SettledMs != 11000 {
		t.Fatalf("second work: %+v", record)
	}
	if record := playHistory(t, lib, failed.ID); record.Current != nil || len(record.History) != 0 {
		t.Fatal("failed launch produced history")
	}
	work, err := lib.Get(t.Context(), a.ID)
	if err != nil || work.Progress != a.Progress || work.LastPlayedAtUtcMs == nil {
		t.Fatalf("wrong work after settlement: %+v %v", work, err)
	}
}

func TestPlayOwnershipCrashAndClose(t *testing.T) {
	dir := t.TempDir()
	lib, secondLib := openTestLibrary(t, dir), openTestLibrary(t, dir)
	clock := newManualPlayClock()
	j := &fakeJob{count: 2}
	aOS, bOS := gamePlatform(31, j), gamePlatform(32, j)
	var ownersDead bool
	bOS.live = func(id library.ProcessIdentity) identityState {
		if id == aOS.owner {
			if ownersDead {
				return gone
			}
			return unknown // Never steal an unverified owner.
		}
		return bOS.ownerState(id)
	}
	aOS.live = func(id library.ProcessIdentity) identityState {
		if id == bOS.owner || id == aOS.owner {
			return alive
		}
		return gone
	}
	a, b := playTestService(t, lib, aOS, clock), playTestService(t, secondLib, bOS, clock)
	work := createTestWork(t, lib, "game")
	startPlayFixture(t, a, work.ID)
	var wg sync.WaitGroup
	for _, s := range []*Service{a, b} {
		wg.Go(func() {
			if _, err := s.refresh(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	clock.advance(t, 7, a, b)
	old := playHistory(t, lib, work.ID)
	if old.Current == nil || old.Current.CreditedMs != 5000 || len(old.History) != 0 {
		t.Fatalf("duplicate or missing credit: %+v", old)
	}
	// Ensure the process simulated as dead is the actual SQLite owner.
	writer, observer := a, b
	if len(a.timers) != 1 {
		t.Fatal("expected a launch timer")
	}
	for _, timer := range a.timers {
		if !timer.claimed {
			writer, observer = b, a
			aOS.live = func(id library.ProcessIdentity) identityState { return gone }
			a.os = aOS
		}
	}
	ownersDead = true
	clock.tick(30*time.Second, 30*time.Second, 30*time.Second)
	requireState(t, observer, work.ID, Running)
	resumed := playHistory(t, lib, work.ID)
	if resumed.Current == nil || resumed.Current.ID == old.Current.ID || resumed.Current.CreditedMs != 0 ||
		resumed.SettledMs != 5000 || *resumed.History[0].EndReason != library.PlayInterrupted {
		t.Fatalf("incorrect takeover: %+v", resumed)
	}
	clock.advance(t, 6, observer)
	writer.Close() // A late former owner cannot add its old tail or close the new session.
	clock.tick(time.Second, time.Second, time.Second)
	observer.Close()
	final := playHistory(t, lib, work.ID)
	if final.Current != nil || final.SettledMs != 12000 || len(final.History) != 2 ||
		*final.History[0].EndReason != library.PlayManagerClosed {
		t.Fatalf("wrong close after takeover: %+v", final)
	}
	if rows, err := lib.Launches(t.Context()); err != nil || len(rows) != 1 {
		t.Fatalf("manager close released live game: %+v %v", rows, err)
	}
}

func (f fakePlatform) ownerState(id library.ProcessIdentity) identityState {
	if id == f.owner {
		return alive
	}
	return gone
}

func TestPlayInterruptedAndManualRelease(t *testing.T) {
	dir := t.TempDir()
	lib, other := openTestLibrary(t, dir), openTestLibrary(t, dir)
	clock := newManualPlayClock()
	j := &fakeJob{count: 1}
	original := gamePlatform(31, j)
	a := playTestService(t, lib, original, clock)
	work := createTestWork(t, lib, "game")
	startPlayFixture(t, a, work.ID)
	requireState(t, a, work.ID, Running)
	clock.advance(t, 5, a)
	j.update(1, errors.New("Job query lost"))
	requireState(t, a, work.ID, Interrupted)
	history := playHistory(t, lib, work.ID)
	if history.SettledMs != 5000 || *history.History[0].EndReason != library.PlayInterrupted {
		t.Fatalf("query loss: %+v", history)
	}

	j.update(1, nil)
	requireState(t, a, work.ID, Running)
	clock.advance(t, 5, a)
	// A separate observer cannot open the Job and can attest to manual
	// recovery. The residence of the original open row tests atomic settlement.
	offline := gamePlatform(32, j)
	offline.recover = func(string) (job, error) { return nil, errJobMissing }
	offline.live = func(id library.ProcessIdentity) identityState {
		if id == original.owner {
			return unknown
		}
		return gone
	}
	b := playTestService(t, other, offline, clock)
	view := testStatus(t, b, work.ID)
	if _, err := b.Recover(t.Context(), work.ID, view.RecoveryKey, true, false); err != nil {
		t.Fatal(err)
	}
	history = playHistory(t, lib, work.ID)
	if history.Current != nil || history.SettledMs != 10000 || *history.History[0].EndReason != library.PlayUserConfirmed {
		t.Fatalf("manual recovery: %+v", history)
	}
	a.Close()
	if err := lib.Delete(t.Context(), work.ID); err != nil {
		t.Fatal(err)
	}
	if got := playHistory(t, lib, work.ID); got.SettledMs != 0 || len(got.History) != 0 {
		t.Fatalf("history survived work deletion: %+v", got)
	}
}

func TestPlayCheckpointWriteFailureDiscardsUnconfirmedTime(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(t.Context(), filepath.Join(dir, "play.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	lib := library.New(db, dir)
	clock := newManualPlayClock()
	j := &fakeJob{count: 1}
	s := playTestService(t, lib, gamePlatform(31, j), clock)
	work := createTestWork(t, lib, "game")
	startPlayFixture(t, s, work.ID)
	requireState(t, s, work.ID, Running)
	clock.advance(t, 5, s)
	if _, err := db.Exec(`CREATE TRIGGER checkpoint_failure BEFORE UPDATE ON play_spans BEGIN SELECT RAISE(ABORT,'fixture error'); END`); err != nil {
		t.Fatal(err)
	}
	clock.advance(t, 5, s)
	if !s.view[work.ID].playClockUnavailable {
		t.Fatal("checkpoint failure did not mark timing unavailable")
	}
	if _, err := db.Exec(`DROP TRIGGER checkpoint_failure`); err != nil {
		t.Fatal(err)
	}
	clock.advance(t, 1, s)
	record := playHistory(t, lib, work.ID)
	if record.Current == nil || record.Current.CreditedMs != 0 || record.SettledMs != 5000 ||
		*record.History[0].EndReason != library.PlayInterrupted {
		t.Fatalf("failed write replayed time: %+v", record)
	}
	states, err := s.Statuses(t.Context())
	if err != nil || len(states) != 1 || !states[0].PlayClockUnavailable || states[0].State != Running {
		t.Fatalf("status read hid the write failure or released the launch: %+v %v", states, err)
	}
	clock.advance(t, 5, s)
	states, err = s.Statuses(t.Context())
	if err != nil || len(states) != 1 || states[0].PlayClockUnavailable || states[0].State != Running {
		t.Fatalf("warning survived a healthy checkpoint: %+v %v", states, err)
	}
	if got := playHistory(t, lib, work.ID); got.Current == nil || got.Current.CreditedMs != 5000 || got.SettledMs != 5000 {
		t.Fatalf("recovery counted unconfirmed time: %+v", got)
	}
}

func TestPlayHandoffUsesFreshObservation(t *testing.T) {
	dir := t.TempDir()
	lib, other := openTestLibrary(t, dir), openTestLibrary(t, dir)
	clock := newManualPlayClock()
	j := &fakeJob{count: 1}
	aOS, bOS := gamePlatform(31, j), gamePlatform(32, j)
	a := playTestService(t, lib, aOS, clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, a, w.ID)
	requireState(t, a, w.ID, Running)
	clock.advance(t, 6, a)
	// The observing instance first sees an active Job. Its ownership check
	// then confirms the old manager died while the Job was going empty.
	bOS.live = func(id library.ProcessIdentity) identityState {
		if id == aOS.owner {
			j.update(0, nil)
		}
		return gone
	}
	b := playTestService(t, other, bOS, clock)
	requireState(t, b, w.ID, Running)
	history := playHistory(t, lib, w.ID)
	if history.Current != nil || len(history.History) != 1 || history.SettledMs != 5000 ||
		*history.History[0].EndReason != library.PlayInterrupted {
		t.Fatalf("stale active observation claimed a session: %+v", history)
	}
	requireState(t, b, w.ID, Idle)
}

func TestPlayDeadOwnerSettlesAsInterruptedWhenJobAlreadyEmpty(t *testing.T) {
	dir := t.TempDir()
	lib, other := openTestLibrary(t, dir), openTestLibrary(t, dir)
	clock := newManualPlayClock()
	j := &fakeJob{count: 1}
	a := playTestService(t, lib, gamePlatform(31, j), clock)
	w := createTestWork(t, lib, "game")
	startPlayFixture(t, a, w.ID)
	requireState(t, a, w.ID, Running)
	clock.advance(t, 6, a)
	j.update(0, nil)
	b := playTestService(t, other, gamePlatform(32, j), clock) // First owner now answers gone.
	requireState(t, b, w.ID, Idle)
	history := playHistory(t, lib, w.ID)
	if len(history.History) != 1 || history.SettledMs != 5000 || history.Current != nil ||
		*history.History[0].EndReason != library.PlayInterrupted ||
		*history.History[0].ClosedAtUtcMs != history.History[0].ConfirmedAtUtcMs {
		t.Fatalf("recorded dead owner as normal exit: %+v", history)
	}
}
