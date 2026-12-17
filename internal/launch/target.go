package launch

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/yumestk/shionari/internal/library"
)

type playRole uint8

const (
	unconfirmedRole playRole = iota
	gameRole
	helperRole
	wholeJob
)

type playTarget struct {
	token   string
	role    playRole
	epoch   int64
	process library.ProcessIdentity
}

func (s *Service) checkPlay(run library.Launch) (observation, playTarget) {
	status, active := s.checkLaunch(run)
	if s.inspect != nil {
		return s.checkBinding(run, status, active)
	}
	if active == nil {
		return status, playTarget{}
	}
	if s.confirmedTarget == nil {
		return status, playTarget{token: run.Token, role: wholeJob}
	}
	target := s.confirmedTarget(run)
	if target.token != run.Token || target.role != gameRole || target.process.PID == 0 || target.process.Created <= 0 {
		return status, playTarget{}
	}
	if ok, err := active.member(target.process); err != nil || !ok {
		return status, playTarget{}
	}
	return status, target
}

type bindingProbe func(process library.ProcessIdentity, requireWindow bool) (library.PlayBinding, bool)

type entryJob struct {
	job
	path string
}

func (s *Service) bindEntry(ctx context.Context, run library.Launch) error {
	entry, ok := s.jobs[run.Token].(entryJob)
	if !ok {
		return nil
	}
	candidate, ok := s.inspect(run.Root, true)
	if !ok || candidate.ProcessIdentity != run.Root || candidate.Scope == "" || !strings.EqualFold(filepath.Clean(entry.path), filepath.Clean(candidate.Image)) {
		return nil
	}
	if count, err := entry.active(run.Root); err != nil || count != 1 {
		return nil
	}
	if member, err := entry.member(run.Root); err != nil || !member {
		return nil
	}
	return s.lib.BindPlayTarget(ctx, run, candidate)
}

func (s *Service) checkBinding(run library.Launch, status observation, active job) (observation, playTarget) {
	if run.Phase != "running" || active == nil && !status.missingJob {
		return status, playTarget{}
	}
	switch {
	case run.Stopped:
		status.detail = "本次启动已停止计时，仍保留启动占位。"
	case run.Target.PID == 0:
		status.detail = "尚未确认游戏进程，暂不计时。"
	default:
		status.detail = "无法确认原游戏进程仍在运行，已暂停计时。"
		if active != nil {
			if ok, err := active.member(run.Target.ProcessIdentity); err != nil || !ok {
				return status, playTarget{}
			}
		}
		current, ok := s.inspect(run.Target.ProcessIdentity, false)
		if ok && current == run.Target && current.Scope != "" && current.Image != "" && run.Epoch > 0 {
			status.state, status.detail = Running, ""
			return status, playTarget{token: run.Token, role: gameRole, process: current.ProcessIdentity, epoch: run.Epoch}
		}
	}
	return status, playTarget{}
}
