package launch

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
)

var (
	testOwner = library.ProcessIdentity{PID: 100, Created: 101}
	testRoot  = library.ProcessIdentity{PID: 200, Created: 201}
)

func storedLaunch(t *testing.T, lib *library.Library, id, phase string) library.Launch {
	t.Helper()
	ctx := context.Background()
	row, _, err := lib.ReserveLaunch(ctx, id, testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if phase == "assigned" || phase == "running" {
		if err := lib.PrepareLaunch(ctx, row.Token, testRoot); err != nil {
			t.Fatal(err)
		}
		row.Root = testRoot
	}
	if phase == "running" {
		if err := lib.ActivateLaunch(ctx, row.Token); err != nil {
			t.Fatal(err)
		}
	}
	row.Phase = phase
	return row
}

func controlledService(t *testing.T, lib *library.Library, platform fakePlatform) *Service {
	t.Helper()
	s := newService(lib, platform, nil)
	s.cancel()
	<-s.done
	t.Cleanup(s.Close)
	return s
}

func testStatus(t *testing.T, s *Service, id string) Status {
	t.Helper()
	statuses, err := s.Statuses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.WorkID == id {
			return status
		}
	}
	t.Fatalf("missing status %s", id)
	return Status{}
}

func TestRecoveryBlockedByCurrentEvidence(t *testing.T) {
	cases := []struct {
		name, phase, want string
		owner, root       identityState
		observe           job
		openErr           error
	}{
		{"owner running", "starting", Starting, alive, unknown, nil, errJobMissing},
		{"owner unknown", "assigned", Interrupted, unknown, gone, nil, errJobMissing},
		{"known root live", "running", Interrupted, gone, alive, nil, errJobMissing},
		{"known root unknown", "running", Interrupted, gone, unknown, nil, errJobMissing},
		{"recoverable live Job", "running", Running, gone, gone, &fakeJob{count: 1}, nil},
		{"assigned suspended member", "assigned", Interrupted, gone, alive, &fakeJob{count: 1}, nil},
		{"unknown root but Job live", "starting", Interrupted, gone, unknown, &fakeJob{count: 1}, nil},
		{"access denied", "running", Interrupted, gone, gone, nil, errors.New("access denied")},
		{"query failure", "running", Interrupted, gone, gone, &fakeJob{fault: errors.New("query")}, nil},
		{"zero Job known root live", "running", Interrupted, gone, alive, &fakeJob{count: 0}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			lib := openTestLibrary(t, t.TempDir())
			work := createTestWork(t, lib, "ready")
			record := storedLaunch(t, lib, work.ID, tc.phase)
			s := controlledService(t, lib, fakePlatform{
				live: func(p library.ProcessIdentity) identityState {
					if p == testOwner {
						return tc.owner
					}
					return tc.root
				},
				recover: func(string) (job, error) { return tc.observe, tc.openErr },
			})
			status := testStatus(t, s, work.ID)
			if status.State != tc.want || status.RecoveryKey != "" {
				t.Fatalf("unexpected status %+v", status)
			}
			if _, err := s.Recover(ctx, work.ID, recoveryKey(record), true, true); !errors.Is(err, ErrRecoveryBlocked) {
				t.Fatalf("accepted blocked release: %v", err)
			}
			got, err := lib.Launches(ctx)
			if err != nil || len(got) != 1 || got[0] != record {
				t.Fatalf("reservation changed: %+v %v", got, err)
			}
		})
	}
}

func TestRecoveryFreshEvidenceAndReasons(t *testing.T) {
	ctx := context.Background()
	lib := openTestLibrary(t, t.TempDir())
	work := createTestWork(t, lib, "ready")
	old := storedLaunch(t, lib, work.ID, "running")
	var visible job
	f := fakePlatform{recover: func(string) (job, error) {
		if visible == nil {
			return nil, errJobMissing
		}
		return visible, nil
	}}
	s := controlledService(t, lib, f)
	status := testStatus(t, s, work.ID)
	if status.State != Interrupted || status.RecoveryKey == "" || status.RecoveryRequiresRestart {
		t.Fatalf("wrong review: %+v", status)
	}
	if _, err := s.Recover(ctx, work.ID, status.RecoveryKey, false, false); !errors.Is(err, ErrRecoveryConfirmation) {
		t.Fatal(err)
	}
	visible = &fakeJob{count: 1}
	if _, err := s.Recover(ctx, work.ID, status.RecoveryKey, true, false); !errors.Is(err, ErrRecoveryBlocked) {
		t.Fatal(err)
	}
	requireState(t, s, work.ID, Running)
	visible.(*fakeJob).update(0, nil)
	reason, err := s.Recover(ctx, work.ID, status.RecoveryKey, true, false)
	if err != nil || reason != ReleaseJobEmpty {
		t.Fatalf("fresh Job proof: %q %v", reason, err)
	}
	requireState(t, s, work.ID, Idle)
	if _, err := s.Recover(ctx, work.ID, recoveryKey(old), true, false); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}

	visible = nil
	uncertain := storedLaunch(t, lib, work.ID, "starting")
	status = testStatus(t, s, work.ID)
	if status.RecoveryKey == "" || !status.RecoveryRequiresRestart {
		t.Fatalf("missing recovery instructions: %+v", status)
	}
	if _, err := s.Recover(ctx, work.ID, status.RecoveryKey, true, false); !errors.Is(err, ErrRecoveryRestart) {
		t.Fatal(err)
	}
	if reason, err := s.Recover(ctx, work.ID, status.RecoveryKey, true, true); err != nil || reason != ReleaseUserConfirmed {
		t.Fatalf("user acknowledged only: %q %v", reason, err)
	}
	replacement := storedLaunch(t, lib, work.ID, "assigned")
	if err := lib.ActivateLaunch(ctx, replacement.Token); err != nil {
		t.Fatal(err)
	}
	for _, oldSnapshot := range []library.Launch{uncertain, replacement} {
		if err := lib.ReleaseObservedLaunch(ctx, oldSnapshot, library.PlaySettlement{Reason: library.PlayJobEmpty}); !errors.Is(err, library.ErrLaunchChanged) {
			t.Fatal(err)
		}
		if _, err := s.Recover(ctx, work.ID, recoveryKey(oldSnapshot), true, true); !errors.Is(err, library.ErrLaunchChanged) {
			t.Fatal(err)
		}
	}
	status = testStatus(t, s, work.ID)
	if reason, err := s.Recover(ctx, work.ID, status.RecoveryKey, true, false); err != nil || reason != ReleaseUserConfirmed {
		t.Fatalf("lost Job with known gone root: %q %v", reason, err)
	}
	path := "repaired"
	if _, err := lib.Update(ctx, work.ID, library.WorkInput{Title: work.Title, Progress: "playing", LaunchPath: &path}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRecoverySerializesTwoInstancesAndRejectsLateCallbacks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	first, second := openTestLibrary(t, dir), openTestLibrary(t, dir)
	work := createTestWork(t, first, "ready")
	old := storedLaunch(t, first, work.ID, "running")
	snapshot := recoveryKey(old)
	inside, proceed := make(chan struct{}), make(chan struct{})
	a := controlledService(t, first, fakePlatform{recover: func(string) (job, error) {
		close(inside)
		select {
		case <-proceed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return nil, errJobMissing
	}})
	b := controlledService(t, second, fakePlatform{
		owner: library.ProcessIdentity{PID: 303, Created: 404},
		create: func(_ string, _ string, prepare func(library.ProcessIdentity) error) (job, bool, error) {
			err := prepare(library.ProcessIdentity{PID: 505, Created: 606})
			return &fakeJob{count: 1}, true, err
		},
	})
	firstResult, secondResult, startResult := make(chan error, 1), make(chan error, 1), make(chan error, 1)
	go func() {
		reason, err := a.Recover(ctx, work.ID, snapshot, true, false)
		if err == nil && reason != ReleaseUserConfirmed {
			err = errors.New("wrong release reason")
		}
		firstResult <- err
	}()
	select {
	case <-inside:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() { _, err := b.Recover(ctx, work.ID, snapshot, true, false); secondResult <- err }()
	go func() { startResult <- b.Start(ctx, work.ID) }()
	close(proceed)
	if err := <-firstResult; err != nil {
		t.Fatal(err)
	}
	if err := <-secondResult; !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatalf("duplicate recovery: %v", err)
	}
	if err := <-startResult; err != nil {
		t.Fatal(err)
	}
	if err := first.ReleaseObservedLaunch(ctx, old, library.PlaySettlement{Reason: library.PlayJobEmpty}); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}
	if _, err := a.Recover(ctx, work.ID, snapshot, true, false); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}
	runs, err := first.Launches(ctx)
	if err != nil || len(runs) != 1 || runs[0].Token == old.Token || runs[0].Phase != "running" {
		t.Fatalf("new launch: %+v %v", runs, err)
	}
}
