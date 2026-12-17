ALTER TABLE works RENAME TO v9_works;
ALTER TABLE launch_configs RENAME TO v9_launch_configs;
ALTER TABLE appearance_preferences RENAME TO v9_appearance_preferences;
ALTER TABLE manual_play_records RENAME TO v9_manual_play_records;
ALTER TABLE launches RENAME TO v9_launches;
ALTER TABLE play_sessions RENAME TO v9_play_sessions;
ALTER TABLE play_spans RENAME TO v9_play_spans;

ALTER TABLE v9_launches ADD COLUMN stopped INTEGER NOT NULL DEFAULT 0 CHECK(stopped IN (0,1));
ALTER TABLE v9_launches ADD COLUMN epoch INTEGER NOT NULL DEFAULT 0 CHECK(epoch >= 0);
ALTER TABLE v9_launches ADD COLUMN floor_ms INTEGER NOT NULL DEFAULT 0 CHECK(floor_ms >= 0);
ALTER TABLE v9_launches ADD COLUMN target_pid INTEGER NOT NULL DEFAULT 0;
ALTER TABLE v9_launches ADD COLUMN target_created INTEGER NOT NULL DEFAULT 0;
ALTER TABLE v9_launches ADD COLUMN target_image TEXT NOT NULL DEFAULT '';
ALTER TABLE v9_launches ADD COLUMN target_scope TEXT NOT NULL DEFAULT '' CHECK(
    (target_pid = 0 AND target_created = 0 AND target_image = '' AND target_scope = '') OR
    (phase = 'running' AND epoch > 0 AND target_pid > 0 AND target_created > 0 AND target_image <> '' AND target_scope <> '')
);
CREATE UNIQUE INDEX v9_one_binding ON v9_launches(target_pid,target_created) WHERE target_pid > 0;
