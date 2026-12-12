-- 0001_init: users, connections, raw payloads, the core layer, nights and recommendations.
--
-- Conventions (from the architecture doc):
--   * Every timestamp is timestamptz and stored in UTC. The user's time zone at that
--     moment is kept alongside in a `tz` column (IANA name such as "America/Toronto",
--     or a fixed offset such as "-05:00" when that is all the provider gives).
--   * Core rows are one per real-world event and carry `source` and `source_id`.
--     Writers upsert on (user_id, source, source_id), so every fetch is safe to run twice.
--   * Deleting a user deletes everything that belongs to them (ON DELETE CASCADE).

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------------------
-- Supporting tables
-- ---------------------------------------------------------------------------

CREATE TABLE users (
    id                          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    display_name                text        NOT NULL DEFAULT '',
    timezone                    text        NOT NULL DEFAULT 'UTC',
    -- Minutes needed between waking and the first commitment of the day.
    prep_minutes                integer     NOT NULL DEFAULT 60  CHECK (prep_minutes BETWEEN 0 AND 600),
    -- Used by the rules engine until there are enough rested nights to measure it.
    default_sleep_need_minutes  integer     NOT NULL DEFAULT 480 CHECK (default_sleep_need_minutes BETWEEN 180 AND 900),
    -- Free-form settings (manual work hours, buffers, notification prefs, ...).
    settings                    jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(settings) = 'object'),
    created_at                  timestamptz NOT NULL DEFAULT now(),
    updated_at                  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE connections (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider            text        NOT NULL CHECK (provider IN ('oura', 'whoop', 'gcal', 'msgraph')),
    status              text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'error', 'revoked')),
    external_user_id    text,
    scopes              text[]      NOT NULL DEFAULT '{}',
    -- AES-GCM ciphertext, written only by internal/auth. Never returned by the API or logged.
    access_token_enc    bytea,
    refresh_token_enc   bytea,
    token_expires_at    timestamptz,
    last_synced_at      timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, provider)
);

-- ---------------------------------------------------------------------------
-- Raw layer: exact copy of every provider response. Append-only.
-- ---------------------------------------------------------------------------

CREATE TABLE raw_payloads (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider        text        NOT NULL,
    resource_type   text        NOT NULL,
    external_id     text,
    fetched_at      timestamptz NOT NULL DEFAULT now(),
    body            jsonb       NOT NULL,
    content_hash    text        NOT NULL,
    trace_id        text
);
CREATE INDEX raw_payloads_lookup_idx ON raw_payloads (user_id, provider, resource_type, external_id);

CREATE FUNCTION raw_payloads_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'raw_payloads is append-only';
END;
$$ LANGUAGE plpgsql;

-- Updates are refused. Deletes stay possible so account deletion can cascade.
CREATE TRIGGER raw_payloads_no_update BEFORE UPDATE ON raw_payloads
    FOR EACH ROW EXECUTE FUNCTION raw_payloads_append_only();

-- ---------------------------------------------------------------------------
-- Core layer
-- ---------------------------------------------------------------------------

CREATE TABLE sleep_sessions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source              text        NOT NULL CHECK (source IN ('oura', 'whoop', 'manual')),
    source_id           text        NOT NULL,
    -- The day the provider assigns to this sleep (Oura's 18:00-to-18:00 rule).
    day                 date        NOT NULL,
    start_at            timestamptz NOT NULL,
    end_at              timestamptz NOT NULL,
    tz                  text        NOT NULL,
    sleep_type          text,       -- provider's label, e.g. long_sleep, sleep, late_nap, rest
    total_sleep_seconds integer     CHECK (total_sleep_seconds >= 0),
    deep_seconds        integer     CHECK (deep_seconds >= 0),
    rem_seconds         integer     CHECK (rem_seconds >= 0),
    light_seconds       integer     CHECK (light_seconds >= 0),
    awake_seconds       integer     CHECK (awake_seconds >= 0),
    latency_seconds     integer     CHECK (latency_seconds >= 0),
    efficiency          integer     CHECK (efficiency BETWEEN 0 AND 100),
    avg_hrv_ms          double precision CHECK (avg_hrv_ms >= 0),
    lowest_heart_rate   integer     CHECK (lowest_heart_rate > 0),
    avg_heart_rate      double precision CHECK (avg_heart_rate > 0),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, source, source_id),
    CHECK (end_at > start_at)
);
CREATE INDEX sleep_sessions_user_start_idx ON sleep_sessions (user_id, start_at);
CREATE INDEX sleep_sessions_user_day_idx   ON sleep_sessions (user_id, day);

CREATE TABLE workouts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source          text        NOT NULL CHECK (source IN ('oura', 'whoop', 'strava', 'manual')),
    source_id       text        NOT NULL,
    sport           text        NOT NULL,
    start_at        timestamptz NOT NULL,
    end_at          timestamptz NOT NULL,
    tz              text        NOT NULL,
    intensity       text,               -- provider's label where given (Oura: easy, moderate, hard)
    strain          double precision CHECK (strain >= 0),   -- Whoop day/workout strain, 0 to 21
    avg_heart_rate  integer     CHECK (avg_heart_rate > 0),
    max_heart_rate  integer     CHECK (max_heart_rate > 0),
    energy_kcal     double precision CHECK (energy_kcal >= 0),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, source, source_id),
    CHECK (end_at > start_at)
);
CREATE INDEX workouts_user_start_idx ON workouts (user_id, start_at);

-- Links duplicate copies of one real workout to its canonical (most detailed) copy.
-- Written by the reconciler; copies are linked, never deleted.
CREATE TABLE workout_links (
    linked_workout_id    uuid PRIMARY KEY REFERENCES workouts (id) ON DELETE CASCADE,
    canonical_workout_id uuid        NOT NULL REFERENCES workouts (id) ON DELETE CASCADE,
    overlap_fraction     double precision CHECK (overlap_fraction BETWEEN 0 AND 1),
    created_at           timestamptz NOT NULL DEFAULT now(),
    CHECK (linked_workout_id <> canonical_workout_id)
);
CREATE INDEX workout_links_canonical_idx ON workout_links (canonical_workout_id);

-- Busy times only. Titles, attendees and locations are never stored, by design.
CREATE TABLE busy_blocks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source      text        NOT NULL CHECK (source IN ('gcal', 'msgraph', 'manual')),
    source_id   text        NOT NULL,
    start_at    timestamptz NOT NULL,
    end_at      timestamptz NOT NULL,
    tz          text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, source, source_id),
    CHECK (end_at > start_at)
);
CREATE INDEX busy_blocks_user_start_idx ON busy_blocks (user_id, start_at);

CREATE TABLE daily_scores (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source          text        NOT NULL CHECK (source IN ('oura', 'whoop')),
    source_id       text        NOT NULL,
    day             date        NOT NULL,
    kind            text        NOT NULL CHECK (kind IN ('sleep', 'readiness', 'activity', 'recovery', 'strain')),
    score           double precision,
    -- e.g. Oura's 7 sleep-score contributors, keyed by name.
    contributors    jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(contributors) = 'object'),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, source, source_id)
);
CREATE INDEX daily_scores_user_day_idx ON daily_scores (user_id, day, kind);

CREATE TABLE manual_logs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Where the log came from. source_id is client-generated so a retried submit is a no-op.
    source      text        NOT NULL DEFAULT 'api' CHECK (source IN ('dashboard', 'notification', 'api')),
    source_id   text        NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('caffeine', 'alcohol', 'rested_rating', 'screen_cutoff', 'note')),
    -- When the thing happened (the coffee, the drink, the rating), not when it was logged.
    occurred_at timestamptz NOT NULL,
    tz          text        NOT NULL,
    -- caffeine: mg (optional); alcohol: units; rested_rating: 1 to 5.
    value       double precision,
    note        text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, source, source_id),
    CHECK (kind <> 'rested_rating' OR (value BETWEEN 1 AND 5 AND value = trunc(value))),
    CHECK (kind <> 'alcohol' OR value >= 0)
);
CREATE INDEX manual_logs_user_occurred_idx ON manual_logs (user_id, occurred_at);

-- ---------------------------------------------------------------------------
-- Labels layer (written by the Python worker)
-- ---------------------------------------------------------------------------

CREATE TABLE nights (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day             date        NOT NULL,
    main_sleep_id   uuid        REFERENCES sleep_sessions (id) ON DELETE SET NULL,
    label_version   text        NOT NULL,
    -- Label values keyed by name (see docs/label-spec.md once written). Missing stays missing.
    labels          jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(labels) = 'object'),
    -- Quality flags: ring_worn_fraction, tz_changed, has_nap, missing_sources, ...
    flags           jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(flags) = 'object'),
    computed_at     timestamptz NOT NULL DEFAULT now(),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, day)
);

-- ---------------------------------------------------------------------------
-- Output layer
-- ---------------------------------------------------------------------------

-- One row per plan run. A re-plan (e.g. after a calendar change) adds a row;
-- the latest row for a night is the current plan.
CREATE TABLE recommendations (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    night               date        NOT NULL,
    engine_version      text        NOT NULL,
    plan                jsonb       NOT NULL CHECK (jsonb_typeof(plan) = 'object'),
    confidence          text        CHECK (confidence IN ('low', 'moderate', 'high')),
    explanation         text,
    explanation_source  text        CHECK (explanation_source IN ('llm', 'template')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX recommendations_user_night_idx ON recommendations (user_id, night, created_at DESC);

-- ---------------------------------------------------------------------------
-- updated_at triggers
-- ---------------------------------------------------------------------------

CREATE TRIGGER users_updated_at           BEFORE UPDATE ON users           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER connections_updated_at     BEFORE UPDATE ON connections     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER sleep_sessions_updated_at  BEFORE UPDATE ON sleep_sessions  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER workouts_updated_at        BEFORE UPDATE ON workouts        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER busy_blocks_updated_at     BEFORE UPDATE ON busy_blocks     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER daily_scores_updated_at    BEFORE UPDATE ON daily_scores    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER manual_logs_updated_at     BEFORE UPDATE ON manual_logs     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER nights_updated_at          BEFORE UPDATE ON nights          FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER recommendations_updated_at BEFORE UPDATE ON recommendations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
