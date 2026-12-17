package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	destroyWindow    = user32.NewProc("DestroyWindow")
	peekMessage      = user32.NewProc("PeekMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
)

func createWindow() (uintptr, error) {
	const wsOverlappedWindow = 0x00cf0000
	const swShowNoActivate = 4
	class := syscall.StringToUTF16Ptr("STATIC")
	title := syscall.StringToUTF16Ptr("Shionari QA · Direct entry")
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0,
		uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow, 64, 64, 800, 600, 0, 0, 0, 0)
	runtime.KeepAlive(class)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		return 0, fmt.Errorf("create fixture window: %w", err)
	}
	user32.NewProc("ShowWindow").Call(hwnd, swShowNoActivate)
	return hwnd, nil
}

func pollWindow() {
	const pmRemove = 1
	// Win32 MSG. Keep the owning thread responsive for the whole checkpoint.
	var msg struct {
		hwnd           uintptr
		message        uint32
		wParam, lParam uintptr
		time           uint32
		x, y           int32
		private        uint32
	}
	for {
		ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
		if ok == 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
