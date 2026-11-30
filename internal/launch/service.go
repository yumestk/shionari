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
	WorkID       string `json:"workId"`
	State        string `json:"state"`
	Installation string `json:"installation"`
	Detail       string `json:"detail"`
}

type identityState uint8

const (
	unknown identityState = iota
	gone
	alive
)

type job interface {
	active(library.ProcessIdentity) (uint32, error)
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
	life    sync.RWMutex
	closing bool
	mu      sync.Mutex
	jobs    map[string]job
	view    map[string]observation
}

type observation struct{ state, detail string }

func New(lib *library.Library, notify func()) *Service {
	return newService(lib, nativePlatform(), notify)
}

func newService(lib *library.Library, os platform, notify func()) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{lib: lib, os: os, notify: notify, cancel: cancel, done: make(chan struct{}), jobs: make(map[string]job)}
	go s.watch(ctx)
	return s
}

func (s *Service) Close() {
	s.cancel()
	<-s.done
	s.life.Lock()
	defer s.life.Unlock()
	s.closing = true
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, job := range s.jobs {
		job.close()
		delete(s.jobs, token)
	}
}

func (s *Service) Start(ctx context.Context, workID string) error {
	s.life.RLock()
	defer s.life.RUnlock()
	if s.os == nil {
		return ErrUnsupported
	}
	if s.closing {
		return ErrClosing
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
	if s.closing {
		return nil, ErrClosing
	}
	view, err := s.refresh(ctx)
	if err != nil {
		return nil, err
	}
	works, err := s.lib.List(ctx)
	if err != nil {
		return nil, err
	}
	statuses := make([]Status, 0, len(works))
	for _, work := range works {
		status := Status{WorkID: work.ID, State: Idle, Installation: "unconfigured"}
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
	changed := !maps.Equal(s.view, next)
	s.view = next
	s.mu.Unlock()
	if changed {
		s.changed()
	}
	return next, nil
}

func (s *Service) observe(ctx context.Context, run library.Launch) observation {
	interrupted := observation{Interrupted, "无法确认完整进程归属。为避免重复启动，已保留启动占位。"}
	if s.os == nil || (run.Phase == "blocked" && run.Root.PID == 0) {
		return interrupted
	}
	if run.Phase == "starting" || run.Phase == "assigned" {
		if s.os.liveness(run.Owner) == alive {
			return observation{state: Starting}
		}
		if run.Phase == "starting" {
			return interrupted
		}
	}
	current := s.jobs[run.Token]
	if current == nil {
		opened, err := s.os.open(run.Token)
		if err != nil {
			if s.os.liveness(run.Root) == alive {
				interrupted.detail = "已确认初始进程仍存活，但无法重新观察原 Job。已阻止重复启动。"
			}
			return interrupted
		}
		current = opened
		s.jobs[run.Token] = opened
	}
	active, err := current.active(run.Root)
	if err != nil {
		return interrupted
	}
	if active == 0 {
		if err := s.lib.ReleaseLaunch(ctx, run.Token); err != nil {
			return interrupted
		}
		current.close()
		delete(s.jobs, run.Token)
		return observation{state: Idle}
	}
	if run.Phase != "running" {
		return interrupted
	}
	return observation{state: Running}
}

func IsInvalidPath(err error) bool { return errors.Is(err, errInvalidPath) }
