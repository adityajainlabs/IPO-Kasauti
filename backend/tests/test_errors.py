from __future__ import annotations

import logging

import pytest
from fastapi import APIRouter, Query
from sqlalchemy import text

from app.core.exceptions import AppError, NotFoundError
from app.db.session import DbSession
from app.main import create_app


class TeapotError(AppError):
    status_code = 418
    code = "teapot"
    message = "I am a teapot."


@pytest.fixture
def error_client(make_settings, make_client):
    router = APIRouter(prefix="/_test")

    @router.get("/not-found")
    def not_found() -> None:
        raise NotFoundError("IPO not found.")

    @router.get("/custom")
    def custom() -> None:
        raise TeapotError(details={"hint": "short and stout"})

    @router.get("/boom")
    def boom() -> None:
        raise RuntimeError("internal detail: secret-token-xyz")

    @router.get("/validate")
    def validate(limit: int = Query(ge=1, le=100)) -> dict[str, int]:
        return {"limit": limit}

    @router.get("/db")
    def uses_db(session: DbSession) -> dict[str, int]:
        return {"value": session.execute(text("SELECT 1")).scalar_one()}

    app = create_app(make_settings())
    app.include_router(router)
    return make_client(app=app)


def test_app_error_uses_envelope(error_client):
    response = error_client.get("/_test/not-found")
    assert response.status_code == 404
    body = response.json()
    assert body["error"]["code"] == "not_found"
    assert body["error"]["message"] == "IPO not found."
    assert body["error"]["request_id"] == response.headers["X-Request-ID"]


def test_custom_app_error_with_details(error_client):
    response = error_client.get("/_test/custom")
    assert response.status_code == 418
    assert response.json()["error"] == {
        "code": "teapot",
        "message": "I am a teapot.",
        "details": {"hint": "short and stout"},
        "request_id": response.headers["X-Request-ID"],
    }


def test_unknown_route(error_client):
    response = error_client.get("/nope")
    assert response.status_code == 404
    assert response.json()["error"]["code"] == "not_found"


def test_method_not_allowed(error_client):
    response = error_client.post("/health")
    assert response.status_code == 405
    assert response.json()["error"]["code"] == "method_not_allowed"


def test_validation_error_does_not_echo_input(error_client):
    response = error_client.get("/_test/validate", params={"limit": "ABCDE1234F"})
    assert response.status_code == 422
    error = response.json()["error"]
    assert error["code"] == "validation_error"
    assert error["details"][0]["loc"] == ["query", "limit"]
    assert set(error["details"][0]) == {"loc", "message", "type"}
    assert "ABCDE1234F" not in response.text


def test_unhandled_exception_returns_generic_500(error_client, caplog):
    with caplog.at_level(logging.ERROR, logger="app.error"):
        response = error_client.get("/_test/boom")
    assert response.status_code == 500
    error = response.json()["error"]
    assert error["code"] == "internal_error"
    assert "secret-token-xyz" not in response.text
    assert error["request_id"] == response.headers["X-Request-ID"]
    assert any(r.name == "app.error" and r.exc_info for r in caplog.records)


def test_unhandled_exception_still_has_cors_headers(make_settings, make_client):
    router = APIRouter()

    @router.get("/_boom")
    def boom() -> None:
        raise RuntimeError("x")

    app = create_app(make_settings(cors_allow_origins="https://app.example.com"))
    app.include_router(router)
    response = make_client(app=app).get("/_boom", headers={"Origin": "https://app.example.com"})
    assert response.status_code == 500
    assert response.headers["access-control-allow-origin"] == "https://app.example.com"


def test_db_dependency_returns_503_when_not_configured(error_client):
    response = error_client.get("/_test/db")
    assert response.status_code == 503
    assert response.json()["error"]["code"] == "database_not_configured"
