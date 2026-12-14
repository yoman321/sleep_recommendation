"""Worker settings, read from the environment (the Makefile loads .env)."""

import os


def database_url() -> str:
    url = os.environ.get("DATABASE_URL", "")
    if not url:
        raise SystemExit("DATABASE_URL is not set")
    return url
