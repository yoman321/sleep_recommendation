-- 0006_api_tokens: API tokens (plans/api-auth.md). Only the SHA-256 hash of a
-- token is kept; the token itself is shown once, by `gateway token create`.
-- A token expires 90 days after created_at (checked in queries, not a column).
CREATE TABLE api_tokens (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text        NOT NULL DEFAULT '',          -- a label, e.g. "laptop"
    token_hash  bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id);
CREATE TRIGGER api_tokens_updated_at BEFORE UPDATE ON api_tokens FOR EACH ROW EXECUTE FUNCTION set_updated_at();
