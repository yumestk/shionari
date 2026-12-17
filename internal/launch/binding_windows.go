package launch

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/yumestk/shionari/internal/library"
	"golang.org/x/sys/windows"
)

func inspectProcess(want library.ProcessIdentity, requireWindow bool) (library.PlayBinding, bool) {
	h, state := openIdentity(want)
	if state != alive {
		return library.PlayBinding{}, false
	}
	defer windows.CloseHandle(h)
	if requireWindow && !hasGameWindow(want.PID) {
		return library.PlayBinding{}, false
	}
	scope := processScope(h, want.PID)
	if scope == "" {
		return library.PlayBinding{}, false
	}
	var image [32768]uint16
	size := uint32(len(image))
	if err := windows.QueryFullProcessImageName(h, 0, &image[0], &size); err != nil || size == 0 {
		return library.PlayBinding{}, false
	}
	wait, err := windows.WaitForSingleObject(h, 0)
	if err != nil || wait != uint32(windows.WAIT_TIMEOUT) {
		return library.PlayBinding{}, false
	}
	return library.PlayBinding{ProcessIdentity: want, Image: windows.UTF16ToString(image[:size]), Scope: scope}, true
}

type logonIdentity struct {
	user, logon string
	session     uint32
}

func readLogon(process windows.Handle, pid uint32) (logonIdentity, bool) {
	var session uint32
	if windows.ProcessIdToSessionId(pid, &session) != nil {
		return logonIdentity{}, false
	}
	var token windows.Token
	if windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token) != nil {
		return logonIdentity{}, false
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return logonIdentity{}, false
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return logonIdentity{}, false
	}
	for _, g := range groups.AllGroups() {
		if g.Attributes&windows.SE_GROUP_LOGON_ID == windows.SE_GROUP_LOGON_ID {
			id := logonIdentity{user.User.Sid.String(), g.Sid.String(), session}
			return id, id.user != "" && id.logon != ""
		}
	}
	return logonIdentity{}, false
}

func processScope(process windows.Handle, pid uint32) string {
	target, ok := readLogon(process, pid)
	if !ok {
		return ""
	}
	manager, ok := readLogon(windows.CurrentProcess(), windows.GetCurrentProcessId())
	if !ok || target != manager {
		return ""
	}
	var machine [256]uint16
	n := uint32(len(machine))
	if windows.GetComputerName(&machine[0], &n) != nil || n == 0 {
		return ""
	}
	// SYSTEM_BOOT_ENVIRONMENT_INFORMATION starts with the boot GUID.
	var boot struct {
		id       windows.GUID
		firmware uint32
		_        uint32
		flags    uint64
	}
	var size uint32
	err := windows.NtQuerySystemInformation(windows.SystemBootEnvironmentInformation, unsafe.Pointer(&boot), uint32(unsafe.Sizeof(boot)), &size)
	if err != nil || size < uint32(unsafe.Sizeof(boot.id)) || boot.id == (windows.GUID{}) {
		return ""
	}
	data := fmt.Appendf(nil, "%q:%s:%s:%s:%d", windows.UTF16ToString(machine[:n]), boot.id.String(), target.user, target.logon, target.session)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	getWindow     = user32.NewProc("GetWindow")
	getClientRect = user32.NewProc("GetClientRect")
	getLong       = user32.NewProc("GetWindowLongW")
	visitWindow   = sync.OnceValue(func() uintptr { return windows.NewCallback(checkWindow) })
)

type windowEvidence struct {
	pid        uint32
	candidates int
	blocked    bool
}

func hasGameWindow(pid uint32) bool {
	evidence := windowEvidence{pid: pid}
	err := windows.EnumWindows(visitWindow(), unsafe.Pointer(&evidence))
	return err == nil && !evidence.blocked && evidence.candidates == 1
}

func checkWindow(hwnd windows.HWND, data unsafe.Pointer) uintptr {
	e := (*windowEvidence)(data)
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid != e.pid || !windows.IsWindowVisible(hwnd) {
		return 1
	}
	var class [256]uint16
	if n, err := windows.GetClassName(hwnd, &class[0], int32(len(class))); err != nil || n == 0 {
		e.blocked = true
		return 1
	}
	name := strings.ToLower(windows.UTF16ToString(class[:]))
	if name == "#32770" || strings.Contains(name, "dialog") || name == "consolewindowclass" {
		e.blocked = true
		return 1
	}
	const (
		gwOwner             = 4
		gwlStyle            = ^uintptr(15)
		gwlExStyle          = ^uintptr(19)
		disabledOrMinimized = 0x08000000 | 0x20000000
		toolOrNoActivate    = 0x80 | 0x08000000
	)
	owner, _, _ := getWindow.Call(uintptr(hwnd), gwOwner)
	style, _, _ := getLong.Call(uintptr(hwnd), gwlStyle)
	ex, _, _ := getLong.Call(uintptr(hwnd), gwlExStyle)
	if owner != 0 || style == 0 || style&disabledOrMinimized != 0 || ex&toolOrNoActivate != 0 {
		return 1
	}
	var rect windows.Rect
	ok, _, _ := getClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rect)))
	if ok != 0 && rect.Right >= 480 && rect.Bottom >= 270 {
		e.candidates++
	}
	return 1
}
