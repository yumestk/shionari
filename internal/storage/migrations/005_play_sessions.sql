CREATE TABLE play_sessions (
    id TEXT PRIMARY KEY NOT NULL,
    work_id INTEGER NOT NULL REFERENCES works(id) ON DELETE CASCADE,
    launch_token TEXT NOT NULL,
    owner_pid INTEGER NOT NULL CHECK(owner_pid > 0),
    owner_created INTEGER NOT NULL CHECK(owner_created > 0),
    started_at_utc_ms INTEGER NOT NULL,
    last_confirmed_at_utc_ms INTEGER NOT NULL,
    closed_at_utc_ms INTEGER,
    end_reason TEXT CHECK(end_reason IN ('job_empty','manager_closed','interrupted','user_confirmed')),
    revision INTEGER NOT NULL DEFAULT 0 CHECK(revision >= 0),
    CHECK((closed_at_utc_ms IS NULL) = (end_reason IS NULL))
) STRICT;
CREATE UNIQUE INDEX play_sessions_one_open ON play_sessions(work_id) WHERE closed_at_utc_ms IS NULL;
CREATE INDEX play_sessions_history ON play_sessions(work_id, started_at_utc_ms DESC);
CREATE INDEX play_sessions_open_token ON play_sessions(launch_token) WHERE closed_at_utc_ms IS NULL;

CREATE TABLE play_spans (
    session_id TEXT NOT NULL REFERENCES play_sessions(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL CHECK(sequence > 0),
    start_utc_ms INTEGER NOT NULL,
    credited_ms INTEGER NOT NULL CHECK(credited_ms > 0),
    PRIMARY KEY(session_id, sequence)
) STRICT;

CREATE TRIGGER launches_require_play_settlement BEFORE DELETE ON launches
WHEN EXISTS (
    SELECT 1 FROM play_sessions WHERE launch_token=OLD.token AND closed_at_utc_ms IS NULL
)
BEGIN
    SELECT RAISE(ABORT, 'launch has an open play session');
END;
