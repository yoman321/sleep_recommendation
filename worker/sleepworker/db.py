"""Database connections for the worker.

Every session runs in UTC, so timestamptz values read back as UTC, the same
rule the Go pool follows (gateway/internal/db/db.go).
"""

import psycopg


def connect(url: str) -> psycopg.Connection:
    conn = psycopg.connect(url, autocommit=True)
    conn.execute("SET TimeZone = 'UTC'")
    return conn
