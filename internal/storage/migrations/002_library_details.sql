ALTER TABLE works ADD COLUMN synopsis TEXT NOT NULL DEFAULT '';
ALTER TABLE works ADD COLUMN progress TEXT NOT NULL DEFAULT 'unplayed'
    CHECK (progress IN ('unplayed', 'playing', 'completed', 'on_hold'));
ALTER TABLE works ADD COLUMN favorite INTEGER NOT NULL DEFAULT 0
    CHECK (favorite IN (0, 1));
ALTER TABLE works ADD COLUMN cover_ref TEXT;
CREATE UNIQUE INDEX works_cover_ref ON works (cover_ref) WHERE cover_ref IS NOT NULL;
