-- One row count per table, and the newest migration, to compare two copies of the database
-- (DATA-MOVE.md, backup.sh, restore-check.sh). Counts only: no value is read. It lists the
-- tables itself, so a new one is never missed. Run with psql -X -q -At -F ' '.
SELECT 'newest_migration', coalesce(max(version)::text, 'none') FROM public.schema_migrations;
SELECT format('SELECT %L, count(*) FROM public.%I', tablename, tablename) FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename COLLATE "C" \gexec
