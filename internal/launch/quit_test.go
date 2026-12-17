package launch

import (
	"context"
	"errors"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestIdleCheckSealsStartOnlyOnSuccess(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	j := &fakeJob{count: 1}
	s := playTestService(t, lib, gamePlatform(31, j), newManualPlayClock())
	work := createTestWork(t, lib, "game")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.HasTasks(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	startPlayFixture(t, s, work.ID)
	if active, err := s.HasTasks(t.Context()); err != nil || !active {
		t.Fatal(active, err)
	}
	j.update(0, nil)
	requireState(t, s, work.ID, Idle)
	if active, err := s.HasTasks(t.Context()); err != nil || active {
		t.Fatal(active, err)
	}
	if err := s.Start(t.Context(), work.ID); !errors.Is(err, ErrClosing) {
		t.Fatal(err)
	}
	s.Close()
}

func TestExplicitQuitDrainsThenStopsOnce(t *testing.T) {
	if !storage.Phase7 {
		t.Skip("requires the isolated v9 candidate")
	}
	lib := openTestLibrary(t, t.TempDir())
	j := &fakeJob{count: 1}
	os := gamePlatform(31, j)
	s := playTestService(t, lib, os, newManualPlayClock())
	work := createTestWork(t, lib, "game")
	other := createTestWork(t, lib, "later")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.StopAndQuit(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	entered, proceed := make(chan struct{}), make(chan struct{})
	start := os.create
	os.create = func(token, path string, prepare func(library.ProcessIdentity) error) (job, bool, error) {
		close(entered)
		<-proceed
		return start(token, path, prepare)
	}
	s.os = os
	launched, quit := make(chan error, 1), make(chan error, 1)
	go func() { launched <- s.Start(t.Context(), work.ID) }()
	<-entered
	go func() { quit <- s.StopAndQuit(t.Context()) }()
	close(proceed)
	if err := <-launched; err != nil {
		t.Fatal(err)
	}
	if err := <-quit; err != nil {
		t.Fatal(err)
	}
	if err := s.Start(t.Context(), other.ID); !errors.Is(err, ErrClosing) {
		t.Fatal(err)
	}
	b := playTestService(t, lib, gamePlatform(32, &fakeJob{count: 1}), newManualPlayClock())
	startPlayFixture(t, b, other.ID)
	if err := s.StopAndQuit(t.Context()); err != nil {
		t.Fatal(err)
	}
	runs, err := lib.Launches(t.Context())
	if err != nil || len(runs) != 2 || !runs[0].Stopped || runs[0].Phase != "running" || runs[1].Stopped {
		t.Fatal(runs, err)
	}
	s.Close()
	s.Close()
	if j.closed != 1 {
		t.Fatalf("closed %d Job handles", j.closed)
	}
}
