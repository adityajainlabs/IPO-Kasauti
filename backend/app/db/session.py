"""Engine, session factory and the request-scoped session dependency (sync SQLAlchemy + psycopg 3).

Endpoints that use the database are plain ``def`` functions; FastAPI runs them in its threadpool,
so a blocking query never blocks the event loop.
"""

from __future__ import annotations

import logging
from collections.abc import Iterator
from typing import Annotated

from fastapi import Depends, Request
from sqlalchemy import Engine, create_engine, text
from sqlalchemy.exc import SQLAlchemyError
from sqlalchemy.orm import Session, sessionmaker

from app.core.config import Settings
from app.core.exceptions import DatabaseNotConfiguredError, DatabaseUnavailableError

logger = logging.getLogger(__name__)

APPLICATION_NAME = "ipo-kasauti-api"


def create_db_engine(settings: Settings) -> Engine:
    """Build the engine. Does not connect: the first connection is made on first use."""
    if settings.database_url is None:
        raise DatabaseNotConfiguredError()
    return create_engine(
        settings.database_url.get_secret_value(),
        pool_size=settings.db_pool_size,
        max_overflow=settings.db_max_overflow,
        pool_timeout=settings.db_pool_timeout_seconds,
        pool_pre_ping=True,
        pool_recycle=1800,
        # Keep bound parameter values out of exception messages and logs.
        hide_parameters=True,
        connect_args={
            "connect_timeout": settings.db_connect_timeout_seconds,
            "application_name": APPLICATION_NAME,
            # Supabase's transaction-mode pooler cannot keep prepared statements across
            # transactions; disable psycopg's automatic preparation.
            "prepare_threshold": None,
        },
    )


def create_session_factory(engine: Engine) -> sessionmaker[Session]:
    return sessionmaker(bind=engine, autoflush=False, expire_on_commit=False)


def check_database(engine: Engine) -> None:
    """Run a trivial query. Raises DatabaseUnavailableError without exposing driver details."""
    try:
        with engine.connect() as conn:
            conn.execute(text("SELECT 1"))
    except SQLAlchemyError as exc:
        # Driver messages can contain host/user names: log the type only.
        cause = getattr(exc, "orig", None) or exc
        logger.warning("database check failed: %s", type(cause).__name__)
        raise DatabaseUnavailableError() from None


def get_db_session(request: Request) -> Iterator[Session]:
    factory: sessionmaker[Session] | None = request.app.state.session_factory
    if factory is None:
        raise DatabaseNotConfiguredError()
    # Closing the session rolls back anything not explicitly committed.
    with factory() as session:
        yield session


DbSession = Annotated[Session, Depends(get_db_session)]
