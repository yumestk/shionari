//go:build phase7qa

package launch

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"golang.org/x/sys/windows"
)

func TestNativeDirectEntry(t *testing.T) {
	if args := flag.Args(); len(args) == 3 && args[0] == "phase7-direct" {
		runDirectManager(t, args[1], args[2])
		return
	}
	dir, path := fixture(t, "x64", 0)
	if err := os.WriteFile(filepath.Join(dir, "fixture.json"), []byte(`{"Depth":0,"Seconds":60,"VisibleWindow":true}`), 0600); err != nil {
		t.Fatal(err)
	}

	// Keep the gate in the parent, even on a manager timeout or a failed DB reopen.
	t.Cleanup(func() { releaseDirectFixture(t, dir, path) })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	manager := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNativeDirectEntry$", "-test.v", "--", "phase7-direct", dir, path)
	output, err := manager.CombinedOutput()
	t.Logf("first manager: %s", output)
	if err != nil {
		t.Fatal(err)
	}

	lib := openTestLibrary(t, dir)
	run := soleRun(t, lib)
	group := int(run.Root.PID)
	state := (windowsPlatform{}).liveness(run.Root)
	if state != alive || run.Owner.PID != uint32(manager.Process.Pid) || (windowsPlatform{}).liveness(run.Owner) != gone {
		t.Fatalf("manager did not exit independently of the game: %+v state=%v", run, state)
	}
	if !run.Stopped || run.Target.ProcessIdentity != run.Root || run.SessionID != "" {
		t.Fatalf("lost stop intent or original launch: %+v", run)
	}
	before := playHistory(t, lib, run.WorkID)
	if before.Current != nil || len(before.History) != 1 || before.SettledMs < 4500 ||
		before.History[0].EndReason == nil || *before.History[0].EndReason != library.PlayManagerClosed {
		t.Fatalf("expected one checkpointed session settled by quit: %+v", before)
	}
	reopened := New(lib, nil)
	t.Cleanup(reopened.Close)
	deadline := time.Now().Add(playCheckpointEvery + time.Second)
	for {
		status := testStatus(t, reopened, run.WorkID)
		after := playHistory(t, lib, run.WorkID)
		if status.State == Idle || soleRun(t, lib) != run || !reflect.DeepEqual(after, before) {
			t.Fatalf("stopped game changed after restart: %+v %+v", status, after)
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if got, ok := inspectProcess(run.Root, true); !ok || got != run.Target {
		t.Fatal("game identity or window disappeared during restart check")
	}
	t.Logf("reopened manager %d: original game %d still visible, one closed session, total unchanged at %d ms", os.Getpid(), group, before.TotalMs)
}

func runDirectManager(t *testing.T, dir, path string) {
	lib := openTestLibrary(t, dir)
	work := createTestWork(t, lib, path)
	s := New(lib, nil)
	t.Cleanup(s.Close)
	if err := s.Start(t.Context(), work.ID); err != nil {
		t.Fatal(err)
	}
	run := soleRun(t, lib)
	group := int(run.Root.PID)
	m := waitMarker(t, dir, group, 0)
	if m.PID != group || m.Group != group || m.Parent != 0 || m.Depth != 0 || m.Arch != "amd64" ||
		!strings.EqualFold(m.Image, path) || !strings.EqualFold(m.Directory, dir) {
		t.Fatalf("wrong fixture: %+v", m)
	}
	j, err := (windowsPlatform{}).open(run.Token)
	if err != nil {
		t.Fatal(err)
	}
	count, err := j.active(run.Root)
	j.close()
	if err != nil || count != 1 {
		t.Fatalf("expected sole root in original Job: count=%d err=%v", count, err)
	}
	waitUntil(t, "watcher binds visible entry", func() bool { return soleRun(t, lib).Target.PID != 0 })
	bound := soleRun(t, lib)
	target, ok := inspectProcess(run.Root, true)
	if !ok || !strings.EqualFold(target.Image, path) || target.Scope == "" ||
		bound.Token != run.Token || bound.Target != target || bound.Epoch != 1 || bound.Stopped {
		t.Fatalf("automatic binding does not match the visible root: %+v", bound)
	}
	waitUntil(t, "automatic direct-entry checkpoint", func() bool {
		h := playHistory(t, lib, work.ID)
		return h.Current != nil && h.Current.CreditedMs >= 4500
	})
	current := playHistory(t, lib, work.ID).Current
	if current == nil || soleRun(t, lib).FloorMS <= 0 {
		t.Fatal("checkpoint not durable")
	}
	if err := s.StopAndQuit(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Close()
	h := playHistory(t, lib, work.ID)
	if h.Current != nil || len(h.History) != 1 || h.History[0].ID != current.ID ||
		h.SettledMs < current.CreditedMs || !soleRun(t, lib).Stopped || (windowsPlatform{}).liveness(run.Root) != alive {
		t.Fatalf("stop lost checkpoint or game: %+v", h)
	}
	t.Logf("automatically bound root=%d, Job members=%d, checkpoint=%d ms, settled=%d ms", group, count, current.CreditedMs, h.SettledMs)
}

func releaseDirectFixture(t *testing.T, dir, path string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		var group int
		if _, err := fmt.Sscanf(file.Name(), "started-%d-0.json", &group); err != nil {
			continue
		}
		handle := recoveryFixtureHandle(t, dir, path, group, 0)
		if handle != 0 {
			defer windows.CloseHandle(handle)
		}
		release(t, dir, group)
		if handle != 0 {
			waitFixtureExit(t, handle)
		}
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("exited-%d", group))); err != nil {
			t.Errorf("fixture did not exit through the gate: %v", err)
		}
	}
}
