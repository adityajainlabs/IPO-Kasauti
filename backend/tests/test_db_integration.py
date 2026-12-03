"""Real PostgreSQL checks. Skipped unless TEST_DATABASE_URL is set.

Point it at a local or disposable database, never production.
"""

from __future__ import annotations

import os

import pytest
from sqlalchemy import text

from app.db.session import create_db_engine

pytestmark = pytest.mark.integration

TEST_DATABASE_URL = os.environ.get("TEST_DATABASE_URL")
requires_db = pytest.mark.skipif(not TEST_DATABASE_URL, reason="TEST_DATABASE_URL not set")


@requires_db
def test_readiness_against_real_postgres(make_client):
    client = make_client(database_url=TEST_DATABASE_URL)
    response = client.get("/health/ready")
    assert response.status_code == 200, response.text
    assert response.json() == {"data": {"status": "ready", "checks": {"database": "ok"}}}


@requires_db
def test_session_round_trip_with_prepare_threshold_disabled(make_settings):
    engine = create_db_engine(make_settings(database_url=TEST_DATABASE_URL))
    try:
        with engine.connect() as conn:
            # Repeat past psycopg's default prepare threshold (5) to exercise the pooler-safe setting.
            for _ in range(8):
                assert conn.execute(text("SELECT 1")).scalar_one() == 1
            assert conn.execute(text("SHOW application_name")).scalar_one() == "ipo-kasauti-api"
    finally:
        engine.dispose()
