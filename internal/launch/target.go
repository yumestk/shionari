package launch

import "github.com/yumestk/shionari/internal/library"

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
	process library.ProcessIdentity
}

func (s *Service) checkPlay(run library.Launch) (observation, playTarget) {
	status, active := s.checkLaunch(run)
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
