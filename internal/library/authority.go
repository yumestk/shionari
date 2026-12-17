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

// StopRequest belongs to a single quit operation, serialized by the caller.
// Keep its original scope when the result of a commit is uncertain.
type StopRequest struct{ tokens []string }

// StopAllPlay orders an explicit quit against every reservation in this library.
// Unacknowledged samples are discarded. No process or launch is released.
func (l *Library) StopAllPlay(ctx context.Context, request *StopRequest) error {
	if !strictTiming || request == nil {
		return ErrPlayChanged
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tokens := request.tokens
	if tokens == nil {
		rows, err := tx.QueryContext(ctx, "SELECT token FROM v9_launches WHERE stopped=0")
		if err != nil {
			return err
		}
		defer rows.Close()
		tokens = []string{}
		for rows.Next() {
			var token string
			if err := rows.Scan(&token); err != nil {
				return err
			}
			tokens = append(tokens, token)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	settled := false
	for _, token := range tokens {
		changed, err := finishPlay(ctx, tx, token, PlaySettlement{Reason: PlayManagerClosed})
		if err != nil {
			return err
		}
		settled = settled || changed
		if _, err := tx.ExecContext(ctx, `UPDATE v9_launches SET stopped=1,epoch=epoch+1 WHERE token=? AND stopped=0`, token); err != nil {
			return err
		}
	}
	request.tokens = tokens
	return l.commitPlayChange(tx, settled)
}
