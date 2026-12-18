package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Library struct {
	db            *sql.DB
	dataDir       string
	onPlaySettled func()
}

func New(db *sql.DB, dataDir string) *Library {
	return &Library{db: db, dataDir: dataDir}
}

type WorkInput struct {
	Title      string  `json:"title"`
	Synopsis   string  `json:"synopsis"`
	LaunchPath *string `json:"launchPath"`
	Progress   string  `json:"progress"`
	Favorite   bool    `json:"favorite"`
}

type WorkSummary struct {
	PersonalRating    *int          `json:"personalRating"`
	CompletedDate     *string       `json:"completedDate"`
	HistoricalMs      *int64        `json:"historicalMs"`
	LastManualDate    *string       `json:"lastManualDate"`
	ID                string        `json:"id"`
	Title             string        `json:"title"`
	Synopsis          string        `json:"synopsis"`
	LaunchPath        *string       `json:"launchPath"`
	Progress          string        `json:"progress"`
	Favorite          bool          `json:"favorite"`
	CoverRef          *string       `json:"coverRef"`
	BackgroundRef     *string       `json:"backgroundRef"`
	CreatedAtUtcMs    int64         `json:"createdAtUtcMs"`
	VNDB              *VNDBMetadata `json:"vndb"`
	LastPlayedAtUtcMs *int64        `json:"lastPlayedAtUtcMs"`
}

type InputError struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e InputError) Error() string { return e.Message }

var ErrWorkNotFound = errors.New("work not found")

func validateWork(input *WorkInput) error {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || invalidText(input.Title) {
		return InputError{Code: "INVALID_TITLE", Field: "title", Message: "请输入有效的作品名称。"}
	}
	if invalidText(input.Synopsis) {
		return InputError{Code: "INVALID_SYNOPSIS", Field: "synopsis", Message: "请输入有效的简介。"}
	}
	if input.LaunchPath != nil {
		switch {
		case strings.TrimSpace(*input.LaunchPath) == "":
			input.LaunchPath = nil
		case invalidText(*input.LaunchPath):
			return InputError{Code: "INVALID_LAUNCH_PATH", Field: "launchPath", Message: "请输入有效的启动路径。"}
		}
	}
	return validateProgress(input.Progress)
}

func validateProgress(progress string) error {
	switch progress {
	case "unplayed", "playing", "completed", "on_hold":
		return nil
	default:
		return InputError{Code: "INVALID_PROGRESS", Field: "progress", Message: "请选择有效的游玩进度。"}
	}
}

func invalidText(value string) bool {
	return strings.ContainsRune(value, 0) || !utf8.ValidString(value)
}

func (l *Library) Create(ctx context.Context, input WorkInput) (WorkSummary, error) {
	return l.CreateImported(ctx, input, nil)
}

func (l *Library) CreateImported(ctx context.Context, input WorkInput, metadata *VNDBMetadata) (WorkSummary, error) {
	if input.Progress == "" {
		input.Progress = "unplayed"
	}
	if err := validateWork(&input); err != nil {
		return WorkSummary{}, err
	}

	now := time.Now().UnixMilli()
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO works (title, synopsis, progress, favorite, created_at_utc_ms)
		VALUES (?, ?, ?, ?, ?) RETURNING id
	`, input.Title, input.Synopsis, input.Progress, input.Favorite, now).Scan(&id)
	if err != nil {
		return WorkSummary{}, fmt.Errorf("insert work: %w", err)
	}
	if input.LaunchPath != nil {
		if err := saveLaunchPath(ctx, tx, id, input.LaunchPath); err != nil {
			return WorkSummary{}, err
		}
	}
	if metadata != nil {
		if err := setMetadata(ctx, tx, id, *metadata, nil, nil); err != nil {
			return WorkSummary{}, err
		}
	}
	work, err := getWork(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	return work, tx.Commit()
}

func (l *Library) Update(ctx context.Context, workID string, input WorkInput) (WorkSummary, error) {
	id, err := parseID(workID)
	if err != nil {
		return WorkSummary{}, err
	}
	if err := validateWork(&input); err != nil {
		return WorkSummary{}, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	defer tx.Rollback()
	locked, err := launchOccupied(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	if locked {
		current, err := getWork(ctx, tx, id)
		if err != nil {
			return WorkSummary{}, err
		}
		if !sameLaunchPath(current.LaunchPath, input.LaunchPath) {
			return WorkSummary{}, ErrLaunchOccupied
		}
	}
	if err := expectWork(tx.ExecContext(ctx, `
		UPDATE works SET title = ?, synopsis = ?, progress = ?, favorite = ? WHERE id = ?
	`, input.Title, input.Synopsis, input.Progress, input.Favorite, id)); err != nil {
		return WorkSummary{}, err
	}
	if !locked {
		if err := saveLaunchPath(ctx, tx, id, input.LaunchPath); err != nil {
			return WorkSummary{}, err
		}
	}
	work, err := getWork(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	return work, tx.Commit()
}

func saveLaunchPath(ctx context.Context, tx *sql.Tx, id int64, path *string) error {
	if path == nil {
		_, err := tx.ExecContext(ctx, "DELETE FROM launch_configs WHERE work_id = ?", id)
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO launch_configs (work_id, exe_path) VALUES (?, ?)
		ON CONFLICT(work_id) DO UPDATE SET exe_path = excluded.exe_path
	`, id, *path)
	return err
}

func (l *Library) SetFavorite(ctx context.Context, workID string, favorite bool) (WorkSummary, error) {
	return l.changeField(ctx, workID, "UPDATE works SET favorite = ? WHERE id = ?", favorite)
}

func (l *Library) SetProgress(ctx context.Context, workID, progress string) (WorkSummary, error) {
	if err := validateProgress(progress); err != nil {
		return WorkSummary{}, err
	}
	return l.changeField(ctx, workID, "UPDATE works SET progress = ? WHERE id = ?", progress)
}

func (l *Library) changeField(ctx context.Context, workID, query string, value any) (WorkSummary, error) {
	id, err := parseID(workID)
	if err != nil {
		return WorkSummary{}, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	defer tx.Rollback()
	if err := expectWork(tx.ExecContext(ctx, query, value, id)); err != nil {
		return WorkSummary{}, err
	}
	work, err := getWork(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	return work, tx.Commit()
}

func (l *Library) Get(ctx context.Context, workID string) (WorkSummary, error) {
	id, err := parseID(workID)
	if err != nil {
		return WorkSummary{}, err
	}
	return getWork(ctx, l.db, id)
}

const lastPlayedSelect = `(SELECT MAX(s.last_confirmed_at_utc_ms) FROM play_sessions s
		 WHERE s.work_id=works.id AND s.closed_at_utc_ms IS NOT NULL
		   AND EXISTS(SELECT 1 FROM play_spans p WHERE p.session_id=s.id))`

const workSelect = `
	SELECT works.id, title, synopsis, launch_configs.exe_path, progress, favorite, cover_ref, background_ref, created_at_utc_ms,
        vndb_id, vndb_original_title, vndb_aliases, vndb_developers, vndb_released,
		` + lastPlayedSelect + `,
		personal_rating, completed_date, historical_play_ms,
		(SELECT max(m.played_date) FROM manual_play_records m WHERE m.work_id=works.id)
	FROM works LEFT JOIN launch_configs ON launch_configs.work_id = works.id`

func (l *Library) List(ctx context.Context) ([]WorkSummary, error) {
	rows, err := l.db.QueryContext(ctx, workSelect+` ORDER BY created_at_utc_ms DESC, works.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	works := []WorkSummary{}
	for rows.Next() {
		work, err := scanWork(rows)
		if err != nil {
			return nil, err
		}
		works = append(works, work)
	}
	return works, rows.Err()
}

func getWork(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (WorkSummary, error) {
	return scanWork(db.QueryRowContext(ctx, workSelect+" WHERE works.id = ?", id))
}

func scanWork(row interface{ Scan(...any) error }) (WorkSummary, error) {
	var work WorkSummary
	var id int64
	var vndbID sql.NullString
	var metadata VNDBMetadata
	var aliases, developers string
	err := row.Scan(&id, &work.Title, &work.Synopsis, &work.LaunchPath, &work.Progress, &work.Favorite, &work.CoverRef, &work.BackgroundRef, &work.CreatedAtUtcMs,
		&vndbID, &metadata.OriginalTitle, &aliases, &developers, &metadata.Released, &work.LastPlayedAtUtcMs,
		&work.PersonalRating, &work.CompletedDate, &work.HistoricalMs, &work.LastManualDate)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkSummary{}, ErrWorkNotFound
	}
	if err != nil {
		return WorkSummary{}, err
	}
	if vndbID.Valid {
		metadata.ID = vndbID.String
		if err := json.Unmarshal([]byte(aliases), &metadata.Aliases); err != nil {
			return WorkSummary{}, err
		}
		if err := json.Unmarshal([]byte(developers), &metadata.Developers); err != nil {
			return WorkSummary{}, err
		}
		work.VNDB = &metadata
	}
	if work.CoverRef != nil {
		if _, ok := coverFile(*work.CoverRef); !ok {
			work.CoverRef = nil
		}
	}
	if work.BackgroundRef != nil {
		if _, ok := coverFile(*work.BackgroundRef); !ok {
			work.BackgroundRef = nil
		}
	}
	work.ID = strconv.FormatInt(id, 10)
	return work, err
}

func parseID(id string) (int64, error) {
	value, err := strconv.ParseInt(id, 10, 64)
	if err != nil || value < 1 || strconv.FormatInt(value, 10) != id {
		return 0, ErrWorkNotFound
	}
	return value, nil
}

func expectWork(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed == 0 {
		return ErrWorkNotFound
	}
	return err
}
