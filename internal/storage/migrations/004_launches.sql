CREATE TABLE launches (
    work_id INTEGER PRIMARY KEY REFERENCES works(id) ON DELETE RESTRICT,
    token TEXT NOT NULL UNIQUE CHECK(length(token) = 32 AND token NOT GLOB '*[^0-9a-f]*'),
    phase TEXT NOT NULL CHECK(phase IN ('starting','assigned','running','blocked')),
    owner_pid INTEGER NOT NULL CHECK(owner_pid > 0),
    owner_created INTEGER NOT NULL CHECK(owner_created > 0),
    root_pid INTEGER NOT NULL DEFAULT 0,
    root_created INTEGER NOT NULL DEFAULT 0,
    CHECK((root_pid = 0 AND root_created = 0) OR (root_pid > 0 AND root_created > 0)),
    CHECK(phase NOT IN ('assigned','running') OR root_pid > 0)
) STRICT;
