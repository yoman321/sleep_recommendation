-- 0011_demo_users: plans/demo-account.md, Design 3.
-- Demo users: made only by POST /v1/demo/start, deleted at the first clean-up after 24 h.
-- In no input, so the API cannot set it. A constant default adds the column with no
-- table rewrite on Postgres 16, and no row changes.
ALTER TABLE users ADD COLUMN is_demo boolean NOT NULL DEFAULT false;
