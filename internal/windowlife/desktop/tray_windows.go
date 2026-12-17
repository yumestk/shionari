//go:build windows && phase7qa

package desktop

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

const trayMessage = w32.WM_APP + 207

func trayIcon(hwnd uintptr, op uintptr) bool {
	if hwnd == 0 {
		return false
	}
	data := w32.NOTIFYICONDATA{HWnd: hwnd, UID: 1, UFlags: w32.NIF_ICON | w32.NIF_TIP | w32.NIF_MESSAGE, UCallbackMessage: trayMessage}
	data.CbSize = uint32(unsafe.Sizeof(data))
	if op != w32.NIM_DELETE {
		data.HIcon = w32.LoadIconWithResourceID(w32.GetModuleHandle(""), w32.IDI_APPLICATION)
		if data.HIcon == 0 {
			data.HIcon = w32.LoadIconWithResourceID(0, w32.IDI_APPLICATION)
		}
		if data.HIcon == 0 {
			return false
		}
		copy(data.SzTip[:], w32.MustStringToUTF16("潮鳴り · 单击显示窗口，右键退出"))
	}
	return w32.ShellNotifyIcon(op, &data)
}

func trayReachable(hwnd uintptr) bool {
	// Explorer may omit the rectangle for an icon in the overflow area.
	if bounds, err := w32.GetSystrayBounds(hwnd, 1); err == nil && bounds != nil {
		return true
	}
	return trayIcon(hwnd, w32.NIM_MODIFY)
}

func (h *host) intercept(hwnd uintptr, msg uint32, wp, lp uintptr) (uintptr, bool) {
	if msg == w32.WM_ENDSESSION {
		if wp == 0 {
			return 0, true
		}
		h.quitting.Store(true)
	}
	if msg != trayMessage || hwnd != h.tray.Load() || wp != 1 {
		return 0, false
	}
	switch lp {
	case w32.WM_LBUTTONUP, w32.WM_LBUTTONDBLCLK:
		h.wake()
	case w32.WM_RBUTTONUP:
		menu := w32.CreatePopupMenu()
		if menu == 0 {
			h.wake()
			break
		}
		defer w32.DestroyMenu(w32.HMENU(menu))
		x, y, ok := w32.GetCursorPos()
		if !ok || !menu.Append(w32.MF_STRING, 1, "显示窗口") || !menu.Append(w32.MF_STRING, 2, "退出并停止本库当前计时") {
			h.wake()
			break
		}
		w32.SetForegroundWindow(hwnd)
		choice := w32.TrackPopupMenuCommand(w32.HMENU(menu), w32.TPM_RIGHTBUTTON, int32(x), int32(y), hwnd, nil)
		w32.PostMessage(hwnd, w32.WM_NULL, 0, 0)
		switch choice {
		case 1:
			h.wake()
		case 2:
			h.RequestQuit()
		}
	}
	return 0, true
}

func (h *host) removeTray() {
	if hwnd := h.tray.Swap(0); hwnd != 0 {
		trayIcon(hwnd, w32.NIM_DELETE)
	}
}
