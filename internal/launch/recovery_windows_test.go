package launch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"golang.org/x/sys/windows"
)

func TestNativeLostJobRecovery(t *testing.T) {
	ctx := context.Background()
	dir, path := fixture(t, "x64", 2)
	dbDir := t.TempDir()
	lib := openTestLibrary(t, dbDir)
	work := createTestWork(t, lib, path)
	first := New(lib, nil)
	t.Cleanup(first.Close)
	if err := first.Start(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := lib.Launches(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected reservation: %+v %v", rows, err)
	}
	run := rows[0]
	group := int(run.Root.PID)
	defer release(t, dir, group)
	leaf := waitMarker(t, dir, group, 0)
	child := fixtureProcessHandle(t, leaf)
	p := windowsPlatform{}
	waitUntil(t, "root launcher exits", func() bool { return p.liveness(run.Root) == gone })
	requireState(t, first, work.ID, Running)
	first.Close()
	if state, err := windows.WaitForSingleObject(child, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("game did not survive the last Shionari Job HANDLE", state, err)
	}

	lib = openTestLibrary(t, dbDir)
	second := New(lib, nil)
	t.Cleanup(second.Close)
	if reopened, err := p.open(run.Token); err == nil {
		// Some environments may retain the original Job. Verify the automatic
		// branch in that case and record that the QA loss did not reproduce.
		defer reopened.close()
		requireState(t, second, work.ID, Running)
		release(t, dir, group)
		waitFixtureExit(t, child)
		waitFixtureIdle(t, second, work.ID)
		t.Log("original Job remained observable; manual loss scenario did not reproduce")
		return
	} else if !errors.Is(err, errJobMissing) {
		t.Fatal(err)
	}
	status := testStatus(t, second, work.ID)
	if status.State != Interrupted || status.RecoveryKey == "" || status.RecoveryRequiresRestart {
		t.Fatalf("expected a lost Job with a known root identity: %+v", status)
	}
	if _, err := second.Recover(ctx, work.ID, status.RecoveryKey, false, false); !errors.Is(err, ErrRecoveryConfirmation) {
		t.Fatal(err)
	}
	if got := testStatus(t, second, work.ID); got.RecoveryKey != status.RecoveryKey {
		t.Fatalf("cancel changed the reservation: %+v", got)
	}
	release(t, dir, group)
	waitFixtureExit(t, child)
	requireState(t, second, work.ID, Interrupted)

	// Leave an independent launch of the same EXE running during recovery.
	outside := exec.Command(path)
	outside.Dir = dir
	if err := outside.Start(); err != nil {
		t.Fatal(err)
	}
	outsideGroup := outside.Process.Pid
	defer func() {
		_ = os.WriteFile(filepath.Join(dir, "release-"+strconv.Itoa(outsideGroup)), nil, 0600)
		_ = outside.Wait()
	}()
	outsideChild := fixtureProcessHandle(t, waitMarker(t, dir, outsideGroup, 0))
	reason, err := second.Recover(ctx, work.ID, status.RecoveryKey, true, false)
	if err != nil || reason != ReleaseUserConfirmed {
		t.Fatalf("expected manual release after child exit: %q %v", reason, err)
	}
	waitFixtureIdle(t, second, work.ID)
	if state, err := windows.WaitForSingleObject(outsideChild, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("recovery touched an external process", state, err)
	}

	if err := second.Start(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	rows, err = lib.Launches(ctx)
	if err != nil || len(rows) != 1 || rows[0].Token == run.Token {
		t.Fatalf("expected a fresh reservation: %+v %v", rows, err)
	}
	replacementGroup := int(rows[0].Root.PID)
	defer release(t, dir, replacementGroup)
	waitMarker(t, dir, replacementGroup, 0)
	if _, err := second.Recover(ctx, work.ID, status.RecoveryKey, true, false); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}
	if err := lib.ReleaseObservedLaunch(ctx, run); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}
	requireState(t, second, work.ID, Running)
	release(t, dir, replacementGroup)
	waitFixtureIdle(t, second, work.ID)
	if _, err := lib.Update(ctx, work.ID, library.WorkInput{Title: work.Title, Progress: work.Progress}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
}

func fixtureProcessHandle(t *testing.T, marker fixtureMarker) windows.Handle {
	t.Helper()
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(marker.PID))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })
	return handle
}

func waitFixtureExit(t *testing.T, handle windows.Handle) {
	t.Helper()
	state, err := windows.WaitForSingleObject(handle, 5000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("fixture did not exit by test gate", state, err)
	}
}

func waitFixtureIdle(t *testing.T, s *Service, id string) {
	t.Helper()
	waitUntil(t, "reservation released", func() bool {
		return testStatus(t, s, id).State == Idle
	})
}
