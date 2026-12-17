package launch

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/yumestk/shionari/internal/library"
)

var (
	errJobMissing           = errors.New("original Job name is not available")
	ErrRecoveryBlocked      = errors.New("暂时不能解除启动占位")
	ErrRecoveryConfirmation = errors.New("请先确认游戏及启动器均已退出。")
	ErrRecoveryRestart      = errors.New("初始进程身份缺失。请先重启 Windows，再确认游戏及启动器均已退出。")
)

const (
	ReleaseJobEmpty      = library.PlayJobEmpty
	ReleaseUserConfirmed = library.PlayUserConfirmed
)

func interrupted(detail string) observation { return observation{state: Interrupted, detail: detail} }

func recoveryKey(run library.Launch) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s:%s:%s:%d:%d:%d:%d:%d:%t:%d:%d:%q:%q:%q",
		run.WorkID, run.Token, run.Phase, run.Owner.PID, run.Owner.Created, run.Root.PID, run.Root.Created,
		run.Epoch, run.Stopped, run.Target.PID, run.Target.Created, run.Target.Image, run.Target.Scope, run.SessionID)))
}

// checkLaunch performs read-only OS observations. The caller holds s.mu.
// It can retain a query HANDLE for subsequent observation of the same Job.
func (s *Service) checkLaunch(run library.Launch) (observation, job) {
	if s.os == nil {
		return interrupted("请在 Windows 上重新检查启动占位。"), nil
	}
	if run.Phase == "starting" || run.Phase == "assigned" {
		switch s.os.liveness(run.Owner) {
		case alive:
			return observation{state: Starting}, nil
		case unknown:
			return interrupted("无法确认原启动者已经退出。请先关闭原 Shionari 实例，再重新检查。"), nil
		}
	}
	current := s.jobs[run.Token]
	var missing bool
	if current == nil {
		opened, err := s.os.open(run.Token)
		switch {
		case errors.Is(err, errJobMissing):
			missing = true
		case err != nil:
			return interrupted("无法可靠打开原 Job。请用原 Windows 账号重新检查。"), nil
		default:
			current = opened
			s.jobs[run.Token] = opened
		}
	}
	if current != nil {
		active, err := current.active(run.Root)
		if err != nil {
			return interrupted("无法可靠查询原 Job 或核对初始进程身份。请重新检查。"), nil
		}
		if active > 0 {
			if run.Phase == "running" {
				return observation{state: Running}, current
			}
			return interrupted("原 Job 仍有活动成员，初始进程可能还在挂起。请先退出游戏及启动器，必要时重启 Windows。"), nil
		}
	}
	if run.Root.PID == 0 {
		return observation{state: Interrupted, recoveryKey: recoveryKey(run), restart: true,
			detail: "初始进程身份未写入，可能有 Job 外的挂起进程。请先重启 Windows，再确认游戏与启动器已退出。"}, nil
	}
	known := run.Target.ProcessIdentity
	if known.PID == 0 && s.confirmedTarget != nil {
		target := s.confirmedTarget(run)
		if target.token == run.Token && target.role == gameRole {
			known = target.process
		}
	}
	if known.PID != 0 && known != run.Root {
		switch s.os.liveness(known) {
		case alive:
			return observation{state: Interrupted, missingJob: missing, detail: "已登记的计时目标仍在运行，暂时不能解除占位。"}, nil
		case unknown:
			return interrupted("无法确认计时目标是否已退出，暂时不能解除占位。"), nil
		}
	}
	switch s.os.liveness(run.Root) {
	case alive:
		return observation{state: Interrupted, missingJob: missing && run.Target.ProcessIdentity == run.Root, detail: "已知初始进程仍存活，暂时不能解除占位。请先退出游戏与启动器，必要时重启 Windows。"}, nil
	case unknown:
		return interrupted("无法确认已知初始进程的身份或是否已经退出。请在原 Windows 账号下重新检查。"), nil
	}
	if !missing {
		return observation{state: Idle}, nil
	}
	return observation{state: Interrupted, recoveryKey: recoveryKey(run),
		detail: "原 Job 已不可按名称打开。初始进程已不在，但仍可能有未被跟踪的后代。确认游戏及启动器已退出后，可人工解除占位。"}, nil
}

// Recover releases a reservation only after a fresh guarded check. It never launches
// or terminates a process. A user's confirmation is not evidence of a normal exit.
func (s *Service) Recover(ctx context.Context, workID, expected string, confirmed, restarted bool) (string, error) {
	if !confirmed {
		return "", ErrRecoveryConfirmation
	}
	s.life.RLock()
	defer s.life.RUnlock()
	if s.os == nil {
		return "", ErrUnsupported
	}
	if s.closing || s.sealed {
		return "", ErrClosing
	}

	s.mu.Lock()
	var token string
	var reason string
	err := s.lib.CheckAndReleaseLaunch(ctx, workID, func(run library.Launch) (library.PlaySettlement, error) {
		if expected == "" || expected != recoveryKey(run) {
			return library.PlaySettlement{}, library.ErrLaunchChanged
		}
		result, _ := s.checkLaunch(run)
		token = run.Token
		if result.state == Idle {
			reason = ReleaseJobEmpty
			return s.playEnd(run, reason, s.samplePlay(token)), nil
		}
		if result.recoveryKey == "" {
			if result.detail == "" {
				return library.PlaySettlement{}, fmt.Errorf("%w：原启动流程尚未结束，或原 Job 仍有活动成员。", ErrRecoveryBlocked)
			}
			return library.PlaySettlement{}, fmt.Errorf("%w：%s", ErrRecoveryBlocked, result.detail)
		}
		if result.restart && !restarted {
			return library.PlaySettlement{}, ErrRecoveryRestart
		}
		reason = ReleaseUserConfirmed
		return s.playEnd(run, reason, playSample{}), nil
	})
	if err == nil {
		s.closeJob(token)
		delete(s.timers, token)
	}
	s.mu.Unlock()
	s.changed()
	if err != nil {
		return "", err
	}
	return reason, nil
}
