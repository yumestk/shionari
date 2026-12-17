package storage

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestAppearanceUpgradesAndPersists(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations[:6] {
		if _, err := legacy.ExecContext(ctx, migration); err != nil {
			legacy.Close()
			t.Fatal(err)
		}
	}
	_, err = legacy.ExecContext(ctx, "PRAGMA user_version=6; INSERT INTO works(id, title, created_at_utc_ms) VALUES(42, '既存作品', 1)")
	legacy.Close()
	if err != nil {
		t.Fatal(err)
	}

	db, err := openHistoricalFixture(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	assertPreferences := func(want Appearance) {
		t.Helper()
		if got, err := ReadAppearance(ctx, db); err != nil || got != want {
			t.Fatalf("appearance=%+v error=%v, want %+v", got, err, want)
		}
	}
	assertPreferences(Appearance{Blur: 50, Brightness: 70, Motion: "system"})
	var title string
	if err := db.QueryRowContext(ctx, "SELECT title FROM "+TablePrefix+"works WHERE id=42").Scan(&title); err != nil || title != "既存作品" {
		t.Fatalf("migration changed work: %q %v", title, err)
	}

	saved := Appearance{Blur: 0, Brightness: 100, Motion: "off"}
	if err := SaveAppearance(ctx, db, saved); err != nil {
		t.Fatal(err)
	}
	assertPreferences(saved)
	db.Close()
	db, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	assertPreferences(saved)

	for _, invalid := range []Appearance{
		{Blur: -5, Brightness: 70, Motion: "system"}, {Blur: 101, Brightness: 70, Motion: "system"},
		{Blur: 52, Brightness: 70, Motion: "system"}, {Blur: 50, Brightness: 15, Motion: "system"},
		{Blur: 50, Brightness: 105, Motion: "on"}, {Blur: 50, Brightness: 72, Motion: "on"},
		{Blur: 50, Brightness: 70, Motion: "unknown"},
	} {
		if err := SaveAppearance(ctx, db, invalid); !errors.Is(err, ErrInvalidAppearance) {
			t.Fatalf("invalid %+v returned %v", invalid, err)
		}
	}
	if _, err := db.ExecContext(ctx, "CREATE TRIGGER fail_appearance BEFORE UPDATE ON "+TablePrefix+"appearance_preferences BEGIN SELECT RAISE(ABORT, 'fixture'); END"); err != nil {
		t.Fatal(err)
	}
	if err := SaveAppearance(ctx, db, DefaultAppearance()); err == nil {
		t.Fatal("write failure was swallowed")
	}
	assertPreferences(saved)
	if _, err := db.ExecContext(ctx, `DROP TRIGGER fail_appearance; PRAGMA ignore_check_constraints=ON;
		UPDATE `+TablePrefix+`appearance_preferences SET blur=101, brightness=25, motion='obsolete'`); err != nil {
		t.Fatal(err)
	}
	assertPreferences(Appearance{Blur: 50, Brightness: 25, Motion: "system"})
	if err := SaveAppearance(ctx, db, DefaultAppearance()); err != nil {
		t.Fatal(err)
	}
	assertPreferences(DefaultAppearance())
}
