-- 0008_gcal_sync: Google Calendar runs in sync_runs (plans/day-plan.md, phase 1).
-- A calendar run reads one fixed window, so it has its own kind.
ALTER TABLE sync_runs DROP CONSTRAINT sync_runs_kind_check;
ALTER TABLE sync_runs ADD CONSTRAINT sync_runs_kind_check CHECK (kind IN ('import', 'daily', 'hourly', 'window'));
