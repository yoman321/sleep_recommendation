-- Calendar runs are a log only; they go with the kind that allowed them.
DELETE FROM sync_runs WHERE kind = 'window';
ALTER TABLE sync_runs DROP CONSTRAINT sync_runs_kind_check;
ALTER TABLE sync_runs ADD CONSTRAINT sync_runs_kind_check CHECK (kind IN ('import', 'daily', 'hourly'));
