"""sleepworker: the Python worker that turns stored Oura data into nights.

It reads the tables the Go gateway fills, builds one `nights` row per night
with labels, flags and 28-day baselines (plans/oura-nights.md), and logs each
build in `label_runs`. The gateway owns the schema and runs migrations; the
worker never does.
"""
