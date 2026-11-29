package library_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestWorksAcrossRestart(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "潮鳴り #1.sqlite")
	db, err := storage.Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	catalog := library.New(db)
	empty, err := catalog.List(ctx)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("initial library = %v, %v", empty, err)
	}

	noPath, err := catalog.Create(ctx, library.CreateWorkInput{Title: "  潮鳴り  "})
	if err != nil || noPath.ID != "1" || noPath.Title != "潮鳴り" || noPath.LaunchPath != nil {
		t.Fatalf("work without path = %+v, %v", noPath, err)
	}
	path := `C:\作品\潮鳴り\起動 ファイル.exe`
	withPath, err := catalog.Create(ctx, library.CreateWorkInput{Title: "同じ海", LaunchPath: &path})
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
	works, err := library.New(reopened).List(ctx)
	if err != nil || !reflect.DeepEqual(works, []library.WorkSummary{withPath, noPath}) {
		t.Fatalf("reopened library = %+v, %v", works, err)
	}

	var version int
	if err := reopened.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 1 {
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

	catalog := library.New(db)
	invalidPath := "invalid\x00path"
	cases := []struct {
		input library.CreateWorkInput
		code  string
		field string
	}{
		{library.CreateWorkInput{Title: "\t\u3000 "}, "INVALID_TITLE", "title"},
		{library.CreateWorkInput{Title: "潮鳴り", LaunchPath: &invalidPath}, "INVALID_LAUNCH_PATH", "launchPath"},
	}
	for _, tc := range cases {
		_, err := catalog.Create(ctx, tc.input)
		var invalid library.InputError
		if !errors.As(err, &invalid) || invalid.Code != tc.code || invalid.Field != tc.field {
			t.Fatalf("expected %s for %s, got %v", tc.code, tc.field, err)
		}
	}

	_, err = db.Exec(`CREATE TRIGGER reject_config BEFORE INSERT ON launch_configs
		BEGIN SELECT RAISE(ABORT, 'rejected config'); END`)
	if err != nil {
		t.Fatal(err)
	}
	validPath := `C:\games\game.exe`
	if _, err := catalog.Create(ctx, library.CreateWorkInput{Title: "Rollback", LaunchPath: &validPath}); err == nil {
		t.Fatal("expected configuration insert failure")
	}
	works, err := catalog.List(ctx)
	if err != nil || len(works) != 0 {
		t.Fatalf("invalid input or failed transaction left works: %+v, %v", works, err)
	}
}
