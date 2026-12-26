ALTER TABLE auth_emails DROP COLUMN IF EXISTS invite_id;
DROP TABLE IF EXISTS invite_codes;
