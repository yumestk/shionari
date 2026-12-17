package launch

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

type fakePlatform struct {
	owner   library.ProcessIdentity
	create  func(string, string, func(library.ProcessIdentity) error) (job, bool, error)
	recover func(string) (job, error)
	live    func(library.ProcessIdentity) identityState
}

func (f fakePlatform) identity() (library.ProcessIdentity, error) { return f.owner, nil }
func (f fakePlatform) liveness(p library.ProcessIdentity) identityState {
	if f.live != nil {
		return f.live(p)
	}
	if p == f.owner {
		return alive
	}
	return gone
}
func (f fakePlatform) validate(path string) error {
	if path == "invalid" {
		return errors.New("test path missing")
	}
	return nil
}
func (f fakePlatform) start(token, path string, _ []string, prepare func(library.ProcessIdentity) error) (job, bool, error) {
	return f.create(token, path, prepare)
}
func (f fakePlatform) open(token string) (job, error) {
	if f.recover != nil {
		return f.recover(token)
	}
	return nil, errors.New("Job unavailable")
}

type fakeJob struct {
	liveMember library.ProcessIdentity
	memberErr  error
	mu         sync.Mutex
	count      uint32
	closed     int
	fault      error
}

func (j *fakeJob) member(p library.ProcessIdentity) (bool, error) {
	return j.liveMember == p, j.memberErr
}

func (j *fakeJob) active(library.ProcessIdentity) (uint32, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.count, j.fault
}
func (j *fakeJob) close() { j.mu.Lock(); defer j.mu.Unlock(); j.closed++ }
func (j *fakeJob) update(count uint32, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.count, j.fault = count, err
}

func openTestLibrary(t *testing.T, dir string) *library.Library {
	t.Helper()
	db, err := storage.Open(context.Background(), filepath.Join(dir, "qa.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return library.New(db, dir)
}
func createTestWork(t *testing.T, lib *library.Library, path string) library.WorkSummary {
	t.Helper()
	work, err := lib.Create(context.Background(), library.WorkInput{Title: "QA", LaunchPath: &path, Progress: "playing", Favorite: true})
	if err != nil {
		t.Fatal(err)
	}
	return work
}
func requireState(t *testing.T, s *Service, id, state string) {
	t.Helper()
	statuses, err := s.Statuses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range statuses {
		if item.WorkID == id {
			if item.State != state {
				t.Fatalf("status %+v; want %s", item, state)
			}
			return
		}
	}
	t.Fatal("missing state", id)
}

func TestReservationAcrossInstancesAndMutations(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first, second := openTestLibrary(t, dir), openTestLibrary(t, dir)
	work := createTestWork(t, first, `C:\QA\日本語 空格.exe`)
	other := createTestWork(t, first, *work.LaunchPath)
	owner := library.ProcessIdentity{PID: 10, Created: 100}
	root := library.ProcessIdentity{PID: 20, Created: 200}
	entered, proceed, result := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	defer func() {
		select {
		case <-proceed:
		default:
			close(proceed)
		}
	}()
	j := &fakeJob{count: 1}
	platform := fakePlatform{
		owner: owner,
		create: func(_ string, path string, prepare func(library.ProcessIdentity) error) (job, bool, error) {
			if path != *work.LaunchPath {
				return nil, true, errors.New("unexpected path snapshot")
			}
			close(entered)
			<-proceed
			if err := prepare(root); err != nil {
				return nil, true, err
			}
			return j, true, nil
		},
		recover: func(string) (job, error) { return &fakeJob{count: 1}, nil },
	}
	a, b := newService(first, platform, nil), newService(second, platform, nil)
	defer a.Close()
	defer b.Close()
	go func() { result <- a.Start(ctx, work.ID) }()
	<-entered
	defer func() {
		select {
		case <-proceed:
		default:
			close(proceed)
		}
	}()
	requireState(t, b, work.ID, Starting)
	for _, s := range []*Service{a, b} {
		if err := s.Start(ctx, work.ID); !errors.Is(err, library.ErrLaunchOccupied) {
			t.Fatalf("repeat launch: %v", err)
		}
	}
	if err := second.Delete(ctx, work.ID); !errors.Is(err, library.ErrLaunchOccupied) {
		t.Fatalf("delete: %v", err)
	}
	newPath := "new"
	input := library.WorkInput{Title: "改名", LaunchPath: &newPath, Progress: "playing", Favorite: true}
	if _, err := second.Update(ctx, work.ID, input); !errors.Is(err, library.ErrLaunchOccupied) {
		t.Fatalf("change: %v", err)
	}
	input.LaunchPath = work.LaunchPath
	if _, err := second.Update(ctx, work.ID, input); err != nil {
		t.Fatal(err)
	}
	independent, _, err := second.ReserveLaunch(ctx, other.ID, owner)
	if err != nil {
		t.Fatalf("same EXE other work: %v", err)
	}
	if err := second.ReleaseLaunch(ctx, independent.Token); err != nil {
		t.Fatal(err)
	}
	close(proceed)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	requireState(t, a, work.ID, Running)
	j.update(1, errors.New("query failed"))
	requireState(t, a, work.ID, Interrupted)
	if err := second.Delete(ctx, work.ID); !errors.Is(err, library.ErrLaunchOccupied) {
		t.Fatal(err)
	}
	j.update(0, nil)
	requireState(t, a, work.ID, Idle)
	if err := second.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed != 1 {
		t.Fatalf("job close count %d", j.closed)
	}
}

func TestRecoveryAndFailedLaunch(t *testing.T) {
	ctx := context.Background()
	lib := openTestLibrary(t, t.TempDir())
	work := createTestWork(t, lib, "ready")
	invalid := createTestWork(t, lib, "invalid")
	own := library.ProcessIdentity{PID: 20, Created: 22}
	root := library.ProcessIdentity{PID: 8, Created: 99}
	f := fakePlatform{owner: own, create: func(string, string, func(library.ProcessIdentity) error) (job, bool, error) {
		return nil, true, errors.New("create failed")
	}}
	s := newService(lib, f, nil)
	if err := s.Start(ctx, invalid.ID); !IsInvalidPath(err) {
		t.Fatal(err)
	}
	if err := s.Start(ctx, work.ID); err == nil {
		t.Fatal("expected create failure")
	}
	requireState(t, s, work.ID, Idle)
	requireState(t, s, invalid.ID, Idle)
	s.Close()
	r, _, err := lib.ReserveLaunch(ctx, work.ID, library.ProcessIdentity{PID: 7, Created: 98})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.PrepareLaunch(ctx, r.Token, root); err != nil {
		t.Fatal(err)
	}
	raw := &fakeJob{count: 1}
	f.recover = func(token string) (job, error) {
		if token != r.Token {
			t.Fatalf("wrong job: %s", token)
		}
		return raw, nil
	}
	s = newService(lib, f, nil)
	requireState(t, s, work.ID, Interrupted) // Assigned but resume was never confirmed.
	if err := lib.ActivateLaunch(ctx, r.Token); err != nil {
		t.Fatal(err)
	}
	requireState(t, s, work.ID, Running)
	s.Close()
	f.recover = nil
	f.live = func(p library.ProcessIdentity) identityState {
		if p == root {
			return alive
		}
		return gone
	}
	s = newService(lib, f, nil)
	defer s.Close()
	requireState(t, s, work.ID, Interrupted)
	if err := s.Start(ctx, work.ID); !errors.Is(err, library.ErrLaunchOccupied) {
		t.Fatal(err)
	}
}
