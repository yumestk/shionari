package winjob

import (
	"debug/pe"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// JOBOBJECT_BASIC_ACCOUNTING_INFORMATION from winnt.h.
type jobAccounting struct {
	totalUserTime, totalKernelTime       int64
	periodUserTime, periodKernelTime     int64
	pageFaults, totalProcesses           uint32
	activeProcesses, terminatedProcesses uint32
}

func startInJob(job windows.Handle, exe string, args ...string) (windows.Handle, error) {
	image, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{exe}, args...)))
	if err != nil {
		return 0, err
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var process windows.ProcessInformation
	err = windows.CreateProcess(image, line, nil, nil, false, windows.CREATE_SUSPENDED,
		nil, nil, &startup, &process)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(process.Thread)

	if err = windows.AssignProcessToJobObject(job, process.Process); err == nil {
		_, err = windows.ResumeThread(process.Thread)
	}
	if err != nil {
		windows.TerminateProcess(process.Process, 1)
		windows.CloseHandle(process.Process)
		return 0, err
	}
	return process.Process, nil
}

func activeProcesses(t *testing.T, job windows.Handle) uint32 {
	t.Helper()
	var info jobAccounting
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
	if err != nil {
		t.Fatal(err)
	}
	return info.activeProcesses
}

func fixtureArgs(role, gate string) []string {
	return []string{"-test.run=^TestFixture$", "--", role, gate}
}

func TestFixture(t *testing.T) {
	args := flag.Args()
	if len(args) == 0 {
		t.Skip("helper process only")
	}
	if len(args) != 2 {
		t.Fatal("expected fixture role and gate path")
	}
	role, gate := args[0], args[1]
	switch role {
	case "launcher":
		command := exec.Command(os.Args[0], fixtureArgs("game", gate)...)
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		if err := command.Process.Release(); err != nil {
			t.Fatal(err)
		}
	case "game", "game-ack":
		waitForFile(t, gate, 30*time.Second)
		if role == "game-ack" {
			writeMarker(t, gate+".survived")
		}
	case "manager":
		job := newJob(t)
		process, err := startInJob(job, os.Args[0], fixtureArgs("game-ack", gate)...)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(process)
		writeMarker(t, gate+".ready")
		event, err := windows.WaitForSingleObject(process, 35000)
		if err != nil || event != windows.WAIT_OBJECT_0 {
			t.Fatalf("fixture wait returned %d, %v", event, err)
		}
	default:
		t.Fatalf("unknown fixture role %q", role)
	}
}

func writeMarker(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_, err := os.Stat(path)
		if err == nil {
			return
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func newJob(t *testing.T) windows.Handle {
	t.Helper()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Cleanup only touches this test's own processes.
		windows.TerminateJobObject(job, 1)
		windows.CloseHandle(job)
	})
	return job
}

func requireExit(t *testing.T, process windows.Handle) {
	t.Helper()
	event, err := windows.WaitForSingleObject(process, 5000)
	if err != nil || event != windows.WAIT_OBJECT_0 {
		t.Fatalf("wait returned %d, %v", event, err)
	}
	var status uint32
	if err := windows.GetExitCodeProcess(process, &status); err != nil || status != 0 {
		t.Fatalf("unexpected exit status %d, %v", status, err)
	}
}

func TestJobTracking(t *testing.T) {
	for _, role := range []string{"game", "launcher", "missing", "x86"} {
		t.Run(role, func(t *testing.T) {
			dir := t.TempDir()
			job := newJob(t)
			exe := os.Args[0]
			fixtureRole := role
			if role == "missing" {
				exe = filepath.Join(dir, "missing.exe")
			} else if role == "x86" {
				path, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				exe = filepath.Join(filepath.Dir(path), "job-fixture-x86.exe")
				image, err := pe.Open(exe)
				if err != nil {
					t.Fatal(err)
				}
				defer image.Close()
				if image.Machine != pe.IMAGE_FILE_MACHINE_I386 {
					t.Fatalf("expected an x86 fixture, found PE machine %#x", image.Machine)
				}
				fixtureRole = "game"
			}
			gate := filepath.Join(dir, "release 日本語 game")
			process, err := startInJob(job, exe, fixtureArgs(fixtureRole, gate)...)
			if role == "missing" {
				if !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || activeProcesses(t, job) != 0 {
					t.Fatalf("missing executable left unexpected launch state: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer windows.CloseHandle(process)
			if role == "launcher" {
				requireExit(t, process)
			}
			if count := activeProcesses(t, job); count != 1 {
				t.Fatalf("expected one live process, got %d", count)
			}
			writeMarker(t, gate)
			if fixtureRole == "game" {
				requireExit(t, process)
			}
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if activeProcesses(t, job) == 0 {
					return
				}
				time.Sleep(25 * time.Millisecond)
			}
			t.Fatal("job still contains live processes after release")
		})
	}
}

func TestManagerCrash(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "release")
	manager := exec.Command(os.Args[0], fixtureArgs("manager", gate)...)
	manager.Stdout = os.Stdout
	manager.Stderr = os.Stderr
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	defer func() {
		if !stopped {
			manager.Process.Kill()
			manager.Wait()
		}
	}()
	waitForFile(t, gate+".ready", 10*time.Second)
	if err := manager.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	err := manager.Wait()
	stopped = true
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("expected abnormal manager exit, got %v", err)
	}
	// Only release the game after Windows has closed the manager's Job handle.
	writeMarker(t, gate)
	waitForFile(t, gate+".survived", 10*time.Second)
}

func TestJobIsolation(t *testing.T) {
	dir := t.TempDir()
	jobA, jobB := newJob(t), newJob(t)
	gateB := filepath.Join(dir, "release B")
	processA, err := startInJob(jobA, os.Args[0], fixtureArgs("game", filepath.Join(dir, "release A"))...)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(processA)
	processB, err := startInJob(jobB, os.Args[0], fixtureArgs("game", gateB)...)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(processB)
	if a, b := activeProcesses(t, jobA), activeProcesses(t, jobB); a != 1 || b != 1 {
		t.Fatalf("expected one process in each job, got %d and %d", a, b)
	}
	if err := windows.TerminateJobObject(jobA, 41); err != nil {
		t.Fatal(err)
	}
	event, err := windows.WaitForSingleObject(processA, 5000)
	var status uint32
	if err != nil || event != windows.WAIT_OBJECT_0 {
		t.Fatalf("Job A wait returned %d, %v", event, err)
	}
	if err := windows.GetExitCodeProcess(processA, &status); err != nil || status != 41 {
		t.Fatalf("expected Job A exit code 41, got %d, %v", status, err)
	}
	event, err = windows.WaitForSingleObject(processB, 0)
	if err != nil || event != uint32(windows.WAIT_TIMEOUT) || activeProcesses(t, jobB) != 1 {
		t.Fatalf("Job B did not stay live: wait returned %d, %v", event, err)
	}
	writeMarker(t, gateB)
	requireExit(t, processB)
}
