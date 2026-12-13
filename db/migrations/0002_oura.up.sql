-- 0002_oura: OAuth states, refused scopes on connections, time-series samples,
-- and a view of the latest version of every provider document (plans/oura-ingest.md).

CREATE TABLE oauth_states (
    state          text PRIMARY KEY,           -- 32 random bytes, base64url
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider       text        NOT NULL CHECK (provider IN ('oura', 'whoop', 'gcal', 'msgraph')),
    code_verifier  text        NOT NULL,       -- PKCE verifier; useless without the code
    expires_at     timestamptz NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- Scopes Oura refused for this connection, learned from the token response or a "Missing Scopes" reply.
ALTER TABLE connections ADD COLUMN missing_scopes text[] NOT NULL DEFAULT '{}';

-- Samples with no provider id: heart rate, ring battery. One row per (metric, instant).
CREATE TABLE time_series (
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source      text        NOT NULL CHECK (source IN ('oura', 'whoop')),
    metric      text        NOT NULL CHECK (metric IN ('heart_rate', 'ring_battery')),
    ts          timestamptz NOT NULL,
    value       double precision NOT NULL,
    attrs       jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(attrs) = 'object'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, source, metric, ts)
);
CREATE TRIGGER time_series_updated_at BEFORE UPDATE ON time_series FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Latest version of every provider document, with the day it belongs to.
CREATE VIEW provider_documents AS
SELECT DISTINCT ON (user_id, provider, resource_type, external_id)
       user_id, provider, resource_type, external_id,
       COALESCE(body->>'day', body->>'start_day')::date AS day,
       body, fetched_at
FROM raw_payloads
WHERE external_id IS NOT NULL
ORDER BY user_id, provider, resource_type, external_id, fetched_at DESC, id DESC;
