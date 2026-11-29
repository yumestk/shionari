package library

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Library struct {
	db *sql.DB
}

func New(db *sql.DB) *Library {
	return &Library{db: db}
}

type CreateWorkInput struct {
	Title      string  `json:"title"`
	LaunchPath *string `json:"launchPath"`
}

type WorkSummary struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	LaunchPath     *string `json:"launchPath"`
	CreatedAtUtcMs int64   `json:"createdAtUtcMs"`
}

type InputError struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e InputError) Error() string { return e.Message }

func (l *Library) Create(ctx context.Context, input CreateWorkInput) (WorkSummary, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" || strings.ContainsRune(title, 0) || !utf8.ValidString(title) {
		return WorkSummary{}, InputError{
			Code: "INVALID_TITLE", Field: "title", Message: "请输入有效的作品名称。",
		}
	}

	path := input.LaunchPath
	if path != nil {
		switch {
		case strings.TrimSpace(*path) == "":
			path = nil
		case strings.ContainsRune(*path, 0) || !utf8.ValidString(*path):
			return WorkSummary{}, InputError{
				Code: "INVALID_LAUNCH_PATH", Field: "launchPath", Message: "请输入有效的启动路径。",
			}
		}
	}

	now := time.Now().UnixMilli()
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO works (title, created_at_utc_ms) VALUES (?, ?) RETURNING id
	`, title, now).Scan(&id)
	if err != nil {
		return WorkSummary{}, fmt.Errorf("insert work: %w", err)
	}
	if path != nil {
		if _, err := tx.ExecContext(ctx, "INSERT INTO launch_configs (work_id, exe_path) VALUES (?, ?)", id, *path); err != nil {
			return WorkSummary{}, fmt.Errorf("insert launch config: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return WorkSummary{}, err
	}
	return WorkSummary{ID: strconv.FormatInt(id, 10), Title: title, LaunchPath: path, CreatedAtUtcMs: now}, nil
}

func (l *Library) List(ctx context.Context) ([]WorkSummary, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT works.id, title, launch_configs.exe_path, created_at_utc_ms
		FROM works LEFT JOIN launch_configs ON launch_configs.work_id = works.id
		ORDER BY created_at_utc_ms DESC, works.id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	works := []WorkSummary{}
	for rows.Next() {
		var id int64
		var work WorkSummary
		if err := rows.Scan(&id, &work.Title, &work.LaunchPath, &work.CreatedAtUtcMs); err != nil {
			return nil, err
		}
		work.ID = strconv.FormatInt(id, 10)
		works = append(works, work)
	}
	return works, rows.Err()
}
