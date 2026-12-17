//go:build windows && phase7qa

package desktop

import (
	"context"
	"errors"
	"log"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"github.com/yumestk/shionari/internal/launch"
	"github.com/yumestk/shionari/internal/windowlife"
)

type host struct {
	*instance
	*loop
	app      *application.App
	window   *application.WebviewWindow
	runner   *launch.Service
	armed    func() bool
	ready    atomic.Bool
	tray     atomic.Uintptr
	quitting atomic.Bool
}

func (h *host) Configure(options *application.Options) {
	options.Windows.WndProcInterceptor = h.intercept
	options.Windows.DisableQuitOnLastWindowClosed = true
	options.ShouldQuit = h.quitting.Load
}

func (h *host) Start(app *application.App, w *application.WebviewWindow, runner *launch.Service, armed func() bool) {
	h.app, h.window, h.runner, h.armed = app, w, runner, armed
	h.loop = newLoop(windowlife.New(h, h), h.report)
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !h.quitting.Load() {
			e.Cancel()
			h.post(h.controller.RequestClose)
		}
	})
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		if h.ready.CompareAndSwap(false, true) {
			go h.watch()
		}
	})
}

func (h *host) watch() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-h.app.Context().Done():
			return
		case <-tick.C:
			h.sync(h.check)
		}
	}
}

func (h *host) check() {
	if h.quitting.Load() {
		return
	}
	if h.instance.wakeRequested() {
		h.controller.Wake()
		if h.window.IsVisible() && !h.window.IsMinimised() {
			h.instance.confirmShown()
		}
		return
	}
	hwnd := h.tray.Load()
	if hwnd == 0 {
		return
	}
	if !trayReachable(hwnd) {
		h.controller.Wake()
		h.report(errTray)
		return
	}
	if err := h.controller.CheckHidden(); err != nil {
		h.report(err)
	}
}

func (h *host) wake() {
	h.post(func() error {
		h.controller.Wake()
		return nil
	})
}

func (h *host) RequestQuit()                                 { h.post(h.controller.RequestQuit) }
func (h *host) SetMaintenance(m windowlife.Maintenance) bool { return h.maintenance(m) }

func (h *host) HasTasks() (bool, error) {
	if h.runner == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(h.app.Context(), 5*time.Second)
	defer cancel()
	tasks, err := h.runner.HasTasks(ctx)
	if err != nil {
		log.Printf("query launch tasks: %v", err)
		return false, errors.New("无法确认游戏运行状态，请稍后重试关闭。")
	}
	return tasks, nil
}

func (h *host) StopAndQuit() error {
	if h.runner == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(h.app.Context(), 15*time.Second)
	defer cancel()
	if err := h.runner.StopAndQuit(ctx); err != nil {
		log.Printf("stop library timing: %v", err)
		return errors.New("无法确认已停止计时。请在设置中重试退出。")
	}
	return nil
}

var (
	errTray  = errors.New("无法确认托盘图标可用。窗口已保留，请重试关闭。")
	errFlush = errors.New("无法确认外观已保存，请重试。")
)

func (h *host) FlushAppearance(id windowlife.Ticket) error {
	if !h.armed() {
		h.post(func() error { return h.controller.Finish(id, nil) })
		return nil
	}
	if h.window.EmitEvent("window:flush", strconv.FormatUint(uint64(id), 10)) {
		return errFlush
	}
	time.AfterFunc(10*time.Second, func() { h.finish(id, errFlush) })
	return nil
}

func (h *host) Finish(ticket string, saved bool) {
	id, err := strconv.ParseUint(ticket, 10, 64)
	if err != nil || id == 0 {
		return
	}
	if !saved {
		err = errFlush
	}
	h.finish(windowlife.Ticket(id), err)
}

func (h *host) SkipSave(ticket string) {
	if id, err := strconv.ParseUint(ticket, 10, 64); err == nil && id != 0 {
		h.post(func() error { return h.controller.SkipSave(windowlife.Ticket(id)) })
	}
}

func (h *host) HideToTray() error {
	if !h.ready.Load() {
		return errTray
	}
	hwnd := application.InvokeSyncWithResult(func() uintptr { return uintptr(h.window.NativeWindow()) })
	h.tray.Store(hwnd)
	if !trayIcon(hwnd, w32.NIM_ADD) || !trayReachable(hwnd) {
		return errTray
	}
	h.window.Hide()
	if h.window.IsVisible() {
		return errors.New("无法隐藏窗口，请重试。")
	}
	return nil
}

func (h *host) Show() {
	h.window.Show()
	h.window.UnMinimise()
	h.window.Focus()
	if h.window.IsVisible() && !h.window.IsMinimised() {
		h.removeTray()
	}
}

func (h *host) Close() {
	h.quitting.Store(true)
	h.removeTray()
	h.instance.Close()
}

func (h *host) Quit() {
	h.quitting.Store(true)
	h.removeTray()
	go h.app.Quit()
}

func (h *host) report(err error) {
	message := err.Error()
	if errors.Is(err, windowlife.ErrMaintenance) {
		message = "正在备份或恢复，请稍后重试。"
	}
	h.window.EmitEvent("window:error", message)
}
