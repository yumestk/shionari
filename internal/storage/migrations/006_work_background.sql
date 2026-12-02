ALTER TABLE works ADD COLUMN background_ref TEXT;
CREATE INDEX works_background_ref_lookup ON works(background_ref) WHERE background_ref IS NOT NULL;
