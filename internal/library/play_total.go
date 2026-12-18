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
