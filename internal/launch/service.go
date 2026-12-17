package launch

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"sync"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

const (
	Idle        = "idle"
	Starting    = "starting"
	Running     = "running"
	Interrupted = "interrupted"
)

var (
	ErrUnsupported = errors.New("当前平台不支持启动 Windows 游戏。")
	ErrClosing     = errors.New("Shionari 正在退出。")
	errInvalidPath = errors.New("启动路径失效")
)

type Status struct {
	WorkID                  string `json:"workId"`
	State                   string `json:"state"`
	Installation            string `json:"installation"`
	Detail                  string `json:"detail"`
	RecoveryKey             string `json:"recoveryKey"`
	RecoveryRequiresRestart bool   `json:"recoveryRequiresRestart"`
	LastPlayedAtUtcMs       *int64 `json:"lastPlayedAtUtcMs"`
	PlayClockUnavailable    bool   `json:"playClockUnavailable"`
}

type identityState uint8

const (
	unknown identityState = iota
	gone
	alive
)

type job interface {
	active(library.ProcessIdentity) (uint32, error)
	member(library.ProcessIdentity) (bool, error)
	close()
}

type platform interface {
	identity() (library.ProcessIdentity, error)
	liveness(library.ProcessIdentity) identityState
	validate(string) error
	start(string, string, []string, func(library.ProcessIdentity) error) (job, bool, error)
	open(string) (job, error)
}

type Service struct {
	lib    *library.Library
	os     platform
	notify func()
	cancel context.CancelFunc
	done   chan struct{}

	// Close waits for already accepted launches. They do not inherit IPC cancellation.
	life            sync.RWMutex
	closing, sealed bool
	stopRequest     library.StopRequest
	mu              sync.Mutex
	jobs            map[string]job
	view            map[string]observation
	clock           playClock
	latestClock     map[string]clockHistory
	inspect         bindingProbe
	confirmedTarget func(library.Launch) playTarget
	timers          map[string]*playTimer
}

type observation struct {
	state, detail        string
	recoveryKey          string
	restart, missingJob  bool
	playClockUnavailable bool
}

func New(lib *library.Library, notify func()) *Service {
	os := nativePlatform()
	if os == nil {
		return newService(lib, nil, notify)
	}
	if storage.Phase7 {
		return startService(lib, os, notify, nativePlayClock, inspectProcess)
	}
	return newServiceWithClock(lib, os, notify, nativePlayClock)
}

func newService(lib *library.Library, os platform, notify func()) *Service {
	return newServiceWithClock(lib, os, notify, nil)
}

func newServiceWithClock(lib *library.Library, os platform, notify func(), clock playClock) *Service {
	return startService(lib, os, notify, clock, nil)
}

func startService(lib *library.Library, os platform, notify func(), clock playClock, inspect bindingProbe) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{lib: lib, os: os, inspect: inspect, notify: notify, cancel: cancel, done: make(chan struct{}),
		jobs: make(map[string]job), clock: clock, latestClock: make(map[string]clockHistory), timers: make(map[string]*playTimer)}
	go s.watch(ctx)
	return s
}

func (s *Service) Close() {
	s.cancel()
	<-s.done
	s.life.Lock()
	defer s.life.Unlock()
	if s.closing {
		return
	}
	s.closing = true
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	logPlayError(s.closePlay(ctx))
	for token, job := range s.jobs {
		job.close()
		delete(s.jobs, token)
	}
}

func (s *Service) HasTasks(ctx context.Context) (bool, error) {
	s.life.Lock()
	defer s.life.Unlock()
	if s.closing || s.sealed {
		return false, nil
	}
	runs, err := s.lib.Launches(ctx)
	if err != nil || len(runs) > 0 {
		return len(runs) > 0, err
	}
	s.sealed = true
	s.cancel()
	return false, nil
}

func (s *Service) StopAndQuit(ctx context.Context) error {
	s.life.Lock()
	defer s.life.Unlock()
	if s.sealed {
		return nil
	}
	if s.closing {
		return ErrClosing
	}
	if err := s.lib.StopAllPlay(ctx, &s.stopRequest); err != nil {
		return err
	}
	s.sealed = true
	s.cancel()
	return nil
}

func (s *Service) Start(ctx context.Context, workID string) error {
	s.life.RLock()
	defer s.life.RUnlock()
	if s.closing || s.sealed {
		return ErrClosing
	}
	if s.os == nil {
		return ErrUnsupported
	}
	owner, err := s.os.identity()
	if err != nil {
		return err
	}
	run, path, err := s.lib.ReserveLaunch(ctx, workID, owner)
	if err != nil {
		return err
	}
	s.changed()

	// A caller disappearing after acceptance cannot leave the reservation half-written.
	ctx = context.WithoutCancel(ctx)
	clear := func(cause error, proven bool) error {
		var cleanup error
		if proven {
			cleanup = s.lib.ReleaseLaunch(ctx, run.Token)
		} else {
			cleanup = s.lib.BlockLaunch(ctx, run.Token)
		}
		s.changed()
		return errors.Join(cause, cleanup)
	}
	if err := s.os.validate(path); err != nil {
		return clear(fmt.Errorf("%w：%v", errInvalidPath, err), true)
	}
	handle, cleanFailure, err := s.os.start(run.Token, path, nil, func(root library.ProcessIdentity) error {
		return s.lib.PrepareLaunch(ctx, run.Token, root)
	})
	if err != nil {
		return clear(err, cleanFailure)
	}

	s.mu.Lock()
	if s.inspect != nil {
		handle = entryJob{job: handle, path: path}
	}
	s.jobs[run.Token] = handle
	err = s.lib.ActivateLaunch(ctx, run.Token)
	if err != nil {
		err = errors.Join(err, s.lib.BlockLaunch(ctx, run.Token))
	}
	s.mu.Unlock()
	s.changed()
	if err != nil {
		return fmt.Errorf("游戏已收到启动请求，无法确认跟踪状态。%w", err)
	}
	return nil
}

func (s *Service) Statuses(ctx context.Context) ([]Status, error) {
	s.life.RLock()
	defer s.life.RUnlock()
	if s.closing || s.sealed {
		return nil, ErrClosing
	}
	view, err := s.refresh(ctx)
	if err != nil {
		return nil, err
	}
	works, err := s.lib.ListLaunchWorks(ctx)
	if err != nil {
		return nil, err
	}
	statuses := make([]Status, 0, len(works))
	for _, work := range works {
		status := Status{WorkID: work.ID, State: Idle, Installation: "unconfigured", LastPlayedAtUtcMs: work.LastPlayedAtUtcMs}
		if s.os == nil {
			status.Installation = "unsupported"
		} else if work.LaunchPath != nil {
			status.Installation = "ready"
			if err := s.os.validate(*work.LaunchPath); err != nil {
				status.Installation, status.Detail = "invalid", err.Error()
			}
		}
		if observed, ok := view[work.ID]; ok {
			status.State, status.Detail = observed.state, observed.detail
			status.PlayClockUnavailable = observed.playClockUnavailable
			status.RecoveryKey, status.RecoveryRequiresRestart = observed.recoveryKey, observed.restart
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

func (s *Service) watch(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.refresh(ctx); err != nil && ctx.Err() == nil {
				log.Printf("observe launches: %v", err)
			}
		}
	}
}

func (s *Service) changed() {
	if s.notify != nil {
		s.notify()
	}
}

func (s *Service) refresh(ctx context.Context) (map[string]observation, error) {
	s.mu.Lock()
	runs, err := s.lib.Launches(ctx)
	if err != nil {
		for _, timer := range s.timers {
			timer.last.valid = false
		}
		s.mu.Unlock()
		return nil, err
	}
	next := make(map[string]observation, len(runs))
	seen := make(map[string]bool, len(runs))
	for _, run := range runs {
		seen[run.Token] = true
		if status := s.observe(ctx, run); status.state != Idle {
			next[run.WorkID] = status
		}
	}
	for token, job := range s.jobs {
		if !seen[token] {
			job.close()
			delete(s.jobs, token)
		}
	}
	for token := range s.timers {
		if !seen[token] {
			// A release in another instance atomically settled this token.
			delete(s.timers, token)
		}
	}
	for token := range s.latestClock {
		if !seen[token] {
			delete(s.latestClock, token)
		}
	}
	changed := !maps.Equal(s.view, next)
	s.view = next
	s.mu.Unlock()
	if changed {
		s.changed()
	}
	return next, nil
}

func (s *Service) observe(ctx context.Context, run library.Launch) observation {
	result, target, now := s.sampleTarget(run)
	if s.inspect != nil && result.state == Running && !run.Stopped && run.Target.PID == 0 {
		if err := s.bindEntry(ctx, run); err != nil {
			logPlayError(err)
			result.detail = "暂时无法保存计时目标，已暂停计时。"
		}
	}
	if s.inspect != nil && target.token != "" && (!now.valid || now.uptime.Milliseconds() < run.FloorMS) {
		result.detail = "无法核验当前时钟，已暂停计时。"
		if now.valid {
			target = playTarget{}
		}
	}
	result.playClockUnavailable = result.state == Running && s.clock != nil && !now.valid
	if result.state != Idle {
		if run.Phase == "running" || s.timers[run.Token] != nil {
			logPlayError(s.observePlay(ctx, run, target, now))
		}
		return result
	}
	if err := s.lib.ReleaseObservedLaunch(ctx, run, s.playEnd(run, library.PlayJobEmpty, now)); err != nil {
		if errors.Is(err, library.ErrLaunchChanged) {
			return interrupted("启动占位已经变化。请重新检查。")
		}
		return interrupted("已观测到 Job 没有活动成员，但暂时无法保存结果。请重新检查。")
	}
	s.closeJob(run.Token)
	delete(s.timers, run.Token)
	return result
}

func (s *Service) closeJob(token string) {
	delete(s.latestClock, token)
	if handle := s.jobs[token]; handle != nil {
		handle.close()
		delete(s.jobs, token)
	}
}

func IsInvalidPath(err error) bool { return errors.Is(err, errInvalidPath) }
