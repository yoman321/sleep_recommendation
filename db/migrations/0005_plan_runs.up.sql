-- 0005_plan_runs: one row per attempt to make a person's plan for one night (plans/sleep-plan.md).
-- Written once and never updated, like sync_runs and label_runs.
CREATE TABLE plan_runs (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    night           date        NOT NULL,
    outcome         text        NOT NULL CHECK (outcome IN ('ok', 'skipped', 'failed')),
    reason          text        CHECK (reason IN ('not_enough_nights', 'rule_plan_failed_checks', 'error')),
    engine_version  text,
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NOT NULL,
    CHECK ((outcome = 'ok') = (reason IS NULL))
);
CREATE INDEX plan_runs_user_night_idx ON plan_runs (user_id, night, started_at DESC);
