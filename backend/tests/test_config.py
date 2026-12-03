from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.core.config import Environment, Settings, get_settings

SECRET = "pw-should-never-leak"


def test_defaults_without_any_environment():
    settings = Settings()
    assert settings.app_env is Environment.DEVELOPMENT
    assert settings.database_url is None
    assert settings.cors_allow_origins == []
    assert settings.log_format == "text"
    assert settings.docs_are_enabled


def test_reads_process_environment(monkeypatch):
    monkeypatch.setenv("APP_ENV", "test")
    monkeypatch.setenv("LOG_LEVEL", "DEBUG")
    monkeypatch.setenv("CORS_ALLOW_ORIGINS", "https://a.example.com, http://localhost:3000")
    monkeypatch.setenv("DB_POOL_SIZE", "7")
    settings = get_settings()
    assert settings.app_env is Environment.TEST
    assert settings.log_level == "DEBUG"
    assert settings.cors_allow_origins == ["https://a.example.com", "http://localhost:3000"]
    assert settings.db_pool_size == 7


def test_empty_values_mean_unset(monkeypatch):
    monkeypatch.setenv("DATABASE_URL", "")
    monkeypatch.setenv("CORS_ALLOW_ORIGINS", "")
    settings = Settings()
    assert settings.database_url is None
    assert settings.cors_allow_origins == []


@pytest.mark.parametrize("origin", ["example.com", "https://example.com/path", "ftp://example.com"])
def test_rejects_malformed_cors_origin(origin):
    with pytest.raises(ValidationError):
        Settings(cors_allow_origins=origin)


@pytest.mark.parametrize("scheme", ["postgres", "postgresql", "postgresql+psycopg"])
def test_database_url_is_normalised_to_psycopg3(scheme):
    settings = Settings(database_url=f"{scheme}://api_reader:{SECRET}@db.local:5432/postgres")
    url = settings.database_url_object
    assert url is not None
    assert url.drivername == "postgresql+psycopg"
    assert url.password == SECRET
    assert SECRET not in repr(settings) and SECRET not in str(settings.database_url)


@pytest.mark.parametrize("bad", [
    f"mysql://u:{SECRET}@h/db",
    f"postgresql+psycopg2://u:{SECRET}@h/db",
    f"postgresql://u:{SECRET}@/db",
    f"not a url {SECRET}",
])
def test_invalid_database_url_is_rejected_without_echoing_it(bad):
    with pytest.raises(ValidationError) as info:
        Settings(database_url=bad)
    assert SECRET not in str(info.value)


def test_settings_do_not_require_database_locally():
    assert Settings(app_env="development").database_url is None


def _deployed(**overrides):
    values = {
        "app_env": "production",
        "database_url": f"postgresql://ipo_api.abcdef:{SECRET}@pooler.example.com:6543/postgres?sslmode=require",
    }
    values.update(overrides)
    return Settings(**values)


def test_valid_production_settings():
    settings = _deployed()
    assert settings.is_deployed
    assert not settings.docs_are_enabled


@pytest.mark.parametrize("env", ["staging", "production"])
def test_deployed_requires_database_url(env):
    with pytest.raises(ValidationError, match="DATABASE_URL is required"):
        _deployed(app_env=env, database_url=None)


@pytest.mark.parametrize(
    "user", ["postgres", "postgres.abcdef", "service_role", "supabase_admin", "authenticator"]
)
def test_deployed_refuses_privileged_database_role(user):
    with pytest.raises(ValidationError, match="restricted API role") as info:
        _deployed(database_url=f"postgresql://{user}:{SECRET}@h.example.com:6543/postgres?sslmode=require")
    assert SECRET not in str(info.value)


@pytest.mark.parametrize("query", ["", "?sslmode=disable", "?sslmode=prefer"])
def test_deployed_requires_tls(query):
    with pytest.raises(ValidationError, match="sslmode"):
        _deployed(database_url=f"postgresql://ipo_api:{SECRET}@h.example.com:6543/postgres{query}")


def test_deployed_refuses_wildcard_cors():
    with pytest.raises(ValidationError, match="CORS"):
        _deployed(cors_allow_origins="*")


def test_docs_flag_overrides_environment_default():
    assert _deployed(docs_enabled=True).docs_are_enabled
    assert not Settings(app_env="development", docs_enabled=False).docs_are_enabled
