//go:build !phase7qa

package library_test

import (
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

// This is a negative control. Even a transactional sidecar is invisible to v8.
func TestPhase7AttachedStopDoesNotFenceV8(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	path := filepath.Join(dir, "test.db")
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	legacy, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	lib := library.New(legacy, dir)
	exe := "entry.exe"
	w, err := lib.Create(ctx, library.WorkInput{Title: "合成", LaunchPath: &exe})
	if err != nil {
		t.Fatal(err)
	}
	pid := library.ProcessIdentity{PID: 111, Created: 1234}
	run, _, err := lib.ReserveLaunch(ctx, w.ID, pid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("ATTACH DATABASE ? AS control", filepath.Join(dir, "control.db")); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE control.stops(token TEXT PRIMARY KEY) STRICT;
		INSERT INTO control.stops SELECT token FROM main.launches;
		UPDATE main.play_sessions SET end_reason='manager_closed', closed_at_utc_ms=last_confirmed_at_utc_ms
		WHERE closed_at_utc_ms IS NULL`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := storage.MatchesSchema(ctx, db, 8); err != nil {
		t.Fatal(err)
	}
	run.Root = library.ProcessIdentity{PID: 222, Created: 2345}
	if err := lib.PrepareLaunch(ctx, run.Token, run.Root); err != nil {
		t.Fatal(err)
	}
	if err := lib.ActivateLaunch(ctx, run.Token); err != nil {
		t.Fatal(err)
	}
	run.Phase = "running"
	owner := library.PlayOwner{ID: "post-stop", Token: run.Token, ProcessIdentity: pid}
	ok, err := lib.SyncPlay(ctx, run, owner, func() (int64, bool) { return 100, true }, func(library.ProcessIdentity) bool { return false })
	if !ok || err != nil {
		t.Fatal("v8 claim did not reproduce", ok, err)
	}
	if err := lib.CheckpointPlay(ctx, library.PlayCheckpoint{PlayOwner: owner, Sequence: 1, Start: 100, Credited: 5000, Confirmed: 5100}); err != nil {
		t.Fatal(err)
	}
	var credited int64
	err = db.QueryRow(`SELECT credited_ms FROM main.play_spans p JOIN main.play_sessions s ON p.session_id=s.id
		JOIN control.stops c ON c.token=s.launch_token WHERE s.id=?`, owner.ID).Scan(&credited)
	if err != nil || credited != 5000 {
		t.Fatalf("expected a stopped token with a new 5000 ms checkpoint, got %d %v", credited, err)
	}
}
