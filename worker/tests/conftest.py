"""Shared pytest fixtures for the worker.

Database tests use TEST_DATABASE_URL and skip when it is unset, as the Go
tests do. `make test-full` sets it and applies migrations first.
"""

import os
import uuid

import psycopg
import pytest


def test_database_url():
    return os.environ.get("TEST_DATABASE_URL", "")


@pytest.fixture
def db_url():
    url = test_database_url()
    if not url:
        pytest.skip("TEST_DATABASE_URL not set; skipping database tests")
    return url


@pytest.fixture
def admin(db_url):
    """A plain autocommit connection for seeding and checking."""
    conn = psycopg.connect(db_url, autocommit=True)
    conn.execute("SET TimeZone = 'UTC'")
    yield conn
    conn.close()


@pytest.fixture
def make_user(admin):
    """Make users on demand; every one is deleted when the test ends."""
    made = []

    def make(timezone="America/Toronto", display_name="", token=True):
        uid = uuid.uuid4()
        admin.execute(
            "INSERT INTO users (id, timezone, display_name) VALUES (%s, %s, %s)",
            (uid, timezone, display_name),
        )
        if token:
            # A fresh token: the person is active (plans/worker-scale.md, Design 1).
            admin.execute("INSERT INTO api_tokens (user_id, token_hash) VALUES (%s, %s)", (uid, os.urandom(32)))
        made.append(uid)
        return uid

    yield make
    for uid in made:
        admin.execute("DELETE FROM users WHERE id = %s", (uid,))
