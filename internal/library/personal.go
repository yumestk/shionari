package library

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

const MaxPlayTotalMS int64 = 1<<53 - 1 // Exact integer limit in the WebView.
const minuteMS int64 = 60000
const maxHistoricalMinutes = 60000000

type PersonalInput struct {
	Rating            *int    `json:"rating"`
	CompletedDate     *string `json:"completedDate"`
	HistoricalMinutes *int64  `json:"historicalMinutes"`
}

type ManualPlayInput struct {
	Date    string `json:"date"`
	Minutes int64  `json:"minutes"`
}

type ManualPlay struct {
	ID         string `json:"id"`
	Date       string `json:"date"`
	CreditedMs int64  `json:"creditedMs"`
}

func validCivilDate(date string, partial bool) bool {
	layout := time.DateOnly
	if partial && len(date) == 4 {
		layout = "2006"
	} else if partial && len(date) == 7 {
		layout = "2006-01"
	}
	parsed, err := time.Parse(layout, date)
	return err == nil && parsed.Year() >= 1 && parsed.Format(layout) == date
}

func addPlayCredit(total *int64, ms int64) error {
	if ms < 0 || ms > MaxPlayTotalMS-*total {
		return errors.New("play credit exceeds supported range")
	}
	*total += ms
	return nil
}

func (l *Library) SavePersonal(ctx context.Context, workID string, input PersonalInput) (WorkSummary, error) {
	id, err := parseID(workID)
	if err != nil {
		return WorkSummary{}, err
	}
	if input.Rating != nil && (*input.Rating < 0 || *input.Rating > 100) {
		return WorkSummary{}, InputError{"INVALID_RATING", "rating", "个人评分必须在 0.0–10.0 之间，精确到一位小数。"}
	}
	if input.CompletedDate != nil && !validCivilDate(*input.CompletedDate, true) {
		return WorkSummary{}, InputError{"INVALID_DATE", "completedDate", "请输入有效的通关日期。"}
	}
	var credit *int64
	if input.HistoricalMinutes != nil {
		if *input.HistoricalMinutes <= 0 || *input.HistoricalMinutes > maxHistoricalMinutes {
			return WorkSummary{}, InputError{"INVALID_DURATION", "historicalMinutes", "历史补录需大于零，且最多 100 万小时。"}
		}
		ms := *input.HistoricalMinutes * minuteMS
		credit = &ms
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return WorkSummary{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE "+tablePrefix+"works SET personal_rating=?, completed_date=?, historical_play_ms=? WHERE id=?",
		input.Rating, input.CompletedDate, credit, id)
	if err := requireChanged(result, err); err != nil {
		return WorkSummary{}, err
	}
	work, err := getWork(ctx, tx, id)
	if err != nil {
		return WorkSummary{}, err
	}
	return work, l.commitPlayChange(tx, true)
}

func requireChanged(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrWorkNotFound
	}
	return err
}

// An empty recordID creates a record. Changing or deleting one requires the
// owning work ID as well, so a stale selection cannot mutate a different work.
func (l *Library) SaveManualPlay(ctx context.Context, workID, recordID string, input ManualPlayInput, now time.Time) error {
	if !validCivilDate(input.Date, false) || input.Date > now.Format(time.DateOnly) {
		return InputError{"INVALID_DATE", "date", "请选择有效的游玩日期，日期不能晚于今天。"}
	}
	if input.Minutes < 1 || input.Minutes > 24*60 {
		return InputError{"INVALID_DURATION", "minutes", "单条补录的时长须在 1 分钟至 24 小时之间。"}
	}
	id, err := parseID(workID)
	if err != nil {
		return err
	}
	if recordID == "" {
		return l.changeManual(ctx, `INSERT INTO `+tablePrefix+`manual_play_records(work_id, played_date, credited_ms)
			SELECT id, ?, ? FROM `+tablePrefix+`works WHERE id=?`, input.Date, input.Minutes*minuteMS, id)
	}
	record, err := parseID(recordID)
	if err != nil {
		return err
	}
	return l.changeManual(ctx, "UPDATE "+tablePrefix+"manual_play_records SET played_date=?, credited_ms=? WHERE work_id=? AND id=?",
		input.Date, input.Minutes*minuteMS, id, record)
}

func (l *Library) DeleteManualPlay(ctx context.Context, workID, recordID string) error {
	id, err := parseID(workID)
	if err != nil {
		return err
	}
	record, err := parseID(recordID)
	if err != nil {
		return err
	}
	return l.changeManual(ctx, "DELETE FROM "+tablePrefix+"manual_play_records WHERE work_id=? AND id=?", id, record)
}

func (l *Library) changeManual(ctx context.Context, query string, args ...any) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireChanged(tx.ExecContext(ctx, query, args...)); err != nil {
		return err
	}
	return l.commitPlayChange(tx, true)
}

func (p *PlayHistory) readManual(ctx context.Context, tx *sql.Tx, id int64) error {
	if err := tx.QueryRowContext(ctx, "SELECT historical_play_ms FROM "+tablePrefix+"works WHERE id=?", id).Scan(&p.HistoricalMs); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, played_date, credited_ms FROM "+tablePrefix+"manual_play_records WHERE work_id=? ORDER BY played_date DESC, id DESC", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	p.Manual = []ManualPlay{}
	for rows.Next() {
		var r ManualPlay
		var recordID int64
		if err := rows.Scan(&recordID, &r.Date, &r.CreditedMs); err != nil {
			return err
		}
		r.ID = strconv.FormatInt(recordID, 10)
		if err := addPlayCredit(&p.ManualMs, r.CreditedMs); err != nil {
			return err
		}
		p.Manual = append(p.Manual, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	p.TotalMs = p.SettledMs
	if err := addPlayCredit(&p.TotalMs, p.ManualMs); err != nil {
		return err
	}
	if p.HistoricalMs != nil {
		return addPlayCredit(&p.TotalMs, *p.HistoricalMs)
	}
	return nil
}
