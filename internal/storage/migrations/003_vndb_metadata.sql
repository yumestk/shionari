ALTER TABLE works ADD COLUMN vndb_id TEXT;
ALTER TABLE works ADD COLUMN vndb_original_title TEXT NOT NULL DEFAULT '';
ALTER TABLE works ADD COLUMN vndb_aliases TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(vndb_aliases));
ALTER TABLE works ADD COLUMN vndb_developers TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(vndb_developers));
ALTER TABLE works ADD COLUMN vndb_released TEXT NOT NULL DEFAULT '';
