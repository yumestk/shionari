package library_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func bindFixture(t *testing.T, lib *library.Library, run library.Launch) library.Launch {
	t.Helper()
	if !storage.Phase7 {
		return run
	}
	target := library.PlayBinding{ProcessIdentity: run.Root, Image: "game.exe", Scope: "test"}
	if err := lib.BindPlayTarget(t.Context(), run, target); err != nil {
		t.Fatal(err)
	}
	run.Target, run.Epoch = target, 1
	return run
}

func TestPlayCheckpointAndReleaseTransactions(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "play.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, dir)
	path := "game.exe"
	work, err := lib.Create(ctx, library.WorkInput{Title: "game", LaunchPath: &path})
	if err != nil {
		t.Fatal(err)
	}
	pid := library.ProcessIdentity{PID: 31, Created: 41}
	start := time.Date(2026, time.December, 31, 23, 59, 58, 0, time.UTC).UnixMilli()
	reserve := func() library.Launch {
		run, _, err := lib.ReserveLaunch(ctx, work.ID, pid)
		if err != nil {
			t.Fatal(err)
		}
		if err := lib.PrepareLaunch(ctx, run.Token, library.ProcessIdentity{PID: 51, Created: 61}); err != nil {
			t.Fatal(err)
		}
		if err := lib.ActivateLaunch(ctx, run.Token); err != nil {
			t.Fatal(err)
		}
		runs, err := lib.Launches(ctx)
		if err != nil || len(runs) != 1 {
			t.Fatalf("reservation: %+v %v", runs, err)
		}
		return bindFixture(t, lib, runs[0])
	}
	run := reserve()
	died := func(library.ProcessIdentity) bool { return false }
	owner := library.PlayOwner{ID: "first-session", Token: run.Token, Epoch: run.Epoch, ProcessIdentity: pid}
	for range 2 { // Retry a committed claim when its acknowledgement was lost.
		if claimed, err := lib.SyncPlay(ctx, run, owner, func() (int64, bool) { return start, true }, died); err != nil || !claimed {
			t.Fatal(claimed, err)
		}
	}
	if err := lib.Delete(ctx, work.ID); !errors.Is(err, library.ErrLaunchOccupied) {
		t.Fatal("delete allowed before settlement", err)
	}

	point := library.PlayCheckpoint{PlayOwner: owner, Sequence: 1, UptimeMS: 5000, Start: start, Credited: 5000, Confirmed: start + 5000}
	if err := lib.CheckpointPlay(ctx, point); err != nil {
		t.Fatal(err)
	}
	// Assume the response to the first commit was lost. Retry the exact
	// version and verify the authoritative absolute value didn't increase.
	if err := lib.CheckpointPlay(ctx, point); !errors.Is(err, library.ErrPlayChanged) {
		t.Fatal("old version accepted", err)
	}
	if _, err := db.Exec(`CREATE TRIGGER release_failure BEFORE DELETE ON ` + tablePrefix + `launches BEGIN SELECT RAISE(ABORT,'release failed'); END`); err != nil {
		t.Fatal(err)
	}
	runs, err := lib.Launches(ctx)
	if err != nil || len(runs) != 1 {
		t.Fatal(runs, err)
	}
	run = runs[0]
	point.Revision++
	point.Credited = 6000
	point.UptimeMS = 6000
	point.Confirmed = start + 6000
	// The UPDATE succeeds but a deferred foreign key makes COMMIT fail.
	if _, err := db.Exec(`
		CREATE TABLE commit_fault (id INTEGER REFERENCES ` + tablePrefix + `works(id) DEFERRABLE INITIALLY DEFERRED);
		CREATE TRIGGER fail_checkpoint_commit AFTER UPDATE ON ` + tablePrefix + `play_spans
		BEGIN INSERT INTO commit_fault VALUES(-1); END;
	`); err != nil {
		t.Fatal(err)
	}
	if err := lib.CheckpointPlay(ctx, point); err == nil {
		t.Fatal("deferred constraint did not reject checkpoint commit")
	}
	if _, err := db.Exec("DROP TRIGGER fail_checkpoint_commit; DROP TABLE commit_fault"); err != nil {
		t.Fatal(err)
	}
	end := library.PlaySettlement{Reason: library.PlayJobEmpty, At: &point.Confirmed, Point: &point}
	if err := lib.ReleaseObservedLaunch(ctx, run, end); err == nil {
		t.Fatal("release failure ignored")
	}
	var credited, storedStart, revision int64
	err = db.QueryRow(`SELECT p.credited_ms,p.start_utc_ms,s.revision FROM `+tablePrefix+`play_sessions s JOIN `+tablePrefix+`play_spans p
		ON p.session_id=s.id WHERE s.closed_at_utc_ms IS NULL`).Scan(&credited, &storedStart, &revision)
	if err != nil || credited != 5000 || storedStart != start || revision != 1 {
		t.Fatalf("failed settlement changed checkpoint: %d %d %d %v", credited, storedStart, revision, err)
	}
	if _, err := db.Exec("DROP TRIGGER release_failure"); err != nil {
		t.Fatal(err)
	}
	if err := lib.ReleaseObservedLaunch(ctx, run, end); err != nil {
		t.Fatal(err)
	}
	fresh := reserve()
	if err := lib.ReleaseObservedLaunch(ctx, run, end); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal("stale settlement accepted", err)
	}
	if err := lib.CheckpointPlay(ctx, point); !errors.Is(err, library.ErrPlayChanged) {
		t.Fatal("stale checkpoint accepted", err)
	}
	record, err := lib.PlayHistory(ctx, work.ID)
	if err != nil || len(record.History) != 1 || record.SettledMs != 6000 ||
		(record.LastPlayedAtUtcMs == nil || time.UnixMilli(*record.LastPlayedAtUtcMs).UTC().Year() != 2027) {
		t.Fatalf("incorrect cross-year span or duplicate settlement: %+v %v", record, err)
	}
	if err := lib.ReleaseObservedLaunch(ctx, fresh, library.PlaySettlement{Reason: library.PlayJobEmpty}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.QueryRow("SELECT (SELECT COUNT(*) FROM " + tablePrefix + "play_sessions)+(SELECT COUNT(*) FROM " + tablePrefix + "play_spans)").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("delete didn't cascade: %d %v", remaining, err)
	}
}

func TestPlayHistoryDatesUseCreditedSpans(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "history.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lib := library.New(db, dir)
	work, err := lib.Create(ctx, library.WorkInput{Title: "history"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO `+tablePrefix+`play_sessions
		(id,work_id,launch_token,owner_pid,owner_created,started_at_utc_ms,last_confirmed_at_utc_ms,closed_at_utc_ms,end_reason)
		VALUES ('empty',?,'a',1,2,10,3000,3000,'interrupted'),('valid',?,'b',1,2,100,1100,1150,'job_empty'),
			('now',?,'c',1,2,2000,2100,NULL,NULL)`, work.ID, work.ID, work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO " + tablePrefix + "play_spans VALUES ('valid',1,200,900),('now',1,2040,60)"); err != nil {
		t.Fatal(err)
	}
	history, err := lib.PlayHistory(ctx, work.ID)
	if err != nil || history.FirstPlayedAtUtcMs == nil || *history.FirstPlayedAtUtcMs != 200 ||
		history.LastPlayedAtUtcMs == nil || *history.LastPlayedAtUtcMs != 2100 || history.SettledMs != 900 ||
		history.Current == nil || history.Current.CreditedMs != 60 {
		t.Fatalf("wrong play history: %+v %v", history, err)
	}
}
