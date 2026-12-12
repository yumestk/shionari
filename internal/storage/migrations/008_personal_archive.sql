ALTER TABLE works ADD COLUMN personal_rating INTEGER CHECK(personal_rating BETWEEN 0 AND 100);
ALTER TABLE works ADD COLUMN completed_date TEXT CHECK(
    length(completed_date) IN (4, 7, 10)
    AND substr(completed_date, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
    AND substr(completed_date, 1, 4) <> '0000'
    AND (length(completed_date)=4 OR substr(completed_date, 5, 3) GLOB '-[0-9][0-9]'
         AND substr(completed_date, 6, 2) BETWEEN '01' AND '12')
    AND (length(completed_date)<>10 OR strftime('%Y-%m-%d', completed_date, '+0 days') IS completed_date)
);
ALTER TABLE works ADD COLUMN historical_play_ms INTEGER CHECK(
    historical_play_ms BETWEEN 60000 AND 3600000000000 AND historical_play_ms % 60000 = 0
);

CREATE TABLE manual_play_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    work_id INTEGER NOT NULL REFERENCES works(id) ON DELETE CASCADE,
    played_date TEXT NOT NULL CHECK(length(played_date)=10 AND played_date >= '0001-01-01'
        AND strftime('%Y-%m-%d', played_date, '+0 days') IS played_date),
    credited_ms INTEGER NOT NULL CHECK(credited_ms BETWEEN 60000 AND 86400000 AND credited_ms % 60000 = 0)
) STRICT;
CREATE INDEX manual_play_by_work ON manual_play_records(work_id, played_date DESC, id DESC);
CREATE INDEX manual_play_by_date ON manual_play_records(played_date DESC, id DESC);
