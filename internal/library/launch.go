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
	WorkID         string
	Token          string
	Phase          string
	Owner          ProcessIdentity
	Root           ProcessIdentity
	Stopped        bool
	Epoch, FloorMS int64
	Target         PlayBinding
	SessionID      string
}

type LaunchWork struct {
	ID                string
	LaunchPath        *string
	LastPlayedAtUtcMs *int64
}

// ListLaunchWorks supplies the fields needed for the launch status snapshot.
func (l *Library) ListLaunchWorks(ctx context.Context) ([]LaunchWork, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT CAST(`+tablePrefix+`works.id AS TEXT), `+tablePrefix+`launch_configs.exe_path, `+lastPlayedSelect+`
		FROM `+tablePrefix+`works LEFT JOIN `+tablePrefix+`launch_configs ON `+tablePrefix+`launch_configs.work_id = `+tablePrefix+`works.id
		ORDER BY created_at_utc_ms DESC, `+tablePrefix+`works.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var works []LaunchWork
	for rows.Next() {
		var work LaunchWork
		if err := rows.Scan(&work.ID, &work.LaunchPath, &work.LastPlayedAtUtcMs); err != nil {
			return nil, err
		}
		works = append(works, work)
	}
	return works, rows.Err()
}

func launchOccupied(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var locked bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+tablePrefix+"launches WHERE work_id = ?) OR EXISTS(SELECT 1 FROM "+tablePrefix+"play_sessions WHERE work_id = ? AND closed_at_utc_ms IS NULL)", id, id).Scan(&locked)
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
		SELECT exe_path FROM `+tablePrefix+`works LEFT JOIN `+tablePrefix+`launch_configs ON work_id = `+tablePrefix+`works.id WHERE `+tablePrefix+`works.id = ?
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
		INSERT INTO `+tablePrefix+`launches (work_id,token,phase,owner_pid,owner_created) VALUES(?,?,'starting',?,?)
	`, id, run.Token, owner.PID, owner.Created); err != nil {
		return Launch{}, "", err
	}
	return run, path.String, tx.Commit()
}

func (l *Library) PrepareLaunch(ctx context.Context, token string, root ProcessIdentity) error {
	return expectWork(l.db.ExecContext(ctx, `
		UPDATE `+tablePrefix+`launches SET phase='assigned', root_pid=?, root_created=? WHERE token=? AND phase='starting'
	`, root.PID, root.Created, token))
}

func (l *Library) ActivateLaunch(ctx context.Context, token string) error {
	return expectWork(l.db.ExecContext(ctx, `UPDATE `+tablePrefix+`launches SET phase='running' WHERE token=? AND phase='assigned'`, token))
}

func (l *Library) BlockLaunch(ctx context.Context, token string) error {
	return expectWork(l.db.ExecContext(ctx, `UPDATE `+tablePrefix+`launches SET phase='blocked' WHERE token=?`, token))
}

func (l *Library) ReleaseLaunch(ctx context.Context, token string) error {
	if strictTiming {
		result, err := l.db.ExecContext(ctx, "DELETE FROM v9_launches WHERE token=? AND phase IN ('starting','assigned')", token)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err == nil && n == 0 {
			return ErrLaunchChanged
		}
		return err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	settled, err := finishPlay(ctx, tx, token, PlaySettlement{Reason: PlayInterrupted})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tablePrefix+`launches WHERE token=?`, token); err != nil {
		return err
	}
	return l.commitPlayChange(tx, settled)
}

func (l *Library) Launches(ctx context.Context) ([]Launch, error) {
	rows, err := l.db.QueryContext(ctx, "SELECT "+launchColumns+" FROM "+tablePrefix+"launches ORDER BY work_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	launches := []Launch{}
	for rows.Next() {
		run, err := scanLaunch(rows)
		if err != nil {
			return nil, err
		}
		launches = append(launches, run)
	}
	return launches, rows.Err()
}

// ErrLaunchChanged also covers a reservation already released by another observer.
var ErrLaunchChanged = errors.New("launch reservation changed")

var launchColumns = func() string {
	const columns = "CAST(work_id AS TEXT), token, phase, owner_pid, owner_created, root_pid, root_created"
	if strictTiming {
		return columns + ", stopped, epoch, floor_ms, target_pid, target_created, target_image, target_scope, COALESCE((SELECT id FROM v9_play_sessions WHERE launch_token=v9_launches.token AND closed_at_utc_ms IS NULL),'')"
	}
	return columns
}()

func scanLaunch(row interface{ Scan(...any) error }) (Launch, error) {
	var run Launch
	fields := []any{&run.WorkID, &run.Token, &run.Phase, &run.Owner.PID, &run.Owner.Created, &run.Root.PID, &run.Root.Created}
	if strictTiming {
		fields = append(fields, &run.Stopped, &run.Epoch, &run.FloorMS, &run.Target.PID, &run.Target.Created, &run.Target.Image, &run.Target.Scope, &run.SessionID)
	}
	err := row.Scan(fields...)
	return run, err
}

// ReleaseObservedLaunch guards observations that were made outside a write transaction.
func (l *Library) ReleaseObservedLaunch(ctx context.Context, run Launch, end PlaySettlement) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	settled, err := endAndDeleteLaunch(ctx, tx, run, end)
	if err != nil {
		return err
	}
	return l.commitPlayChange(tx, settled)
}

// CheckAndReleaseLaunch serializes the final read, non-mutating OS checks and deletion
// with launch reservations, including those made by another manager instance.
func (l *Library) CheckAndReleaseLaunch(ctx context.Context, workID string, check func(Launch) (PlaySettlement, error)) error {
	id, err := parseID(workID)
	if err != nil {
		return err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	run, err := scanLaunch(tx.QueryRowContext(ctx, "SELECT "+launchColumns+" FROM "+tablePrefix+"launches WHERE work_id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLaunchChanged
	}
	if err != nil {
		return err
	}
	end, err := check(run)
	if err != nil {
		return err
	}
	settled, err := endAndDeleteLaunch(ctx, tx, run, end)
	if err != nil {
		return err
	}
	return l.commitPlayChange(tx, settled)
}

func endAndDeleteLaunch(ctx context.Context, tx *sql.Tx, run Launch, end PlaySettlement) (bool, error) {
	if strictTiming {
		current, err := scanLaunch(tx.QueryRowContext(ctx, "SELECT "+launchColumns+" FROM v9_launches WHERE token=?", run.Token))
		if errors.Is(err, sql.ErrNoRows) || err == nil && (current.Epoch != run.Epoch || current.SessionID != run.SessionID) {
			return false, ErrLaunchChanged
		}
		if err != nil {
			return false, err
		}
		if p := end.Point; p != nil && (p.ID != current.SessionID || p.Epoch != current.Epoch || p.Token != run.Token) {
			return false, ErrLaunchChanged
		}
	}
	settled, err := finishPlay(ctx, tx, run.Token, end)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM `+tablePrefix+`launches
		WHERE work_id=? AND token=? AND phase=? AND owner_pid=? AND owner_created=? AND root_pid=? AND root_created=?`,
		run.WorkID, run.Token, run.Phase, run.Owner.PID, run.Owner.Created, run.Root.PID, run.Root.Created)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed == 0 {
		return false, ErrLaunchChanged
	}
	return settled, err
}
