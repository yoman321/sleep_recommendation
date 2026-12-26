-- 0012_invite_codes: sign-up by invite code (plans/public-api.md, D7).
-- Codes are kept only as SHA-256 of their 16 characters, made and listed by
-- the CLI only. Not mounted, and no route returns a row. Not user-owned, so
-- no cascade: used_by goes null when that user is deleted. Additive: no row
-- changes.
CREATE TABLE invite_codes (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    code_hash   bytea       NOT NULL UNIQUE CHECK (octet_length(code_hash) = 32),
    expires_at  timestamptz NOT NULL,  -- a revoke sets it to now()
    used_at     timestamptz,
    used_by     uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER invite_codes_updated_at BEFORE UPDATE ON invite_codes FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The invite a sign-up row came with, so verify can use it up (verify's body
-- holds the email code, not the invite code). Nullable with no default: no
-- table rewrite.
ALTER TABLE auth_emails ADD COLUMN invite_id uuid REFERENCES invite_codes (id) ON DELETE SET NULL;
