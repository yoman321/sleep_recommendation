DROP VIEW IF EXISTS provider_documents;
DROP TABLE IF EXISTS time_series;
ALTER TABLE connections DROP COLUMN IF EXISTS missing_scopes;
DROP TABLE IF EXISTS oauth_states;
