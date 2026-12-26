-- One row count per table, to compare the Mac's database with the server's after the
-- move (DATA-MOVE.md). Counts only: no value is read. Run with psql -At -f rowcounts.sql.
SELECT 'schema_migrations', max(version)::text FROM schema_migrations
UNION ALL SELECT 'users', count(*)::text FROM users
UNION ALL SELECT 'user_logins', count(*)::text FROM user_logins
UNION ALL SELECT 'api_tokens', count(*)::text FROM api_tokens
UNION ALL SELECT 'connections', count(*)::text FROM connections
UNION ALL SELECT 'oauth_states', count(*)::text FROM oauth_states
UNION ALL SELECT 'raw_payloads', count(*)::text FROM raw_payloads
UNION ALL SELECT 'sleep_sessions', count(*)::text FROM sleep_sessions
UNION ALL SELECT 'workouts', count(*)::text FROM workouts
UNION ALL SELECT 'workout_links', count(*)::text FROM workout_links
UNION ALL SELECT 'busy_blocks', count(*)::text FROM busy_blocks
UNION ALL SELECT 'daily_scores', count(*)::text FROM daily_scores
UNION ALL SELECT 'manual_logs', count(*)::text FROM manual_logs
UNION ALL SELECT 'time_series', count(*)::text FROM time_series
UNION ALL SELECT 'sync_runs', count(*)::text FROM sync_runs
UNION ALL SELECT 'label_runs', count(*)::text FROM label_runs
UNION ALL SELECT 'nights', count(*)::text FROM nights
UNION ALL SELECT 'recommendations', count(*)::text FROM recommendations
UNION ALL SELECT 'auth_emails', count(*)::text FROM auth_emails
UNION ALL SELECT 'plan_runs', count(*)::text FROM plan_runs
UNION ALL SELECT 'plan_batch_requests', count(*)::text FROM plan_batch_requests;
