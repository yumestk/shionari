package library

import (
	"context"
	"database/sql"
	"errors"
)

const (
	PlayJobEmpty      = "job_empty"
	PlayManagerClosed = "manager_closed"
	PlayInterrupted   = "interrupted"
	PlayUserConfirmed = "user_confirmed"
)

var ErrPlayChanged = errors.New("play session changed")

type PlayOwner struct {
	ID    string
	Token string
	Epoch int64
	ProcessIdentity
}

type PlayCheckpoint struct {
	PlayOwner
	Revision, Sequence, Start, Credited, Confirmed int64
	UptimeMS                                       int64
}

type PlaySettlement struct {
	Reason    string
	At        *int64
	Point     *PlayCheckpoint
	OwnerGone func(ProcessIdentity) bool
}

type PlaySession struct {
	ID               string  `json:"id"`
	StartedAtUtcMs   int64   `json:"startedAtUtcMs"`
	ConfirmedAtUtcMs int64   `json:"confirmedAtUtcMs"`
	ClosedAtUtcMs    *int64  `json:"closedAtUtcMs"`
	EndReason        *string `json:"endReason"`
	CreditedMs       int64   `json:"creditedMs"`
}

type PlayHistory struct {
	Manual             []ManualPlay  `json:"manual"`
	ManualMs           int64         `json:"manualMs"`
	HistoricalMs       *int64        `json:"historicalMs"`
	TotalMs            int64         `json:"totalMs"`
	Current            *PlaySession  `json:"current"`
	History            []PlaySession `json:"history"`
	SettledMs          int64         `json:"settledMs"`
	LastPlayedAtUtcMs  *int64        `json:"lastPlayedAtUtcMs"`
	FirstPlayedAtUtcMs *int64        `json:"firstPlayedAtUtcMs"`
}

// SetPlaySettlementListener is called before starting the launch service.
func (l *Library) SetPlaySettlementListener(listener func()) {
	l.onPlaySettled = listener
}

func (l *Library) commitPlayChange(tx *sql.Tx, settled bool) error {
	if err := tx.Commit(); err != nil {
		return err
	}
	if settled && l.onPlaySettled != nil {
		l.onPlaySettled()
	}
	return nil
}

// SyncPlay claims only a still-running reservation. When identity cannot be
// verified as dead, an existing owner retains its write rights.
func (l *Library) SyncPlay(ctx context.Context, run Launch, candidate PlayOwner, observe func() (int64, bool), dead func(ProcessIdentity) bool) (bool, error) {
	if observe != nil && (candidate.Token != run.Token || candidate.Epoch != run.Epoch || run.Stopped || strictTiming && run.Target.PID == 0) {
		return false, nil
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	current, err := scanLaunch(tx.QueryRowContext(ctx, "SELECT "+launchColumns+" FROM "+tablePrefix+"launches WHERE work_id=?", run.WorkID))
	// A claim always reads the current session and checks its owner below.
	run.SessionID = current.SessionID
	if errors.Is(err, sql.ErrNoRows) || (err == nil && current != run) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var owner PlayOwner
	owner.Token, owner.Epoch = run.Token, run.Epoch
	err = tx.QueryRowContext(ctx, `SELECT id, owner_pid, owner_created FROM `+tablePrefix+`play_sessions
		WHERE work_id=? AND launch_token=? AND closed_at_utc_ms IS NULL`, run.WorkID, run.Token).
		Scan(&owner.ID, &owner.PID, &owner.Created)
	var settled bool
	switch {
	case err == nil && owner == candidate && observe != nil:
		// Also handles a previous INSERT whose commit result was uncertain.
		_, active := observe()
		return active, nil
	case err == nil && (owner == candidate || dead(owner.ProcessIdentity)):
		settled, err = finishPlay(ctx, tx, owner.Token, PlaySettlement{Reason: PlayInterrupted})
		if err != nil {
			return false, err
		}
	case err == nil:
		return false, nil
	case !errors.Is(err, sql.ErrNoRows):
		return false, err
	}
	if observe == nil || run.Phase != "running" {
		return false, l.commitPlayChange(tx, settled)
	}
	at, active := observe()
	if !active {
		return false, l.commitPlayChange(tx, settled)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO `+tablePrefix+`play_sessions
		(id,work_id,launch_token,owner_pid,owner_created,started_at_utc_ms,last_confirmed_at_utc_ms)
		VALUES(?,?,?,?,?,?,?)`, candidate.ID, run.WorkID, run.Token, candidate.PID, candidate.Created, at, at)
	if err != nil {
		return false, err
	}
	if err := l.commitPlayChange(tx, settled); err != nil {
		return false, err
	}
	return true, nil
}

func (l *Library) CheckpointPlay(ctx context.Context, point PlayCheckpoint) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ok, err := savePlay(ctx, tx, point)
	if err != nil {
		return err
	}
	if !ok {
		return ErrPlayChanged
	}
	return tx.Commit()
}

func savePlay(ctx context.Context, tx *sql.Tx, point PlayCheckpoint) (bool, error) {
	result, err := tx.ExecContext(ctx, `UPDATE `+tablePrefix+`play_sessions SET revision=revision+1,last_confirmed_at_utc_ms=?
		WHERE id=? AND launch_token=? AND owner_pid=? AND owner_created=? AND revision=? AND closed_at_utc_ms IS NULL`,
		point.Confirmed, point.ID, point.Token, point.PID, point.Created, point.Revision)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if strictTiming {
		result, err = tx.ExecContext(ctx, `UPDATE v9_launches SET floor_ms=? WHERE token=? AND epoch=? AND stopped=0 AND target_pid>0 AND floor_ms<?`, point.UptimeMS, point.Token, point.Epoch, point.UptimeMS)
		if err != nil {
			return false, err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if updated != 1 {
			return false, ErrPlayChanged
		}
	}
	result, err = tx.ExecContext(ctx, `INSERT INTO `+tablePrefix+`play_spans (session_id,sequence,start_utc_ms,credited_ms) VALUES(?,?,?,?)
		ON CONFLICT(session_id,sequence) DO UPDATE SET credited_ms=excluded.credited_ms
		WHERE `+tablePrefix+`play_spans.start_utc_ms=excluded.start_utc_ms AND `+tablePrefix+`play_spans.credited_ms<excluded.credited_ms`,
		point.ID, point.Sequence, point.Start, point.Credited)
	if err != nil {
		return false, err
	}
	n, err = result.RowsAffected()
	if err == nil && n != 1 {
		return false, ErrPlayChanged
	}
	return err == nil, err
}

func (l *Library) CloseOwnedPlay(ctx context.Context, owner PlayOwner, reason string, at *int64, point *PlayCheckpoint) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if strictTiming {
		var epoch int64
		err := tx.QueryRowContext(ctx, `SELECT l.epoch FROM v9_play_sessions s JOIN v9_launches l ON l.token=s.launch_token
 WHERE s.id=? AND s.launch_token=? AND s.closed_at_utc_ms IS NULL`, owner.ID, owner.Token).Scan(&epoch)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if epoch != owner.Epoch {
			return ErrPlayChanged
		}
	}
	if point != nil && point.PlayOwner == owner {
		if _, err := savePlay(ctx, tx, *point); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE `+tablePrefix+`play_sessions SET closed_at_utc_ms=max(COALESCE(?,last_confirmed_at_utc_ms),last_confirmed_at_utc_ms),end_reason=?
		WHERE id=? AND launch_token=? AND owner_pid=? AND owner_created=? AND closed_at_utc_ms IS NULL`,
		at, reason, owner.ID, owner.Token, owner.PID, owner.Created)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	return l.commitPlayChange(tx, changed > 0)
}

func finishPlay(ctx context.Context, tx *sql.Tx, token string, end PlaySettlement) (bool, error) {
	if end.Reason == PlayJobEmpty && end.OwnerGone != nil {
		var owner ProcessIdentity
		err := tx.QueryRowContext(ctx, `SELECT owner_pid,owner_created FROM `+tablePrefix+`play_sessions
			WHERE launch_token=? AND closed_at_utc_ms IS NULL`, token).Scan(&owner.PID, &owner.Created)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if end.OwnerGone(owner) {
			// The game's zero observation cannot extend the dead owner's session.
			end = PlaySettlement{Reason: PlayInterrupted}
		}
	}
	if end.Point != nil && end.Point.Token == token && end.Reason == PlayJobEmpty {
		if ok, err := savePlay(ctx, tx, *end.Point); err != nil {
			return false, err
		} else if strictTiming && !ok {
			return false, ErrLaunchChanged
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE `+tablePrefix+`play_sessions SET closed_at_utc_ms=max(COALESCE(?,last_confirmed_at_utc_ms),last_confirmed_at_utc_ms),end_reason=?
		WHERE launch_token=? AND closed_at_utc_ms IS NULL`, end.At, end.Reason, token)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}

func (l *Library) PlayHistory(ctx context.Context, workID string) (PlayHistory, error) {
	id, err := parseID(workID)
	if err != nil {
		return PlayHistory{}, err
	}
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PlayHistory{}, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT s.id,s.started_at_utc_ms,s.last_confirmed_at_utc_ms,
		s.closed_at_utc_ms,s.end_reason,COALESCE(SUM(p.credited_ms),0), MIN(p.start_utc_ms)
		FROM `+tablePrefix+`play_sessions s LEFT JOIN `+tablePrefix+`play_spans p ON p.session_id=s.id WHERE s.work_id=?
		GROUP BY s.id ORDER BY s.started_at_utc_ms DESC,s.rowid DESC`, id)
	if err != nil {
		return PlayHistory{}, err
	}
	defer rows.Close()
	result := PlayHistory{History: []PlaySession{}}
	for rows.Next() {
		var s PlaySession
		var first *int64
		if err := rows.Scan(&s.ID, &s.StartedAtUtcMs, &s.ConfirmedAtUtcMs, &s.ClosedAtUtcMs, &s.EndReason, &s.CreditedMs, &first); err != nil {
			return PlayHistory{}, err
		}
		if first != nil && (result.FirstPlayedAtUtcMs == nil || *first < *result.FirstPlayedAtUtcMs) {
			result.FirstPlayedAtUtcMs = first
		}
		if s.CreditedMs > 0 && (result.LastPlayedAtUtcMs == nil || s.ConfirmedAtUtcMs > *result.LastPlayedAtUtcMs) {
			result.LastPlayedAtUtcMs = &s.ConfirmedAtUtcMs
		}
		if s.ClosedAtUtcMs == nil {
			result.Current = &s
			continue
		}
		result.History = append(result.History, s)
		if err := addPlayCredit(&result.SettledMs, s.CreditedMs); err != nil {
			return PlayHistory{}, err
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return PlayHistory{}, err
	}
	if err := result.readManual(ctx, tx, id); err != nil {
		return PlayHistory{}, err
	}
	return result, tx.Commit()
}
