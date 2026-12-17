package launch

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/yumestk/shionari/internal/exe"
	"github.com/yumestk/shionari/internal/library"
	"golang.org/x/sys/windows"
)

type windowsPlatform struct{}
type windowsJob windows.Handle

var (
	kernel32   = windows.NewLazySystemDLL("kernel32.dll")
	createJobW = kernel32.NewProc("CreateJobObjectW")
	openJobW   = kernel32.NewProc("OpenJobObjectW")
	isInJob    = kernel32.NewProc("IsProcessInJob")
)

const jobObjectQuery = 0x0004

// JOBOBJECT_BASIC_ACCOUNTING_INFORMATION from winnt.h.
type jobAccounting struct {
	totalUserTime, totalKernelTime       int64
	periodUserTime, periodKernelTime     int64
	pageFaults, totalProcesses           uint32
	activeProcesses, terminatedProcesses uint32
}

func nativePlatform() platform { return windowsPlatform{} }

func jobName(token string) *uint16 {
	return windows.StringToUTF16Ptr(`Global\Shionari-Launch-` + token)
}

func newJob(token string) (windowsJob, error) {
	name := jobName(token)
	handle, _, code := createJobW.Call(0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if handle == 0 {
		return 0, code
	}
	if errors.Is(code, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(windows.Handle(handle))
		return 0, errors.New("launch Job name already exists")
	}
	return windowsJob(handle), nil
}

func (windowsPlatform) open(token string) (job, error) {
	name := jobName(token)
	handle, _, code := openJobW.Call(jobObjectQuery, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if handle == 0 {
		if errors.Is(code, windows.ERROR_FILE_NOT_FOUND) {
			return nil, errJobMissing
		}
		return nil, code
	}
	return windowsJob(handle), nil
}

func (windowsPlatform) identity() (library.ProcessIdentity, error) {
	return processIdentity(windows.CurrentProcess(), windows.GetCurrentProcessId())
}

func processIdentity(handle windows.Handle, pid uint32) (library.ProcessIdentity, error) {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return library.ProcessIdentity{}, err
	}
	return library.ProcessIdentity{PID: pid, Created: int64(creation.HighDateTime)<<32 | int64(creation.LowDateTime)}, nil
}

// A matching handle is returned only for this exact live Windows process.
func openIdentity(want library.ProcessIdentity) (windows.Handle, identityState) {
	if want.PID == 0 {
		return 0, unknown
	}
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, want.PID)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0, gone
	}
	if err != nil {
		return 0, unknown
	}
	found, err := processIdentity(p, want.PID)
	if err == nil && found != want {
		windows.CloseHandle(p)
		return 0, gone
	}
	if err == nil {
		state, err := windows.WaitForSingleObject(p, 0)
		if err == nil && state == uint32(windows.WAIT_TIMEOUT) {
			return p, alive
		}
		if err == nil && state == windows.WAIT_OBJECT_0 {
			windows.CloseHandle(p)
			return 0, gone
		}
	}
	windows.CloseHandle(p)
	return 0, unknown
}

func (windowsPlatform) liveness(identity library.ProcessIdentity) identityState {
	handle, state := openIdentity(identity)
	if handle != 0 {
		windows.CloseHandle(handle)
	}
	return state
}

func (j windowsJob) member(want library.ProcessIdentity) (bool, error) {
	handle, state := openIdentity(want)
	switch state {
	case gone:
		return false, nil
	case unknown:
		return false, errors.New("cannot verify process identity")
	}
	defer windows.CloseHandle(handle)
	var member int32
	ok, _, code := isInJob.Call(uintptr(handle), uintptr(j), uintptr(unsafe.Pointer(&member)))
	if ok == 0 {
		return false, code
	}
	if member == 0 {
		return false, errors.New("process is not in the recorded Job")
	}
	return true, nil
}

func (j windowsJob) active(root library.ProcessIdentity) (uint32, error) {
	if root.PID != 0 {
		if _, err := j.member(root); err != nil {
			return 0, err
		}
	}
	var info jobAccounting
	err := windows.QueryInformationJobObject(windows.Handle(j), windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
	return info.activeProcesses, err
}

func (j windowsJob) close() { windows.CloseHandle(windows.Handle(j)) }

func (windowsPlatform) validate(path string) error {
	_, err := exe.Inspect(path, "windows")
	return err
}

func (windowsPlatform) start(token, path string, args []string, prepare func(library.ProcessIdentity) error) (job, bool, error) {
	j, err := newJob(token)
	if err != nil {
		return nil, true, fmt.Errorf("创建 Job 失败：%w", err)
	}
	return startSuspended(j, path, args, prepare, windows.AssignProcessToJobObject)
}

func startSuspended(j windowsJob, path string, args []string, prepare func(library.ProcessIdentity) error,
	assign func(windows.Handle, windows.Handle) error) (job, bool, error) {
	var keepJob bool
	defer func() {
		if !keepJob {
			j.close()
		}
	}()
	image, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, true, err
	}
	command, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args...)))
	if err != nil {
		return nil, true, err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return nil, true, err
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var child windows.ProcessInformation
	if err := windows.CreateProcess(image, command, nil, nil, false, windows.CREATE_SUSPENDED,
		nil, dir, &startup, &child); err != nil {
		return nil, true, fmt.Errorf("Windows 无法创建游戏进程：%w", err)
	}
	defer windows.CloseHandle(child.Process)
	defer windows.CloseHandle(child.Thread)

	fail := func(cause error) (job, bool, error) {
		// No handle lookup by PID and no Job-wide termination in production.
		terminate := windows.TerminateProcess(child.Process, 1)
		event, err := windows.WaitForSingleObject(child.Process, 5000)
		if err == nil && event == windows.WAIT_OBJECT_0 {
			return nil, true, cause
		}
		return nil, false, errors.Join(cause, errors.New("无法确认挂起进程已终止"), terminate, err)
	}
	root, err := processIdentity(child.Process, child.ProcessId)
	if err != nil {
		return fail(fmt.Errorf("读取进程身份失败：%w", err))
	}
	if err := assign(windows.Handle(j), child.Process); err != nil {
		return fail(fmt.Errorf("游戏不能加入跟踪 Job：%w", err))
	}
	if err := prepare(root); err != nil {
		return fail(fmt.Errorf("写入启动身份失败：%w", err))
	}
	previous, err := windows.ResumeThread(child.Thread)
	if err != nil {
		return fail(fmt.Errorf("恢复游戏线程失败：%w", err))
	}
	if previous == 0 {
		return nil, false, errors.New("初始线程的挂起状态已由外部改变")
	}
	if previous != 1 {
		return fail(errors.New("游戏线程仍处于挂起状态"))
	}
	keepJob = true
	return j, true, nil
}
