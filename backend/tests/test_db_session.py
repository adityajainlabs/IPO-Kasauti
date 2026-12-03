from __future__ import annotations

import pytest

from app.core.exceptions import DatabaseNotConfiguredError, DatabaseUnavailableError
from app.db.base import Base
from app.db.session import APPLICATION_NAME, check_database, create_db_engine
from tests.conftest import UNREACHABLE_DB_URL


def test_engine_requires_configuration(make_settings):
    with pytest.raises(DatabaseNotConfiguredError):
        create_db_engine(make_settings())


def test_engine_configuration(make_settings, monkeypatch):
    captured = {}

    def fake_create_engine(url, **kwargs):
        captured["url"] = url
        captured.update(kwargs)
        return object()

    monkeypatch.setattr("app.db.session.create_engine", fake_create_engine)
    create_db_engine(make_settings(
        database_url="postgresql://api_reader:pw@db.local:6543/postgres",
        db_pool_size=3, db_max_overflow=2, db_pool_timeout_seconds=4, db_connect_timeout_seconds=6,
    ))
    assert captured["url"].startswith("postgresql+psycopg://")
    assert captured["pool_size"] == 3
    assert captured["max_overflow"] == 2
    assert captured["pool_timeout"] == 4
    assert captured["pool_pre_ping"] is True
    assert captured["hide_parameters"] is True
    assert captured["connect_args"] == {
        "connect_timeout": 6, "application_name": APPLICATION_NAME, "prepare_threshold": None,
    }


def test_real_engine_uses_psycopg3_driver(make_settings):
    engine = create_db_engine(make_settings(database_url=UNREACHABLE_DB_URL))
    try:
        assert engine.dialect.driver == "psycopg"
        assert engine.url.password == "not-a-real-password"
        assert "not-a-real-password" not in repr(engine)
    finally:
        engine.dispose()


def test_check_database_raises_clean_error_when_unreachable(make_settings):
    engine = create_db_engine(make_settings(database_url=UNREACHABLE_DB_URL, db_connect_timeout_seconds=2))
    try:
        with pytest.raises(DatabaseUnavailableError) as info:
            check_database(engine)
        assert info.value.__cause__ is None
        assert "not-a-real-password" not in str(info.value)
    finally:
        engine.dispose()


def test_base_declares_no_tables_yet():
    # Phase 1 defines no models; the schema is owned by supabase/migrations.
    assert Base.metadata.tables == {}
