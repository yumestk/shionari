package library

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Profile struct {
	TotalMs        int64           `json:"totalMs"`
	HistoricalMs   int64           `json:"historicalMs"`
	ManualMs       int64           `json:"manualMs"`
	Year           int             `json:"year"`
	CurrentYear    int             `json:"currentYear"`
	Today          string          `json:"today"`
	Years          []int           `json:"years"`
	WorkCount      int             `json:"workCount"`
	CompletedCount int             `json:"completedCount"`
	SettledMs      int64           `json:"settledMs"`
	ActiveDays     int             `json:"activeDays"`
	Days           []ProfileDay    `json:"days"`
	Recent         []ProfileRecent `json:"recent"`
}

type ProfileDay struct {
	ManualMs   int64            `json:"manualMs"`
	Date       string           `json:"date"`
	CreditedMs int64            `json:"creditedMs"`
	Works      []ProfileDayWork `json:"works"`
}

type ProfileDayWork struct {
	ManualMs   int64  `json:"manualMs"`
	WorkID     string `json:"workId"`
	Title      string `json:"title"`
	CreditedMs int64  `json:"creditedMs"`
}

type ProfileRecent struct {
	ManualDate       string  `json:"manualDate,omitempty"`
	SessionID        string  `json:"sessionId"`
	WorkID           string  `json:"workId"`
	Title            string  `json:"title"`
	CoverRef         *string `json:"coverRef"`
	ConfirmedAtUtcMs *int64  `json:"confirmedAtUtcMs"`
	CreditedMs       int64   `json:"creditedMs"`
}

// Profile aggregates persisted credit from a single read-only snapshot.
// now and the display zone are supplied by the caller.
func (l *Library) Profile(ctx context.Context, year int, zone *time.Location, now time.Time) (Profile, error) {
	return l.profile(ctx, year, zone, now, false)
}

func (l *Library) PersonalProfile(ctx context.Context, year int, zone *time.Location, now time.Time) (Profile, error) {
	return l.profile(ctx, year, zone, now, true)
}

type profileRead struct {
	*sql.Tx
	excludedIDs string
}

func (l *Library) profile(ctx context.Context, year int, zone *time.Location, now time.Time, personal bool) (Profile, error) {
	today := now.In(zone)
	if year == 0 {
		year = today.Year()
	}
	if year < 1 || year > 9999 {
		return Profile{}, InputError{Code: "INVALID_YEAR", Field: "year", Message: "请选择有效的游玩年份。"}
	}
	result := Profile{
		Year: year, CurrentYear: today.Year(), Today: today.Format(time.DateOnly),
		Days: []ProfileDay{}, Recent: []ProfileRecent{},
	}
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback()
	read := profileRead{Tx: tx, excludedIDs: "[]"}
	if personal {
		ids, err := coastSamples(ctx, tx)
		if err != nil {
			return Profile{}, err
		}
		read.excludedIDs = "[" + strings.Join(ids, ",") + "]"
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE progress='completed'),
        COALESCE(SUM(historical_play_ms),0) FROM works WHERE id NOT IN (SELECT value FROM json_each(?))`, read.excludedIDs).
		Scan(&result.WorkCount, &result.CompletedCount, &result.HistoricalMs); err != nil {
		return Profile{}, err
	}
	if err := result.readSpans(ctx, read, zone); err != nil {
		return Profile{}, err
	}
	if err := result.readRecent(ctx, read, zone); err != nil {
		return Profile{}, err
	}
	return result, tx.Commit()
}

type dayCredits struct {
	total, manual int64
	works         map[string]ProfileDayWork
}

func (p *Profile) readSpans(ctx context.Context, tx profileRead, zone *time.Location) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT w.id, w.title, p.start_utc_ms, p.credited_ms
		FROM play_sessions s JOIN play_spans p ON p.session_id=s.id
		JOIN works w ON w.id=s.work_id WHERE s.closed_at_utc_ms IS NOT NULL
		AND w.id NOT IN (SELECT value FROM json_each(?))
	`, tx.excludedIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	years := map[int]bool{p.CurrentYear: true}
	days := make(map[string]*dayCredits)
	for rows.Next() {
		var id int64
		var title string
		var start, ms int64
		if err := rows.Scan(&id, &title, &start, &ms); err != nil {
			return err
		}
		if start > math.MaxInt64-ms {
			return errors.New("play credit exceeds supported range")
		}
		if err := addPlayCredit(&p.SettledMs, ms); err != nil {
			return err
		}
		workID := strconv.FormatInt(id, 10)
		end := start + ms
		for at := start; at < end; {
			local := time.UnixMilli(at).In(zone)
			_, offset := local.Zone()
			_, transition := local.ZoneBounds()
			next := end
			if !transition.IsZero() && transition.UnixMilli() > at {
				next = min(next, transition.UnixMilli())
			}
			// Use civil midnight under the current offset and stop at offset
			// transitions first. A local 00:00 can be skipped or repeated.
			y, m, d := local.Date()
			boundary := time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Add(-time.Duration(offset) * time.Second)
			next = min(next, boundary.UnixMilli())
			if next <= at {
				return errors.New("play credit exceeds supported calendar dates")
			}
			years[y] = true
			if y == p.Year {
				creditDay(days, local.Format(time.DateOnly), workID, title, next-at, false)
			}
			at = next
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if err := p.readManualDays(ctx, tx, years, days); err != nil {
		return err
	}
	for y := range years {
		p.Years = append(p.Years, y)
	}
	slices.Sort(p.Years)
	slices.Reverse(p.Years)
	for date, bucket := range days {
		day := ProfileDay{Date: date, CreditedMs: bucket.total, ManualMs: bucket.manual}
		for _, work := range bucket.works {
			day.Works = append(day.Works, work)
		}
		sort.Slice(day.Works, func(i, j int) bool {
			a, b := day.Works[i], day.Works[j]
			if a.CreditedMs != b.CreditedMs {
				return a.CreditedMs > b.CreditedMs
			}
			return a.WorkID < b.WorkID
		})
		p.Days = append(p.Days, day)
	}
	sort.Slice(p.Days, func(i, j int) bool { return p.Days[i].Date < p.Days[j].Date })
	p.ActiveDays = len(p.Days)
	return nil
}

func creditDay(days map[string]*dayCredits, date, workID, title string, ms int64, manual bool) {
	if days[date] == nil {
		days[date] = &dayCredits{works: make(map[string]ProfileDayWork)}
	}
	bucket := days[date]
	credit := bucket.works[workID]
	credit.WorkID, credit.Title = workID, title
	credit.CreditedMs += ms
	bucket.total += ms
	if manual {
		credit.ManualMs += ms
		bucket.manual += ms
	}
	bucket.works[workID] = credit
}

func (p *Profile) readManualDays(ctx context.Context, tx profileRead, years map[int]bool, days map[string]*dayCredits) error {
	rows, err := tx.QueryContext(ctx, `SELECT m.played_date, m.credited_ms, w.id, w.title
		FROM manual_play_records m JOIN works w ON w.id=m.work_id
		WHERE w.id NOT IN (SELECT value FROM json_each(?))`, tx.excludedIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var date, title string
		var ms, id int64
		if err := rows.Scan(&date, &ms, &id, &title); err != nil {
			return err
		}
		if err := addPlayCredit(&p.ManualMs, ms); err != nil {
			return err
		}
		if !validCivilDate(date, false) {
			return errors.New("invalid manual play date")
		}
		year, _ := strconv.Atoi(date[:4])
		years[year] = true
		if year == p.Year {
			creditDay(days, date, strconv.FormatInt(id, 10), title, ms, true)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	p.TotalMs = p.SettledMs
	if err := addPlayCredit(&p.TotalMs, p.ManualMs); err != nil {
		return err
	}
	return addPlayCredit(&p.TotalMs, p.HistoricalMs)
}

func (p *Profile) readRecent(ctx context.Context, tx profileRead, zone *time.Location) error {
	rows, err := tx.QueryContext(ctx, `
		WITH recent AS (
			SELECT s.id, s.work_id, s.last_confirmed_at_utc_ms, s.rowid AS ordinal
			FROM play_sessions s WHERE s.closed_at_utc_ms IS NOT NULL
			AND s.work_id NOT IN (SELECT value FROM json_each(?))
			AND EXISTS (SELECT 1 FROM play_spans p WHERE p.session_id=s.id)
			ORDER BY s.last_confirmed_at_utc_ms DESC, s.rowid DESC LIMIT 5
		)
		SELECT r.id, w.id, w.title, w.cover_ref, r.last_confirmed_at_utc_ms, SUM(p.credited_ms)
		FROM recent r JOIN works w ON w.id=r.work_id JOIN play_spans p ON p.session_id=r.id
		GROUP BY r.id ORDER BY r.last_confirmed_at_utc_ms DESC, r.ordinal DESC
	`, tx.excludedIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item ProfileRecent
		var id int64
		if err := rows.Scan(&item.SessionID, &id, &item.Title, &item.CoverRef, &item.ConfirmedAtUtcMs, &item.CreditedMs); err != nil {
			return err
		}
		item.WorkID = strconv.FormatInt(id, 10)
		p.Recent = append(p.Recent, item)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	manual, err := tx.QueryContext(ctx, `SELECT m.id,w.id,w.title,w.cover_ref,m.played_date,m.credited_ms
		FROM manual_play_records m JOIN works w ON w.id=m.work_id
		WHERE w.id NOT IN (SELECT value FROM json_each(?)) ORDER BY m.played_date DESC,m.id DESC LIMIT 5`, tx.excludedIDs)
	if err != nil {
		return err
	}
	defer manual.Close()
	for manual.Next() {
		var item ProfileRecent
		var id, record int64
		if err := manual.Scan(&record, &id, &item.Title, &item.CoverRef, &item.ManualDate, &item.CreditedMs); err != nil {
			return err
		}
		item.WorkID, item.SessionID = strconv.FormatInt(id, 10), strconv.FormatInt(record, 10)
		p.Recent = append(p.Recent, item)
	}
	date := func(item ProfileRecent) string {
		if item.ManualDate != "" {
			return item.ManualDate
		}
		return time.UnixMilli(*item.ConfirmedAtUtcMs).In(zone).Format(time.DateOnly)
	}
	slices.SortStableFunc(p.Recent, func(a, b ProfileRecent) int { return cmp.Compare(date(b), date(a)) })
	p.Recent = p.Recent[:min(5, len(p.Recent))]
	return manual.Err()
}
