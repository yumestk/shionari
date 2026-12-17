package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/storage"
)

func TestSettingsUseActualDataDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SHIONARI_DATA_DIR", dir)
	if storage.Phase7 {
		if err := os.WriteFile(filepath.Join(dir, ".shionari-phase7-qa"), []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	resolved, err := dataDirectory()
	if err != nil || resolved != dir {
		t.Fatalf("data directory: %q %v", resolved, err)
	}
	app := &App{dataDir: resolved}
	if info := app.GetAppDetails(); info.DataDir != dir || info.Version == "" {
		t.Fatalf("app details: %+v", info)
	}

	calls := 0
	fixtureError := errors.New("OS denied open")
	reveal := func(path string) error {
		calls++
		if path != resolved {
			t.Fatalf("opened unexpected directory %q", path)
		}
		return fixtureError
	}
	if err := openDataDirectory(resolved, reveal); !errors.Is(err, fixtureError) {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "relative", filepath.Join(dir, "absent"), file} {
		if err := openDataDirectory(invalid, reveal); err == nil {
			t.Fatalf("opened invalid path %q", invalid)
		}
	}
	if calls != 1 {
		t.Fatalf("platform open called %d times", calls)
	}
	if err := app.OpenAboutLink("https://example.com"); err == nil {
		t.Fatal("accepted arbitrary link")
	}
}

func TestAppearanceRejectsMissingIPCFields(t *testing.T) {
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "settings.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db}
	brightness, motion := 100, "on"
	if err := app.SaveAppearance(t.Context(), AppearanceInput{Brightness: &brightness, Motion: &motion}); err == nil {
		t.Fatal("accepted missing blur")
	}
	zero := 0
	if err := app.SaveAppearance(t.Context(), AppearanceInput{Blur: &zero, Brightness: &brightness, Motion: &motion}); err != nil {
		t.Fatal(err)
	}
	got, err := app.GetAppearance(t.Context())
	if err != nil || got.Preferences.Blur != 0 || got.Defaults.Blur != 50 {
		t.Fatalf("settings: %+v %v", got, err)
	}
}
