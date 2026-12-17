//go:build windows && phase7qa

package desktop

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

type instance struct {
	mu      sync.Mutex
	request windows.Handle
	shown   windows.Handle
}

// Open runs before acquiring any library leases. A nil host without an
// error means the running instance acknowledged a visible window.
func Open(root string) (Host, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf(`Local\Shionari-Phase7-%x`, sha256.Sum256([]byte(user.User.Sid.String()+"\x00"+strings.ToUpper(filepath.Clean(root)))))
	inst, err := claim(key)
	if err != nil {
		w32.MessageBox(0, "无法确认原窗口已显示。请从托盘打开潮鳴り，或稍后重试。", "Shionari", w32.MB_ICONWARNING)
		return nil, err
	}
	if inst == nil {
		return nil, nil
	}
	return &host{instance: inst}, nil
}

func claim(key string) (*instance, error) {
	shown, err := windows.CreateEvent(nil, 1, 0, w32.MustStringToUTF16Ptr(key+"-shown"))
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	request, err := windows.CreateEvent(nil, 0, 0, w32.MustStringToUTF16Ptr(key+"-wake"))
	if err == nil {
		return &instance{request: request, shown: shown}, nil
	}
	defer windows.CloseHandle(shown)
	if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	defer windows.CloseHandle(request)
	if err := windows.ResetEvent(shown); err != nil {
		return nil, err
	}
	if err := windows.SetEvent(request); err != nil {
		return nil, err
	}
	status, err := windows.WaitForSingleObject(shown, 10000)
	if err != nil {
		return nil, err
	}
	if status != windows.WAIT_OBJECT_0 {
		return nil, errors.New("window activation timed out")
	}
	return nil, nil
}

func (i *instance) wakeRequested() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.request == 0 {
		return false
	}
	status, err := windows.WaitForSingleObject(i.request, 0)
	return err == nil && status == windows.WAIT_OBJECT_0
}

func (i *instance) confirmShown() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.shown != 0 {
		windows.SetEvent(i.shown)
	}
}

func (i *instance) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	windows.CloseHandle(i.request)
	windows.CloseHandle(i.shown)
	i.request, i.shown = 0, 0
}
