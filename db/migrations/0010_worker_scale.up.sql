-- 0010_worker_scale: plans/worker-scale.md.
-- When a token was last used, stamped at most once an hour. A person with no token used in
-- 14 days is inactive: no fetch, no night build, no plan. now() is one value for the whole
-- statement, so existing tokens get it without a table rewrite: 14 days of grace at deploy.
ALTER TABLE api_tokens ADD COLUMN last_used_at timestamptz NOT NULL DEFAULT now();

-- The hash a re-plan compares: busy blocks and last night only (Design 2). Null on old rows:
-- counted as "unchanged", so this deploy re-plans no one.
ALTER TABLE plan_runs ADD COLUMN replan_hash text;

-- A night's first plan sent in a Message Batch (Design 3). Worker-only, never mounted.
-- custom_id is random, never the user id. One row per person per night: a night batches once.
CREATE TABLE plan_batch_requests (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    night         date        NOT NULL,
    batch_id      text,
    custom_id     text        NOT NULL UNIQUE,
    plan_time     timestamptz NOT NULL,
    inputs_hash   text        NOT NULL,
    state         text        NOT NULL CHECK (state IN ('pending', 'used', 'superseded', 'failed', 'late', 'stale')),
    submitted_at  timestamptz,
    settled_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, night)
);
CREATE INDEX plan_batch_requests_pending_idx ON plan_batch_requests (batch_id) WHERE state = 'pending';
CREATE TRIGGER plan_batch_requests_updated_at BEFORE UPDATE ON plan_batch_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
