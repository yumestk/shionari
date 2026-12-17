package launch

import (
	"crypto/rand"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"golang.org/x/sys/windows"
)

type fixtureMarker struct {
	PID, Group, Parent, Depth int
	Arch, Directory, Image    string
}

func testToken() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

func fixture(t *testing.T, arch string, depth int) (string, string) {
	t.Helper()
	dir := os.Getenv("SHIONARI_FIXTURES")
	if dir == "" {
		dir = filepath.Dir(os.Args[0])
	}
	source := filepath.Join(dir, "launch-fixture-"+arch+".exe")
	data, err := os.ReadFile(source)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("build or unpack the Windows QA fixtures beside this test binary")
	}
	if err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(t.TempDir(), "作品 日本語")
	if err := os.Mkdir(workdir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workdir, "起動 ファイル.exe")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "fixture.json"), []byte(`{"Depth":`+strconv.Itoa(depth)+`,"Seconds":25}`), 0600); err != nil {
		t.Fatal(err)
	}
	return workdir, path
}

func waitUntil(t *testing.T, label string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(35 * time.Millisecond)
	}
	t.Fatal("timed out: " + label)
}

func waitMarker(t *testing.T, dir string, group, depth int) fixtureMarker {
	t.Helper()
	path := filepath.Join(dir, "started-"+strconv.Itoa(group)+"-"+strconv.Itoa(depth)+".json")
	var value fixtureMarker
	waitUntil(t, path, func() bool {
		data, err := os.ReadFile(path)
		return err == nil && json.Unmarshal(data, &value) == nil && value.PID > 0
	})
	return value
}

func release(t *testing.T, dir string, group int) {
	t.Helper()
	path := filepath.Join(dir, "release-"+strconv.Itoa(group))
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
}
func waitCount(t *testing.T, j job, identity library.ProcessIdentity, want uint32) {
	t.Helper()
	waitUntil(t, "Job active="+strconv.Itoa(int(want)), func() bool {
		got, err := j.active(identity)
		return err == nil && got == want
	})
}

func nativeStart(t *testing.T, path string) (job, library.ProcessIdentity) {
	t.Helper()
	platform := windowsPlatform{}
	var root library.ProcessIdentity
	j, _, err := platform.start(testToken(), path, nil, func(p library.ProcessIdentity) error { root = p; return nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.close)
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(filepath.Dir(path), "release-"+strconv.Itoa(int(root.PID))), nil, 0600)
	})
	return j, root
}

func TestNativeTreeAndIsolation(t *testing.T) {
	dir, path := fixture(t, "x64", 2)
	a, rootA := nativeStart(t, path)
	b, rootB := nativeStart(t, path)
	// An outside launch of the identical image gets no membership in either Job.
	outside := exec.Command(path)
	outside.Dir = dir
	if err := outside.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(dir, "release-"+strconv.Itoa(outside.Process.Pid)), nil, 0600)
		_ = outside.Wait()
	})
	leafA := waitMarker(t, dir, int(rootA.PID), 0)
	parentA := waitMarker(t, dir, int(rootA.PID), 1)
	if leafA.Parent != parentA.PID || parentA.Parent != int(rootA.PID) || !strings.EqualFold(leafA.Directory, dir) {
		t.Fatalf("wrong tree or directory: %+v %+v", leafA, parentA)
	}
	waitMarker(t, dir, int(rootB.PID), 0)
	outsideLeaf := waitMarker(t, dir, outside.Process.Pid, 0)
	outHandle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(outsideLeaf.PID))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(outHandle)
	waitUntil(t, "root launcher exits", func() bool { return (windowsPlatform{}).liveness(rootA) == gone })
	waitCount(t, a, rootA, 1)
	waitCount(t, b, rootB, 1)
	leafHandle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(leafA.PID))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := processIdentity(leafHandle, uint32(leafA.PID))
	windows.CloseHandle(leafHandle)
	if err != nil {
		t.Fatal(err)
	}
	if member, err := a.member(leaf); !member || err != nil {
		t.Fatal("launcher exit lost the child", err)
	}
	if member, err := b.member(leaf); member || err == nil {
		t.Fatal("another Job accepted the child", err)
	}
	stale := leaf
	stale.Created++
	if member, err := a.member(stale); member || err != nil {
		t.Fatal("same PID, different creation time", err)
	}
	release(t, dir, int(rootA.PID))
	waitCount(t, a, rootA, 0)
	if member, err := a.member(leaf); member || err != nil {
		t.Fatal("exited process still eligible", err)
	}
	waitCount(t, b, rootB, 1)
	release(t, dir, int(rootB.PID))
	waitCount(t, b, rootB, 0)
	release(t, dir, outside.Process.Pid)
	state, err := windows.WaitForSingleObject(outHandle, 5000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("outside fixture did not exit through its gate", state, err)
	}
}

func TestNativeX86(t *testing.T) {
	dir, path := fixture(t, "x86", 0)
	image, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	if image.Machine != pe.IMAGE_FILE_MACHINE_I386 {
		t.Fatal("fixture is not x86")
	}
	j, root := nativeStart(t, path)
	data := waitMarker(t, dir, int(root.PID), 0)
	if data.Arch != "386" || !strings.EqualFold(data.Directory, dir) {
		t.Fatalf("wrong fixture: %+v", data)
	}
	waitCount(t, j, root, 1)
	release(t, dir, int(root.PID))
	waitCount(t, j, root, 0)
}

func TestNativeFailureAndCleanup(t *testing.T) {
	dir, path := fixture(t, "x64", 0)
	p := windowsPlatform{}
	for _, tc := range []struct {
		name            string
		assignmentFails bool
	}{{"assignment", true}, {"identity commit", false}} {
		t.Run(tc.name, func(t *testing.T) {
			token := testToken()
			j, err := newJob(token)
			if err != nil {
				t.Fatal(err)
			}
			var observed windows.Handle
			_, clean, err := startSuspended(j, path, nil, func(library.ProcessIdentity) error {
				return errors.New("injected commit failure")
			}, func(job, child windows.Handle) error {
				self := windows.CurrentProcess()
				if err := windows.DuplicateHandle(self, child, self, &observed, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
					return err
				}
				if tc.assignmentFails {
					return windows.ERROR_ACCESS_DENIED
				}
				return windows.AssignProcessToJobObject(job, child)
			})
			if observed == 0 || err == nil || !clean {
				t.Fatalf("failed launch did not confirm cleanup: %t %v", clean, err)
			}
			state, waitErr := windows.WaitForSingleObject(observed, 0)
			windows.CloseHandle(observed)
			if waitErr != nil || state != windows.WAIT_OBJECT_0 {
				t.Fatalf("suspended process still live: %d %v", state, waitErr)
			}
			if open, err := p.open(token); err == nil {
				open.close()
				t.Fatal("Job handle leaked")
			}
			if marks, _ := filepath.Glob(filepath.Join(dir, "started-*.json")); len(marks) != 0 {
				t.Fatal("failed launch ran fixture", marks)
			}
		})
	}
	token := testToken()
	if _, clean, err := p.start(token, filepath.Join(dir, "missing.exe"), nil, func(library.ProcessIdentity) error { return nil }); err == nil || !clean {
		t.Fatal("missing executable not rejected")
	}
	if open, err := p.open(token); err == nil {
		open.close()
		t.Fatal("Job leaked after CreateProcess failure")
	}
}

func TestNativePIDIdentity(t *testing.T) {
	p := windowsPlatform{}
	self, err := p.identity()
	if err != nil {
		t.Fatal(err)
	}
	if p.liveness(self) != alive {
		t.Fatal("current process not verified")
	}
	reused := self
	reused.Created++
	if p.liveness(reused) != gone {
		t.Fatal("PID reuse was treated as the original identity")
	}
}

func TestNativeManagerHelper(t *testing.T) {
	args := flag.Args()
	if len(args) != 3 || args[0] != "phase4a-manager" {
		t.Skip("helper process only")
	}
	dir, path := args[1], args[2]
	platform := windowsPlatform{}
	var root library.ProcessIdentity
	j, _, err := platform.start(testToken(), path, nil, func(p library.ProcessIdentity) error { root = p; return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer j.close()
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manager.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	// Keep the game running on clean fixture-manager exit, just as the product does.
	limit := time.Now().Add(20 * time.Second)
	for time.Now().Before(limit) {
		if _, err := os.Stat(filepath.Join(dir, "close-manager")); err == nil {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatal("manager fixture timed out")
}

func TestNativeManagerExit(t *testing.T) {
	for _, mode := range []string{"normal", "crash"} {
		t.Run(mode, func(t *testing.T) {
			dir, path := fixture(t, "x64", 1)
			manager := exec.Command(os.Args[0], "-test.run=^TestNativeManagerHelper$", "--", "phase4a-manager", dir, path)
			if err := manager.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			defer func() {
				if !waited {
					_ = manager.Process.Kill()
					_ = manager.Wait()
				}
			}()
			var root library.ProcessIdentity
			waitUntil(t, "manager ready", func() bool {
				b, err := os.ReadFile(filepath.Join(dir, "manager.json"))
				return err == nil && json.Unmarshal(b, &root) == nil && root.PID > 0
			})
			child := waitMarker(t, dir, int(root.PID), 0)
			childHandle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(child.PID))
			if err != nil {
				t.Fatal(err)
			}
			defer windows.CloseHandle(childHandle)
			owned, err := processIdentity(childHandle, uint32(child.PID))
			if err != nil {
				t.Fatal(err)
			}
			defer release(t, dir, int(root.PID))
			if mode == "crash" {
				if err := manager.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(filepath.Join(dir, "close-manager"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			err = manager.Wait()
			waited = true
			if (err == nil) != (mode == "normal") {
				t.Fatal("manager unexpected exit", err)
			}
			if (windowsPlatform{}).liveness(owned) != alive {
				t.Fatal("owned child did not survive manager exit")
			}
			release(t, dir, int(root.PID))
			state, err := windows.WaitForSingleObject(childHandle, 5000)
			if err != nil || state != windows.WAIT_OBJECT_0 {
				t.Fatal("child did not exit by test gate", state, err)
			}
		})
	}
}

func TestNativeNamedReopen(t *testing.T) {
	dir, path := fixture(t, "x64", 0)
	p := windowsPlatform{}
	token := testToken()
	var root library.ProcessIdentity
	first, _, err := p.start(token, path, nil, func(id library.ProcessIdentity) error {
		root = id
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if first != nil {
			first.close()
		}
	}()
	defer release(t, dir, int(root.PID))
	waitMarker(t, dir, int(root.PID), 0)
	observer, err := p.open(token)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.close()
	first.close()
	first = nil
	waitCount(t, observer, root, 1)
	other, err := p.identity()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := observer.active(other); err == nil {
		t.Fatal("unrelated live process verified as the recorded root")
	}
	release(t, dir, int(root.PID))
	waitCount(t, observer, root, 0)
}
