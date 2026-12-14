-- 0004_label_runs: one row per worker build of a person's nights (plans/oura-nights.md).
-- Written once and never updated, like sync_runs.
CREATE TABLE label_runs (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind            text        NOT NULL CHECK (kind IN ('full', 'recent')),
    label_version   text        NOT NULL,
    from_day        date        NOT NULL,
    to_day          date        NOT NULL CHECK (from_day <= to_day),
    outcome         text        NOT NULL CHECK (outcome IN ('ok', 'failed')),
    nights_written  integer     NOT NULL DEFAULT 0 CHECK (nights_written >= 0),
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NOT NULL
);
CREATE INDEX label_runs_user_idx ON label_runs (user_id, started_at DESC);
