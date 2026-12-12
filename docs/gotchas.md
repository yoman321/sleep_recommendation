# Gotchas

Symptom → fix. Delete an entry once its cause is fixed.

- Homebrew Postgres exits with "postmaster became multithreaded during startup" → start it with `LC_ALL=en_US.UTF-8` in front (`LC_ALL=en_US.UTF-8 pg_ctl -D /opt/homebrew/var/postgresql@16 start`).
