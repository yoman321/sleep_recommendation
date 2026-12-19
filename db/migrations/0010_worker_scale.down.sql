DROP TABLE IF EXISTS plan_batch_requests;
ALTER TABLE plan_runs DROP COLUMN IF EXISTS replan_hash;
ALTER TABLE api_tokens DROP COLUMN IF EXISTS last_used_at;
