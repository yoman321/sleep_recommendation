-- 0009_plan_inputs: plans/day-plan.md, Design 2 "When": what a plan was made from, so a change re-plans.
-- SHA-256 of the busy blocks in the morning window, last night's row, prep_minutes and
-- the zone. Null on rows from before this migration: counted as "unchanged" (A6).
ALTER TABLE plan_runs ADD COLUMN inputs_hash text;
