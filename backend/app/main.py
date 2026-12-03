"""Application factory. Run with: ``uvicorn app.main:create_app --factory``."""

from __future__ import annotations

import logging
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

from app import __version__
from app.api import health
from app.api.v1.router import API_V1_PREFIX, api_router
from app.core.config import PRIVILEGED_DB_ROLES, Settings, db_role_name, get_settings
from app.core.exceptions import register_exception_handlers
from app.core.logging import configure_logging
from app.core.middleware import REQUEST_ID_HEADER, RequestContextMiddleware
from app.db.session import create_db_engine, create_session_factory

logger = logging.getLogger(__name__)


@asynccontextmanager
async def _lifespan(app: FastAPI) -> AsyncIterator[None]:
    yield
    if app.state.db_engine is not None:
        app.state.db_engine.dispose()


def create_app(settings: Settings | None = None) -> FastAPI:
    settings = settings or get_settings()
    configure_logging(settings.log_level, settings.log_format)

    docs = settings.docs_are_enabled
    app = FastAPI(
        title="IPO Kasauti API",
        version=__version__,
        docs_url="/docs" if docs else None,
        redoc_url=None,
        openapi_url="/openapi.json" if docs else None,
        lifespan=_lifespan,
    )
    app.state.settings = settings

    url = settings.database_url_object
    if url is None:
        app.state.db_engine = None
        app.state.session_factory = None
        logger.warning("DATABASE_URL is not set: database-backed endpoints will return 503")
    else:
        if db_role_name(url) in PRIVILEGED_DB_ROLES:
            # Refused outright in staging/production by Settings; tolerated locally.
            logger.warning("DATABASE_URL uses a privileged role; use the restricted API role")
        app.state.db_engine = create_db_engine(settings)
        app.state.session_factory = create_session_factory(app.state.db_engine)

    register_exception_handlers(app)
    app.include_router(health.router)
    app.include_router(api_router, prefix=API_V1_PREFIX)

    # Added first = inner. CORS is outermost so even 500 responses carry CORS headers.
    app.add_middleware(RequestContextMiddleware)
    if settings.cors_allow_origins:
        app.add_middleware(
            CORSMiddleware,
            allow_origins=settings.cors_allow_origins,
            allow_credentials=False,
            allow_methods=["GET"],
            allow_headers=["Accept", "Accept-Language", "Content-Type", REQUEST_ID_HEADER],
            expose_headers=[REQUEST_ID_HEADER],
            max_age=600,
        )

    logger.info("app started env=%s docs=%s", settings.app_env.value, docs)
    return app
