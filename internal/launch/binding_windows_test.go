//go:build phase7qa

package launch

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNativeBindingEvidence(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	root, err := (windowsPlatform{}).identity()
	if err != nil {
		t.Fatal(err)
	}
	expected, ok := inspectProcess(root, false)
	if !ok || expected.Scope == "" || expected.Image == "" {
		t.Fatal("missing native identity, logon or boot evidence")
	}
	stale := root
	stale.Created++
	if _, ok := inspectProcess(stale, false); ok {
		t.Fatal("stale process identity accepted")
	}

	class := windows.StringToUTF16Ptr("STATIC")
	title := windows.StringToUTF16Ptr("Shionari QA")
	create := user32.NewProc("CreateWindowExW")
	destroy := user32.NewProc("DestroyWindow")
	show := user32.NewProc("ShowWindow")
	hwnd, _, code := create.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), 0x80000000, 0, 0, 640, 480, 0, 0, 0, 0)
	runtime.KeepAlive(class)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		t.Fatal(code)
	}
	defer destroy.Call(hwnd)
	if _, ok := inspectProcess(root, true); ok {
		t.Fatal("hidden window was sufficient")
	}
	show.Call(hwnd, 4)
	if got, ok := inspectProcess(root, true); !ok || got != expected {
		t.Fatal("visible candidate window not recognized")
	}
	show.Call(hwnd, 0)
	if got, ok := inspectProcess(root, false); !ok || got != expected {
		t.Fatal("window loss changed a verified binding")
	}
}
