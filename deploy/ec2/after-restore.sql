-- After a real restore, before the gateway starts (BACKUP.md). An old copy brings signed-out tokens
-- and used codes back to life, and nobody can tell which. This closes them all: everyone signs in
-- again, and open invites are made again. It deletes no row and changes no password.
-- Run with psql -v ON_ERROR_STOP=1, or a failure would look like success.
BEGIN;
UPDATE api_tokens SET revoked_at = now() WHERE revoked_at IS NULL;
UPDATE oauth_states SET expires_at = now() WHERE expires_at > now();
UPDATE auth_emails SET used_at = now() WHERE code_hash IS NOT NULL AND used_at IS NULL;
UPDATE invite_codes SET expires_at = now() WHERE used_at IS NULL AND expires_at > now();
COMMIT;
