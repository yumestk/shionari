package library

import "context"

func (l *Library) PlayTotal(ctx context.Context, workID string) (int64, error) {
	id, err := parseID(workID)
	if err != nil {
		return 0, err
	}
	var settled, manual, historical int64
	err = l.db.QueryRowContext(ctx, `
        SELECT
            COALESCE((SELECT SUM(p.credited_ms)
                      FROM play_sessions s JOIN play_spans p ON p.session_id = s.id
                      WHERE s.work_id = ?1 AND s.closed_at_utc_ms IS NOT NULL), 0),
            COALESCE((SELECT SUM(credited_ms) FROM manual_play_records WHERE work_id = ?1), 0),
            COALESCE((SELECT historical_play_ms FROM works WHERE id = ?1), 0)
    `, id).Scan(&settled, &manual, &historical)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, ms := range [...]int64{settled, manual, historical} {
		if err := addPlayCredit(&total, ms); err != nil {
			return 0, err
		}
	}
	return total, nil
}

func (l *Library) PlayTotals(ctx context.Context) (map[string]int64, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT work_id, SUM(ms) FROM (
        SELECT id AS work_id, COALESCE(historical_play_ms,0) AS ms FROM works
        UNION ALL SELECT work_id, credited_ms FROM manual_play_records
        UNION ALL SELECT s.work_id, p.credited_ms FROM play_sessions s
            JOIN play_spans p ON p.session_id=s.id WHERE s.closed_at_utc_ms IS NOT NULL
    ) GROUP BY work_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	totals := make(map[string]int64)
	for rows.Next() {
		var id string
		var ms, total int64
		if err := rows.Scan(&id, &ms); err != nil {
			return nil, err
		}
		if err := addPlayCredit(&total, ms); err != nil {
			return nil, err
		}
		totals[id] = total
	}
	return totals, rows.Err()
}
