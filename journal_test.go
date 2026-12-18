package main

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestCoastJournal(t *testing.T) {
	ctx := t.Context()
	if storage.SchemaVersion() != 8 {
		t.Fatal("expected v8")
	}
	dir := t.TempDir()
	open := func(root string) *App {
		db, err := storage.Open(ctx, filepath.Join(root, "shionari.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		a := &App{db: db, library: library.New(db, root)}
		a.backups.Active = root
		return a
	}
	a := open(dir)
	w, err := a.CreateWork(ctx, library.WorkInput{Title: "夏の島", Synopsis: "作品简介", Favorite: true})
	if err != nil {
		t.Fatal(err)
	}
	id, created := w.ID, w.CreatedAtUtcMs
	if text, err := a.ReadNote(ctx, id, created); err != nil || text != "" {
		t.Fatal(text, err)
	}
	if matches, err := a.SearchNotes(ctx, "test"); err != nil || len(matches) != 0 {
		t.Fatal(matches, err)
	}
	const note = "潮風\n夏末。Coast 100%"
	if err := a.SaveNote(ctx, id, created, "", note); err != nil {
		t.Fatal(err)
	}
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	b := open(dir)
	if err := b.SaveNote(ctx, id, created, "", note); err != nil {
		t.Fatal("retry", err)
	}
	var conflict appError
	if err := b.SaveNote(ctx, id, created, "", "覆盖"); !errors.As(err, &conflict) || conflict.Code != "NOTE_CONFLICT" {
		t.Fatal(err)
	}
	if err := b.SaveNote(ctx, id, created+1, note, "错库"); err == nil {
		t.Fatal("stale work")
	}
	if text, err := b.ReadNote(ctx, id, created); err != nil || text != note {
		t.Fatal(text, err)
	}
	if _, err := b.SetProgress(ctx, id, "bad"); err == nil {
		t.Fatal("invalid progress")
	}
	current, err := b.SetProgress(ctx, id, "playing")
	if err != nil || current.Progress != "playing" || !current.Favorite || current.Synopsis != w.Synopsis {
		t.Fatal(current, err)
	}
	matches, err := b.SearchNotes(ctx, "夏末 coast 潮_ 不匹配")
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	for _, terms := range matches {
		if len(terms) != 2 || terms[0] != "夏末" || terms[1] != "coast" {
			t.Fatal(terms)
		}
	}
	if err := b.SaveNote(ctx, id, created, note, ""); err != nil {
		t.Fatal(err)
	}
	if text, err := b.ReadNote(ctx, id, created); err != nil || text != "" {
		t.Fatal(text, err)
	}
	if err := b.DeleteWork(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := b.SaveNote(ctx, id, created, "", "lost"); err == nil {
		t.Fatal("deleted work")
	}
}
