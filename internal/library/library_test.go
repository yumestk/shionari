package library_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

const tablePrefix = storage.TablePrefix

func TestWorksAcrossRestart(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "潮鳴り #1.sqlite")
	db, err := storage.Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	catalog := library.New(db, t.TempDir())
	empty, err := catalog.List(ctx)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("initial library = %v, %v", empty, err)
	}

	noPath, err := catalog.Create(ctx, library.WorkInput{Title: "  潮鳴り  "})
	if err != nil || noPath.ID != "1" || noPath.Title != "潮鳴り" || noPath.LaunchPath != nil {
		t.Fatalf("work without path = %+v, %v", noPath, err)
	}
	path := `C:\作品\潮鳴り\起動 ファイル.exe`
	withPath, err := catalog.Create(ctx, library.WorkInput{Title: "同じ海", LaunchPath: &path})
	if err != nil || withPath.ID != "2" || withPath.CreatedAtUtcMs == 0 {
		t.Fatalf("work with path = %+v, %v", withPath, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := storage.Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	works, err := library.New(reopened, filepath.Dir(file)).List(ctx)
	if err != nil || !reflect.DeepEqual(works, []library.WorkSummary{withPath, noPath}) {
		t.Fatalf("reopened library = %+v, %v", works, err)
	}

	var version int
	if err := reopened.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != storage.SchemaVersion() {
		t.Fatalf("schema version = %d, %v", version, err)
	}
}

func TestInvalidInputsAndRollback(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	catalog := library.New(db, t.TempDir())
	invalidPath := "invalid\x00path"
	cases := []struct {
		input library.WorkInput
		code  string
		field string
	}{
		{library.WorkInput{Title: "\t\u3000 "}, "INVALID_TITLE", "title"},
		{library.WorkInput{Title: "潮鳴り", LaunchPath: &invalidPath}, "INVALID_LAUNCH_PATH", "launchPath"},
	}
	for _, tc := range cases {
		_, err := catalog.Create(ctx, tc.input)
		var invalid library.InputError
		if !errors.As(err, &invalid) || invalid.Code != tc.code || invalid.Field != tc.field {
			t.Fatalf("expected %s for %s, got %v", tc.code, tc.field, err)
		}
	}

	_, err = db.Exec(`CREATE TRIGGER reject_config BEFORE INSERT ON ` + tablePrefix + `launch_configs
		BEGIN SELECT RAISE(ABORT, 'rejected config'); END`)
	if err != nil {
		t.Fatal(err)
	}
	validPath := `C:\games\game.exe`
	if _, err := catalog.Create(ctx, library.WorkInput{Title: "Rollback", LaunchPath: &validPath}); err == nil {
		t.Fatal("expected configuration insert failure")
	}
	works, err := catalog.List(ctx)
	if err != nil || len(works) != 0 {
		t.Fatalf("invalid input or failed transaction left works: %+v, %v", works, err)
	}
}

func TestWorksCRUD(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	catalog := library.New(db, dir)
	work, err := catalog.Create(ctx, library.WorkInput{Title: "潮鳴り"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "起動 ファイル.exe")
	if err := os.WriteFile(path, []byte("user original"), 0600); err != nil {
		t.Fatal(err)
	}
	input := library.WorkInput{Title: "同じ海", Synopsis: "中文\n日本語", LaunchPath: &path, Progress: "playing", Favorite: true}
	updated, err := catalog.Update(ctx, work.ID, input)
	if err != nil || updated.ID != work.ID || updated.CreatedAtUtcMs != work.CreatedAtUtcMs ||
		updated.Title != input.Title || updated.Synopsis != input.Synopsis || updated.Progress != "playing" ||
		!updated.Favorite || updated.LaunchPath == nil || *updated.LaunchPath != path {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	if detail, err := catalog.Get(ctx, work.ID); err != nil || !reflect.DeepEqual(updated, detail) {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	input.Progress = "running"
	if _, err := catalog.Update(ctx, work.ID, input); err == nil {
		t.Fatal("invalid progress accepted")
	} else {
		var issue library.InputError
		if !errors.As(err, &issue) || issue.Code != "INVALID_PROGRESS" {
			t.Fatalf("invalid progress: %v", err)
		}
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_path BEFORE UPDATE ON ` + tablePrefix + `launch_configs
		BEGIN SELECT RAISE(ABORT, 'test write failure'); END`); err != nil {
		t.Fatal(err)
	}
	other := `C:\作品\新しい ファイル.exe`
	input = library.WorkInput{Title: "不应保存", Progress: "on_hold", LaunchPath: &other}
	if _, err := catalog.Update(ctx, work.ID, input); err == nil {
		t.Fatal("expected path failure")
	}
	if again, err := catalog.Get(ctx, work.ID); err != nil || !reflect.DeepEqual(again, updated) {
		t.Fatalf("failed update changed work: %+v, %v", again, err)
	}
	if _, err := db.Exec("DROP TRIGGER reject_path"); err != nil {
		t.Fatal(err)
	}
	input.Title = updated.Title
	if changed, err := catalog.Update(ctx, work.ID, input); err != nil || changed.ID != work.ID ||
		changed.LaunchPath == nil || *changed.LaunchPath != other || changed.Progress != "on_hold" || changed.Favorite {
		t.Fatalf("modified path = %+v, %v", changed, err)
	}
	if starred, err := catalog.SetFavorite(ctx, work.ID, true); err != nil || !starred.Favorite || starred.Progress != "on_hold" {
		t.Fatalf("favorite changed progress: %+v, %v", starred, err)
	}
	blank := "\u3000"
	input.LaunchPath = &blank
	input.Progress = "completed"
	if cleared, err := catalog.Update(ctx, work.ID, input); err != nil || cleared.LaunchPath != nil || cleared.ID != work.ID {
		t.Fatalf("cleared path = %+v, %v", cleared, err)
	}
	input.LaunchPath = &path
	if _, err := catalog.Update(ctx, work.ID, input); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Delete(ctx, work.ID); !errors.Is(err, library.ErrWorkNotFound) {
		t.Fatalf("repeated delete: %v", err)
	}
	if _, err := catalog.Get(ctx, work.ID); !errors.Is(err, library.ErrWorkNotFound) {
		t.Fatalf("deleted work lookup: %v", err)
	}
	var configs int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + tablePrefix + "launch_configs").Scan(&configs); err != nil || configs != 0 {
		t.Fatalf("retained configurations = %d, %v", configs, err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "user original" {
		t.Fatalf("deletion touched the original game: %q, %v", content, err)
	}
}

func TestLaunchWorksMatchesListProjection(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`
		INSERT INTO ` + tablePrefix + `works (id,title,created_at_utc_ms) VALUES (1,'none',100),(2,'manual',200),(3,'automatic',200);
		INSERT INTO ` + tablePrefix + `launch_configs VALUES(3,'C:\Games\潮鳴り.exe');
		INSERT INTO ` + tablePrefix + `manual_play_records(work_id,played_date,credited_ms) VALUES(2,'2025-12-31',60000);
		INSERT INTO ` + tablePrefix + `play_sessions VALUES
			('settled',3,'token',1,1,100,200,200,'job_empty',1),
			('empty',3,'token',1,1,201,250,250,'job_empty',0),
			('open',3,'token',1,1,300,400,NULL,NULL,1);
		INSERT INTO ` + tablePrefix + `play_spans VALUES ('settled',1,100,100),('open',1,300,100);
	`)
	if err != nil {
		t.Fatal(err)
	}
	catalog := library.New(db, dir)
	summary, err := catalog.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	projected, err := catalog.ListLaunchWorks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var expected []library.LaunchWork
	for _, work := range summary {
		expected = append(expected, library.LaunchWork{ID: work.ID, LaunchPath: work.LaunchPath, LastPlayedAtUtcMs: work.LastPlayedAtUtcMs})
	}
	if !reflect.DeepEqual(projected, expected) {
		t.Fatalf("status projection differs: %+v vs %+v", projected, expected)
	}
	if projected[0].ID != "3" || projected[0].LastPlayedAtUtcMs == nil || *projected[0].LastPlayedAtUtcMs != 200 ||
		projected[1].LastPlayedAtUtcMs != nil || projected[2].LastPlayedAtUtcMs != nil {
		t.Fatalf("status projection has incorrect play time or order: %+v", projected)
	}
}
