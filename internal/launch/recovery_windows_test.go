package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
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
	child := trackRecoveryFixture(t, dir, path, group)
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
	launcherCtx, cancelLauncher := context.WithTimeout(ctx, 10*time.Second)
	t.Cleanup(cancelLauncher)
	outside := exec.CommandContext(launcherCtx, path)
	outside.Dir = dir
	if err := outside.Start(); err != nil {
		t.Fatal(err)
	}
	outsideGroup := outside.Process.Pid
	t.Cleanup(func() {
		if err := outside.Wait(); err != nil {
			t.Errorf("cleanup of fixture launcher %d: %v", outsideGroup, err)
		}
	})
	outsideChild := trackRecoveryFixture(t, dir, path, outsideGroup)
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
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected a replacement reservation: %+v %v", rows, err)
	}
	replacementGroup := int(rows[0].Root.PID)
	replacement := trackRecoveryFixture(t, dir, path, replacementGroup)
	if rows[0].Token == run.Token {
		t.Fatal("expected a fresh launch token")
	}
	if _, err := second.Recover(ctx, work.ID, status.RecoveryKey, true, false); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}
	if err := lib.ReleaseObservedLaunch(ctx, run, library.PlaySettlement{Reason: library.PlayJobEmpty}); !errors.Is(err, library.ErrLaunchChanged) {
		t.Fatal(err)
	}
	requireState(t, second, work.ID, Running)
	release(t, dir, replacementGroup)
	waitFixtureExit(t, replacement)
	waitFixtureIdle(t, second, work.ID)
	if _, err := lib.Update(ctx, work.ID, library.WorkInput{Title: work.Title, Progress: work.Progress}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
}

// The depth-two fixture publishes a marker in each process before spawning its
// child. Keep the leaf handle across assertions and drain the whole group before
// TempDir removes the shared EXE, even if an assertion calls Fatal.
func trackRecoveryFixture(t *testing.T, dir, path string, group int) windows.Handle {
	t.Helper()
	var leaf windows.Handle
	t.Cleanup(func() {
		gate := filepath.Join(dir, "release-"+strconv.Itoa(group))
		released := false
		signal := func() {
			if !released {
				released = true
				if err := os.WriteFile(gate, nil, 0600); err != nil {
					t.Errorf("release fixture group %d: %v", group, err)
				}
			}
		}
		// If marker discovery aborts, still allow the fixture to exit by its gate.
		defer signal()
		if leaf == 0 {
			leaf = recoveryFixtureHandle(t, dir, path, group, 0)
		}
		signal()
		for depth := 0; depth <= 2; depth++ {
			handle := leaf
			if depth != 0 {
				handle = recoveryFixtureHandle(t, dir, path, group, depth)
			}
			if handle != 0 {
				if err := fixtureExit(handle); err != nil {
					t.Errorf("cleanup of fixture group %d depth %d: %v", group, depth, err)
				}
				if err := windows.CloseHandle(handle); err != nil {
					t.Errorf("close fixture group %d depth %d handle: %v", group, depth, err)
				}
			}
		}
	})
	leaf = recoveryFixtureHandle(t, dir, path, group, 0)
	if leaf == 0 {
		t.Fatalf("fixture group %d leaf is unavailable", group)
	}
	return leaf
}

func recoveryFixtureHandle(t *testing.T, dir, path string, group, depth int) windows.Handle {
	t.Helper()
	marker := waitMarker(t, dir, group, depth)
	if marker.Group != group || marker.Depth != depth ||
		!strings.EqualFold(marker.Directory, dir) || !strings.EqualFold(marker.Image, path) {
		t.Errorf("unexpected fixture marker for group %d depth %d: %+v", group, depth, marker)
		return 0
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(marker.PID))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0 // The marker was published, but its process has already exited.
	}
	if err != nil {
		t.Errorf("open fixture group %d depth %d PID %d: %v", group, depth, marker.PID, err)
		return 0
	}
	var image [windows.MAX_PATH]uint16
	size := uint32(len(image))
	err = windows.QueryFullProcessImageName(handle, 0, &image[0], &size)
	if err == nil && strings.EqualFold(windows.UTF16ToString(image[:size]), path) {
		return handle
	}
	// On exit or PID reuse, never wait on a handle we could not attribute.
	state, waitErr := windows.WaitForSingleObject(handle, 0)
	if err != nil && (waitErr != nil || state != windows.WAIT_OBJECT_0) {
		t.Errorf("check image of fixture group %d depth %d PID %d: %v", group, depth, marker.PID, err)
	}
	if err := windows.CloseHandle(handle); err != nil {
		t.Errorf("close unverified fixture handle: %v", err)
	}
	return 0
}

func fixtureExit(handle windows.Handle) error {
	state, err := windows.WaitForSingleObject(handle, 5000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("fixture did not exit after its gate opened (wait result %#x, error %v)", state, err)
	}
	return nil
}

func waitFixtureExit(t *testing.T, handle windows.Handle) {
	t.Helper()
	if err := fixtureExit(handle); err != nil {
		t.Fatal(err)
	}
}

func waitFixtureIdle(t *testing.T, s *Service, id string) {
	t.Helper()
	waitUntil(t, "reservation released", func() bool {
		return testStatus(t, s, id).State == Idle
	})
}

func TestNativePlayCheckpoint(t *testing.T) {
	if !nativePlayClock().valid {
		t.Fatal("Windows interrupt clocks unavailable")
	}
	ctx := t.Context()
	dir, path := fixture(t, "x64", 2)
	lib := openTestLibrary(t, t.TempDir())
	work := createTestWork(t, lib, path)
	s := New(lib, nil)
	t.Cleanup(s.Close)
	startPlayFixture(t, s, work.ID)
	runs, err := lib.Launches(ctx)
	if err != nil || len(runs) != 1 {
		t.Fatalf("expected reservation: %+v %v", runs, err)
	}
	root := runs[0].Root
	child := trackRecoveryFixture(t, dir, path, int(root.PID))
	waitUntil(t, "fixture root exits", func() bool { return (windowsPlatform{}).liveness(root) == gone })
	if storage.Phase7 {
		if record := playHistory(t, lib, work.ID); record.Current != nil || len(record.History) != 0 {
			t.Fatal("unconfirmed child inherited time", record)
		}
		pid, err := windows.GetProcessId(child)
		if err != nil {
			t.Fatal(err)
		}
		id, err := processIdentity(child, pid)
		if err != nil {
			t.Fatal(err)
		}
		target, ok := inspectProcess(id, false)
		if !ok || !strings.EqualFold(target.Image, path) {
			t.Fatal("failed to verify fixture identity and scope")
		}
		s.mu.Lock()
		member, err := s.jobs[runs[0].Token].member(id)
		s.mu.Unlock()
		if err != nil || !member {
			t.Fatal("fixture is not a live member", err)
		}
		if err := lib.BindPlayTarget(ctx, runs[0], target); err != nil {
			t.Fatal(err)
		}
	}
	waitUntil(t, "native play checkpoint", func() bool {
		record := playHistory(t, lib, work.ID)
		return record.Current != nil && record.Current.CreditedMs >= 4500
	})
	release(t, dir, int(root.PID))
	waitFixtureExit(t, child)
	waitFixtureIdle(t, s, work.ID)
	record := playHistory(t, lib, work.ID)
	if record.Current != nil || len(record.History) != 1 ||
		*record.History[0].EndReason != library.PlayJobEmpty || record.SettledMs < 4500 || record.SettledMs > 8500 {
		t.Fatalf("unexpected native checkpoint and settlement: %+v", record)
	}
}
