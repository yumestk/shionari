package launch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

const (
	playCheckpointEvery = 5 * time.Second
	playMaximumGap      = 2 * time.Second
	playSleepTolerance  = 5 * time.Millisecond
	playWallTolerance   = 150 * time.Millisecond
)

type playSample struct {
	utc           int64
	uptime, awake time.Duration
	valid, stale  bool
}

type playClock func() playSample

type clockHistory struct {
	last, suspect playSample
}

type playTimer struct {
	owner           library.PlayOwner
	target          playTarget
	claimed, broken bool
	last            playSample
	start, sequence int64
	revision        int64
	elapsed, saved  time.Duration
	lastWrite       time.Duration
}

func (timer *playTimer) checkpoint() *library.PlayCheckpoint {
	if !timer.claimed || timer.broken || timer.elapsed.Milliseconds() <= timer.saved.Milliseconds() {
		return nil
	}
	// A fractional tail can round the credited length up to the next
	// millisecond while the absolute uptime remains in the last saved one.
	if storage.Phase7 && timer.last.uptime.Milliseconds() <= timer.lastWrite.Milliseconds() {
		return nil
	}
	return &library.PlayCheckpoint{
		PlayOwner: timer.owner, Revision: timer.revision, Sequence: timer.sequence,
		Start: timer.start, Credited: timer.elapsed.Milliseconds(), Confirmed: timer.last.utc,
		UptimeMS: timer.last.uptime.Milliseconds(),
	}
}

func uninterruptedPlay(previous, current playSample) bool {
	if !previous.valid || !current.valid {
		return false
	}
	elapsed := current.uptime - previous.uptime
	awake := current.awake - previous.awake
	wall := time.Duration(current.utc-previous.utc) * time.Millisecond
	return elapsed > 0 && elapsed <= playMaximumGap && awake > 0 &&
		within(elapsed-awake, playSleepTolerance) && wall >= 0 && within(wall-elapsed, playWallTolerance)
}

func within(delta, tolerance time.Duration) bool { return delta >= -tolerance && delta <= tolerance }

func (timer *playTimer) beginSpan(sample playSample) {
	timer.sequence++
	timer.last = sample
	timer.start = sample.utc
	timer.elapsed, timer.saved = 0, 0
	timer.lastWrite = sample.uptime
}

func (s *Service) savePlay(ctx context.Context, timer *playTimer) error {
	point := timer.checkpoint()
	if point == nil {
		return nil
	}
	if err := s.lib.CheckpointPlay(ctx, *point); err != nil {
		// A failed acknowledgement might have committed the same absolute
		// value. Reconcile by closing the old session without replay.
		timer.broken = true
		return err
	}
	timer.saved, timer.lastWrite = timer.elapsed, timer.last.uptime
	timer.revision++
	return nil
}

func (s *Service) advancePlay(ctx context.Context, timer *playTimer, now playSample) error {
	if now.uptime <= timer.last.uptime || now.awake <= timer.last.awake {
		return nil
	}
	if !uninterruptedPlay(timer.last, now) {
		if err := s.savePlay(ctx, timer); err != nil {
			return err
		}
		timer.beginSpan(now)
		return nil
	}
	timer.elapsed += now.awake - timer.last.awake
	timer.last = now
	if now.uptime-timer.lastWrite >= playCheckpointEvery {
		return s.savePlay(ctx, timer)
	}
	return nil
}

// observePlay runs under the same lock as Job observation, without a new poller.
func (s *Service) observePlay(ctx context.Context, run library.Launch, target playTarget, now playSample) error {
	if s.clock == nil {
		return nil
	}
	timer := s.timers[run.Token]
	if now.stale && timer != nil && timer.target == target {
		return nil
	}
	if timer != nil && (timer.broken || timer.target != target || !now.valid || now.utc < timer.last.utc) {
		point := timer.checkpoint()
		if err := s.lib.CloseOwnedPlay(ctx, timer.owner, library.PlayInterrupted, nil, point); err != nil {
			timer.broken = true
			return err
		}
		if point != nil && run.Epoch > 0 && run.Epoch == timer.owner.Epoch {
			run.FloorMS = point.UptimeMS
		}
		delete(s.timers, run.Token)
		timer = nil
	}
	if target.token == "" || !now.valid {
		_, err := s.lib.SyncPlay(ctx, run, library.PlayOwner{}, nil, s.ownerGone)
		return err
	}
	if timer == nil {
		owner, err := s.os.identity()
		if err != nil {
			return err
		}
		var id [16]byte
		rand.Read(id[:])
		timer = &playTimer{
			target: target,
			owner:  library.PlayOwner{ID: hex.EncodeToString(id[:]), Token: run.Token, Epoch: run.Epoch, ProcessIdentity: owner},
		}
		s.timers[run.Token] = timer
	}
	if !timer.claimed {
		var fresh playSample
		ok, err := s.lib.SyncPlay(ctx, run, timer.owner, func() (int64, bool) {
			// The old owner's final checkpoint may have happened after our
			// first observation. Take a new baseline under the write lock.
			_, current, sample := s.sampleTarget(run)
			if current != target {
				return 0, false
			}
			fresh = sample
			return fresh.utc, fresh.valid && fresh.uptime.Milliseconds() >= run.FloorMS
		}, s.ownerGone)
		if err == nil && ok {
			timer.claimed = true
			timer.beginSpan(fresh)
		}
		return err
	}
	return s.advancePlay(ctx, timer, now)
}

func (s *Service) ownerGone(owner library.ProcessIdentity) bool { return s.os.liveness(owner) == gone }

func (timer *playTimer) canEndAt(now playSample) bool {
	return timer.claimed && !timer.broken && now.valid && now.utc >= timer.last.utc
}

func (s *Service) playEnd(run library.Launch, reason string, now playSample) library.PlaySettlement {
	end := library.PlaySettlement{Reason: reason}
	if reason == library.PlayJobEmpty {
		if s.os != nil {
			end.OwnerGone = s.ownerGone
		}
		// Another instance may have stopped or replaced our session before
		// the Job emptied. Only its current writer may supply an extra tail.
		timer := s.timers[run.Token]
		if timer != nil && (!storage.Phase7 || !run.Stopped && timer.owner.ID == run.SessionID && timer.owner.Epoch == run.Epoch) {
			if timer.canEndAt(now) {
				end.At = &now.utc
			}
			end.Point = timer.checkpoint()
		}
	}
	return end
}

func (s *Service) sampleTarget(run library.Launch) (observation, playTarget, playSample) {
	status, target := s.checkPlay(run)
	now := s.samplePlay(run.Token)
	if target.token != "" && target.role == gameRole {
		after, current := s.checkPlay(run)
		if current != target {
			if after.state == Running && after.detail == "" {
				after.detail = "计时目标已变化，正在重新确认。"
			}
			return after, playTarget{}, now
		}
	}
	return status, target, now
}

func (s *Service) samplePlay(token string) playSample {
	if s.clock == nil {
		return playSample{}
	}
	now := s.clock()
	if !now.valid {
		return playSample{}
	}
	history := s.latestClock[token]
	last := history.last
	if now.uptime < last.uptime || now.awake < last.awake {
		return playSample{stale: true}
	}
	elapsed, awake := now.uptime-last.uptime, now.awake-last.awake
	wall := time.Duration(now.utc-last.utc) * time.Millisecond
	if last.valid && elapsed > playMaximumGap && elapsed-max(awake, wall) > playMaximumGap &&
		!uninterruptedPlay(history.suspect, now) {
		// Reject a lone uptime spike. If clocks then advance together after
		// a real sleep and UTC adjustment, resume from that later sample.
		s.latestClock[token] = clockHistory{last: last, suspect: now}
		return playSample{}
	}
	s.latestClock[token] = clockHistory{last: now}
	return now
}

// Flush only this instance's sessions before releasing its Job handles.
func (s *Service) closePlay(ctx context.Context) error {
	if len(s.timers) == 0 {
		return nil
	}
	runs, readErr := s.lib.Launches(ctx)
	var result error
	seen := make(map[string]bool, len(runs))
	for _, run := range runs {
		timer := s.timers[run.Token]
		if timer == nil {
			continue
		}
		seen[run.Token] = true
		observed, target, now := s.sampleTarget(run)
		if observed.state == Idle {
			err := s.lib.ReleaseObservedLaunch(ctx, run, s.playEnd(run, library.PlayJobEmpty, now))
			if !errors.Is(err, library.ErrLaunchChanged) {
				result = errors.Join(result, err)
			}
			continue
		}
		reason := library.PlayInterrupted
		var at *int64
		if timer.target == target && timer.canEndAt(now) {
			reason, at = library.PlayManagerClosed, &now.utc
			result = errors.Join(result, s.advancePlay(ctx, timer, now))
			if timer.broken {
				reason, at = library.PlayInterrupted, nil
			}
		}
		result = errors.Join(result, s.lib.CloseOwnedPlay(ctx, timer.owner, reason, at, timer.checkpoint()))
	}
	for token, timer := range s.timers {
		if !seen[token] {
			result = errors.Join(result, s.lib.CloseOwnedPlay(ctx, timer.owner, library.PlayInterrupted, nil, nil))
		}
	}
	return errors.Join(readErr, result)
}

func logPlayError(err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("persist play observation: %v", err)
	}
}
