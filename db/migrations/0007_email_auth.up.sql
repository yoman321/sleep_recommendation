-- 0007_email_auth: email and password sign-in (plans/email-auth.md).
-- Passwords are kept only as PBKDF2-HMAC-SHA256 keys, codes only as salted
-- SHA-256. Neither table is mounted as CRUD; the hash never sits on users.

-- One login per user. A user made by the CLI has none until `user set-email`.
CREATE TABLE user_logins (
    user_id        uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    email          text        NOT NULL UNIQUE CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 254),
    password_hash  bytea       CHECK (octet_length(password_hash) = 32),  -- null: no password yet
    password_salt  bytea       CHECK (octet_length(password_salt) = 16),
    password_iter  integer     CHECK (password_iter > 0),
    failed_logins  integer     NOT NULL DEFAULT 0 CHECK (failed_logins BETWEEN 0 AND 5),
    locked_until   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK ((password_hash IS NULL) = (password_salt IS NULL) AND (password_hash IS NULL) = (password_iter IS NULL))
);
CREATE TRIGGER user_logins_updated_at BEFORE UPDATE ON user_logins FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Every sign-in mail sent: a sign-up or reset code, or a notice. Also the
-- ledger the send limits count. Rows go after 24 hours, or with their user.
CREATE TABLE auth_emails (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text        NOT NULL CHECK (email = lower(email)),
    kind          text        NOT NULL CHECK (kind IN ('signup', 'reset', 'notice')),
    -- Set whenever the email has a login; null only for a pending sign-up or
    -- a notice to an address with no account.
    user_id       uuid        REFERENCES users (id) ON DELETE CASCADE,
    display_name  text,       -- sign-up only: what verify makes the user with
    timezone      text,
    code_hash     bytea       CHECK (octet_length(code_hash) = 32),
    code_salt     bytea       CHECK (octet_length(code_salt) = 16),
    tries         integer     NOT NULL DEFAULT 0 CHECK (tries BETWEEN 0 AND 5),
    expires_at    timestamptz,
    used_at       timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'notice') = (code_hash IS NULL) AND (code_hash IS NULL) = (code_salt IS NULL))
);
CREATE INDEX auth_emails_email_idx ON auth_emails (email, created_at);
CREATE INDEX auth_emails_user_idx ON auth_emails (user_id);
CREATE INDEX auth_emails_created_idx ON auth_emails (created_at);
CREATE TRIGGER auth_emails_updated_at BEFORE UPDATE ON auth_emails FOR EACH ROW EXECUTE FUNCTION set_updated_at();
