"""Centralised, environment-based configuration.

Values come from process environment variables, then from ``backend/.env`` if present.
Nothing here has a secret default, and validation errors never echo input values
(``hide_input_in_errors``), so a malformed DATABASE_URL cannot leak its password into logs.
"""

from __future__ import annotations

from enum import StrEnum
from functools import lru_cache
from pathlib import Path
from typing import Annotated, Literal
from urllib.parse import urlsplit

from pydantic import Field, SecretStr, field_validator, model_validator
from pydantic_settings import BaseSettings, NoDecode, SettingsConfigDict
from sqlalchemy.engine import URL, make_url
from sqlalchemy.exc import ArgumentError

BACKEND_DIR = Path(__file__).resolve().parents[2]

DRIVER_NAME = "postgresql+psycopg"
_ACCEPTED_SCHEMES = {"postgres", "postgresql", "postgresql+psycopg"}

# Roles that must never be the API's database identity in a deployed environment.
# Supabase's pooler uses "<role>.<project-ref>" as the user name; the suffix is stripped first.
PRIVILEGED_DB_ROLES = frozenset(
    {"postgres", "supabase_admin", "service_role", "authenticator", "supabase_auth_admin",
     "supabase_storage_admin", "dashboard_user"}
)
_SECURE_SSLMODES = {"require", "verify-ca", "verify-full"}


class Environment(StrEnum):
    DEVELOPMENT = "development"
    TEST = "test"
    STAGING = "staging"
    PRODUCTION = "production"


def db_role_name(url: URL) -> str:
    return (url.username or "").split(".", 1)[0].lower()


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=BACKEND_DIR / ".env",
        env_file_encoding="utf-8",
        extra="ignore",
        hide_input_in_errors=True,
    )

    app_env: Environment = Environment.DEVELOPMENT
    log_level: Literal["DEBUG", "INFO", "WARNING", "ERROR"] = "INFO"
    log_format: Literal["text", "json"] = "text"
    # None = enabled everywhere except production.
    docs_enabled: bool | None = None

    # Comma-separated exact origins. Native Flutter apps do not use CORS; this is only for
    # browser clients (Flutter web, an admin page). Empty = CORS middleware not installed.
    cors_allow_origins: Annotated[list[str], NoDecode] = Field(default_factory=list)

    # Restricted backend role only. Never the Supabase service-role/secret key.
    database_url: SecretStr | None = None
    db_pool_size: int = Field(default=5, ge=1, le=50)
    db_max_overflow: int = Field(default=5, ge=0, le=50)
    db_pool_timeout_seconds: float = Field(default=10.0, gt=0, le=60)
    db_connect_timeout_seconds: int = Field(default=5, ge=1, le=60)

    @field_validator("cors_allow_origins", mode="before")
    @classmethod
    def _split_origins(cls, value: object) -> object:
        if isinstance(value, str):
            return [part.strip() for part in value.split(",") if part.strip()]
        return value

    @field_validator("cors_allow_origins")
    @classmethod
    def _check_origins(cls, origins: list[str]) -> list[str]:
        for origin in origins:
            if origin == "*":
                continue
            parts = urlsplit(origin)
            if parts.scheme not in ("http", "https") or not parts.netloc or parts.path or parts.query:
                raise ValueError("each CORS origin must look like https://host[:port] with no path")
        return origins

    @field_validator("database_url", mode="before")
    @classmethod
    def _normalise_database_url(cls, value: object) -> object:
        if isinstance(value, SecretStr):
            value = value.get_secret_value()
        if value is None or (isinstance(value, str) and not value.strip()):
            return None
        if not isinstance(value, str):
            raise ValueError("DATABASE_URL must be a string")
        try:
            url = make_url(value.strip())
        except ArgumentError:
            raise ValueError("DATABASE_URL is not a valid database URL") from None
        if url.drivername not in _ACCEPTED_SCHEMES:
            raise ValueError("DATABASE_URL must use postgresql:// or postgresql+psycopg://")
        if not url.host or not url.database or not url.username:
            raise ValueError("DATABASE_URL must include user, host and database name")
        return url.set(drivername=DRIVER_NAME).render_as_string(hide_password=False)

    @model_validator(mode="after")
    def _deployed_environment_rules(self) -> Settings:
        if not self.is_deployed:
            return self
        if "*" in self.cors_allow_origins:
            raise ValueError("CORS_ALLOW_ORIGINS='*' is not allowed in staging/production")
        if self.database_url is None:
            raise ValueError("DATABASE_URL is required in staging/production")
        url = self.database_url_object
        assert url is not None
        if db_role_name(url) in PRIVILEGED_DB_ROLES:
            raise ValueError("DATABASE_URL must use the restricted API role, not a privileged role")
        if url.query.get("sslmode") not in _SECURE_SSLMODES:
            raise ValueError("DATABASE_URL must set sslmode=require (or verify-ca/verify-full)")
        return self

    @property
    def is_deployed(self) -> bool:
        return self.app_env in (Environment.STAGING, Environment.PRODUCTION)

    @property
    def docs_are_enabled(self) -> bool:
        if self.docs_enabled is None:
            return self.app_env != Environment.PRODUCTION
        return self.docs_enabled

    @property
    def database_url_object(self) -> URL | None:
        if self.database_url is None:
            return None
        return make_url(self.database_url.get_secret_value())


@lru_cache
def get_settings() -> Settings:
    return Settings()
