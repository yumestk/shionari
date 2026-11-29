CREATE TABLE works (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    title             TEXT NOT NULL CHECK (length(trim(title)) > 0 AND instr(title, char(0)) = 0),
    created_at_utc_ms INTEGER NOT NULL CHECK (created_at_utc_ms >= 0)
) STRICT;

CREATE TABLE launch_configs (
    work_id  INTEGER NOT NULL PRIMARY KEY
             REFERENCES works(id) ON DELETE CASCADE,
    exe_path TEXT NOT NULL CHECK (length(trim(exe_path)) > 0 AND instr(exe_path, char(0)) = 0)
) STRICT;
