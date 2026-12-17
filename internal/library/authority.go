package library

import (
	"context"
	"database/sql"
	"errors"

	"github.com/yumestk/shionari/internal/storage"
)

const strictTiming = storage.Phase7

type PlayBinding struct {
	ProcessIdentity
	Image, Scope string
}

func (l *Library) BindPlayTarget(ctx context.Context, run Launch, target PlayBinding) error {
	if !strictTiming || run.Stopped || run.Phase != "running" || target.PID == 0 || target.Created <= 0 || target.Image == "" || target.Scope == "" {
		return ErrLaunchChanged
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := scanLaunch(tx.QueryRowContext(ctx, "SELECT "+launchColumns+" FROM v9_launches WHERE token=?", run.Token))
	if errors.Is(err, sql.ErrNoRows) || err == nil && current != run {
		return ErrLaunchChanged
	}
	if err != nil {
		return err
	}
	if current.Target == target {
		return nil
	}
	settled, err := finishPlay(ctx, tx, run.Token, PlaySettlement{Reason: PlayInterrupted})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE v9_launches SET epoch=epoch+1,target_pid=?,target_created=?,target_image=?,target_scope=? WHERE token=?`,
		target.PID, target.Created, target.Image, target.Scope, run.Token)
	if err != nil {
		return err
	}
	return l.commitPlayChange(tx, settled)
}

// StopAllPlay orders an explicit quit against every reservation in this library.
// Unacknowledged samples are discarded. No process or launch is released.
func (l *Library) StopAllPlay(ctx context.Context) error {
	if !strictTiming {
		return ErrPlayChanged
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE v9_play_sessions SET closed_at_utc_ms=last_confirmed_at_utc_ms,end_reason='manager_closed'
 WHERE closed_at_utc_ms IS NULL`)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE v9_launches SET stopped=1,epoch=epoch+1 WHERE stopped=0`); err != nil {
		return err
	}
	return l.commitPlayChange(tx, n > 0)
}
