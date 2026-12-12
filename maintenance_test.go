package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/backup"
	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestMaintenanceDrainsRequestsAndRejectsNewMutations(t *testing.T) {
	dir := t.TempDir()
	l, err := backup.OpenLease(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	db, err := storage.Open(t.Context(), filepath.Join(dir, backup.DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db, library: library.New(db, dir), backupLease: l}
	leave, err := app.dataRequest()
	if err != nil {
		t.Fatal(err)
	}
	var released bool
	defer func() {
		if !released {
			leave()
		}
	}()
	entered := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- app.maintenance(t.Context(), func() error {
			close(entered)
			<-finish
			app.restartNeeded.Store(true)
			return nil
		})
	}()
	defer func() {
		select {
		case <-finish:
		default:
			close(finish)
		}
	}()
	deadline := time.After(5 * time.Second)
	for !app.maintaining.Load() {
		select {
		case <-deadline:
			t.Fatal("maintenance did not start")
		case <-time.After(time.Millisecond):
		}
	}
	select {
	case <-entered:
		t.Fatal("maintenance did not wait for admitted request")
	default:
	}
	assertDenied := func(err error) {
		t.Helper()
		var e appError
		if !errors.As(err, &e) || e.Code != "MAINTENANCE" {
			t.Fatalf("request did not respect the maintenance gate: %v", err)
		}
	}
	_, err = app.UpdateWork(t.Context(), "1", library.WorkInput{Title: "out of date"})
	assertDenied(err)
	_, err = app.ChooseCover(t.Context(), "1")
	assertDenied(err)
	_, err = app.ChooseBackground(t.Context(), "1")
	assertDenied(err)
	assertDenied(app.DeleteWork(t.Context(), "1"))
	assertDenied(app.StartGame(t.Context(), "1"))
	assertDenied(app.SaveAppearance(t.Context(), AppearanceInput{}))
	_, err = app.SavePersonal(t.Context(), "1", library.PersonalInput{})
	assertDenied(err)
	assertDenied(app.SaveManualPlay(t.Context(), "1", "", library.ManualPlayInput{}))
	assertDenied(app.DeleteManualPlay(t.Context(), "1", "1"))
	leave()
	released = true
	select {
	case <-entered:
	case <-deadline:
		t.Fatal("maintenance could not drain")
	}
	close(finish)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline:
		t.Fatal("maintenance did not finish")
	}
	var e appError
	if _, err := app.ListWorks(t.Context()); !errors.As(err, &e) || e.Code != "RESTART_REQUIRED" {
		t.Fatalf("old requests allowed after commit: %v", err)
	}
}
