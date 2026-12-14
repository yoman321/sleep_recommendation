DROP TABLE IF EXISTS sync_runs;
ALTER TABLE connections DROP COLUMN IF EXISTS imported_at;
