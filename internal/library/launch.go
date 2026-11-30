package library

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
)

var (
	ErrLaunchOccupied = errors.New("work already has a launch reservation")
	ErrLaunchMissing  = errors.New("work has no launch configuration")
)

type ProcessIdentity struct {
	PID     uint32
	Created int64 // Win32 creation FILETIME in 100ns ticks
}

type Launch struct {
	WorkID string
	Token  string
	Phase  string
	Owner  ProcessIdentity
	Root   ProcessIdentity
}

func launchOccupied(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var locked bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM launches WHERE work_id = ?)", id).Scan(&locked)
	return locked, err
}

func sameLaunchPath(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func (l *Library) ReserveLaunch(ctx context.Context, workID string, owner ProcessIdentity) (Launch, string, error) {
	id, err := parseID(workID)
	if err != nil {
		return Launch{}, "", err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return Launch{}, "", err
	}
	defer tx.Rollback()

	var path sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT exe_path FROM works LEFT JOIN launch_configs ON work_id = works.id WHERE works.id = ?
	`, id).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return Launch{}, "", ErrWorkNotFound
	}
	if err != nil {
		return Launch{}, "", err
	}
	locked, err := launchOccupied(ctx, tx, id)
	if err != nil {
		return Launch{}, "", err
	}
	if locked {
		return Launch{}, "", ErrLaunchOccupied
	}
	if !path.Valid {
		return Launch{}, "", ErrLaunchMissing
	}
	var random [16]byte
	rand.Read(random[:])
	run := Launch{WorkID: workID, Token: hex.EncodeToString(random[:]), Phase: "starting", Owner: owner}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO launches (work_id,token,phase,owner_pid,owner_created) VALUES(?,?,'starting',?,?)
	`, id, run.Token, owner.PID, owner.Created); err != nil {
		return Launch{}, "", err
	}
	return run, path.String, tx.Commit()
}

func (l *Library) PrepareLaunch(ctx context.Context, token string, root ProcessIdentity) error {
	return expectWork(l.db.ExecContext(ctx, `
		UPDATE launches SET phase='assigned', root_pid=?, root_created=? WHERE token=? AND phase='starting'
	`, root.PID, root.Created, token))
}

func (l *Library) ActivateLaunch(ctx context.Context, token string) error {
	return expectWork(l.db.ExecContext(ctx, `UPDATE launches SET phase='running' WHERE token=? AND phase='assigned'`, token))
}

func (l *Library) BlockLaunch(ctx context.Context, token string) error {
	return expectWork(l.db.ExecContext(ctx, `UPDATE launches SET phase='blocked' WHERE token=?`, token))
}

func (l *Library) ReleaseLaunch(ctx context.Context, token string) error {
	_, err := l.db.ExecContext(ctx, `DELETE FROM launches WHERE token=?`, token)
	return err
}

func (l *Library) Launches(ctx context.Context) ([]Launch, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT CAST(work_id AS TEXT), token, phase, owner_pid, owner_created, root_pid, root_created FROM launches ORDER BY work_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	launches := []Launch{}
	for rows.Next() {
		var run Launch
		if err := rows.Scan(&run.WorkID, &run.Token, &run.Phase, &run.Owner.PID, &run.Owner.Created, &run.Root.PID, &run.Root.Created); err != nil {
			return nil, err
		}
		launches = append(launches, run)
	}
	return launches, rows.Err()
}
