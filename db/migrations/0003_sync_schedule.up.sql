-- 0003_sync_schedule: the scheduled Oura sync's state (plans/oura-scheduled-sync.md).

-- When the scheduler's import was last kept for this connection. Null: the next run is an import.
-- Cleared by every connect, so a reconnect imports again (user, 2026-12-13).
ALTER TABLE connections ADD COLUMN imported_at timestamptz;

-- One row per scheduled run, written once and never updated.
CREATE TABLE sync_runs (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider      text        NOT NULL CHECK (provider IN ('oura', 'whoop', 'gcal', 'msgraph')),
    kind          text        NOT NULL CHECK (kind IN ('import', 'daily', 'hourly')),
    from_day      date        NOT NULL,
    to_day        date        NOT NULL CHECK (from_day <= to_day),
    outcome       text        NOT NULL CHECK (outcome IN ('ok', 'partial', 'failed', 'discarded')),
    failed_types  text[]      NOT NULL DEFAULT '{}',
    started_at    timestamptz NOT NULL,
    finished_at   timestamptz NOT NULL
);
CREATE INDEX sync_runs_user_idx ON sync_runs (user_id, provider, started_at DESC);
