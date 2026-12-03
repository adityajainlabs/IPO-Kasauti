from __future__ import annotations

import logging

from fastapi import FastAPI

from app.api.v1.router import API_V1_PREFIX
from app.main import create_app


def test_create_app_returns_fastapi_without_database(make_settings):
    app = create_app(make_settings())
    assert isinstance(app, FastAPI)
    assert app.state.db_engine is None
    assert app.state.session_factory is None
    paths = set(app.openapi()["paths"])
    assert {"/health", "/health/ready"} <= paths


def test_create_app_builds_engine_without_connecting(make_settings):
    # Port 1 is closed: if the factory connected eagerly, this would fail.
    app = create_app(make_settings(database_url="postgresql://api_reader:x@127.0.0.1:1/postgres"))
    assert app.state.db_engine is not None
    assert app.state.session_factory is not None


def test_api_v1_prefix_is_mounted_and_unknown_routes_use_error_envelope(client):
    response = client.get(f"{API_V1_PREFIX}/does-not-exist")
    assert response.status_code == 404
    assert response.json()["error"]["code"] == "not_found"


def test_docs_disabled_in_production(make_client):
    client = make_client(
        app_env="production",
        database_url="postgresql://ipo_api:x@h.example.com:6543/postgres?sslmode=require",
    )
    assert client.get("/docs").status_code == 404
    assert client.get("/openapi.json").status_code == 404


def test_docs_enabled_outside_production(client):
    assert client.get("/openapi.json").status_code == 200


def test_request_id_is_generated_and_returned(client):
    response = client.get("/health")
    request_id = response.headers["X-Request-ID"]
    assert len(request_id) == 32
    assert response.headers["X-Content-Type-Options"] == "nosniff"


def test_valid_incoming_request_id_is_kept(client):
    response = client.get("/health", headers={"X-Request-ID": "abc-123.DEF_4"})
    assert response.headers["X-Request-ID"] == "abc-123.DEF_4"


def test_invalid_incoming_request_id_is_replaced(client):
    response = client.get("/health", headers={"X-Request-ID": "bad id\twith spaces" + "x" * 80})
    assert response.headers["X-Request-ID"] != "bad id"
    assert len(response.headers["X-Request-ID"]) == 32


def test_access_log_has_path_but_never_query_string(client, caplog):
    with caplog.at_level(logging.INFO, logger="app.access"):
        client.get("/health?pan=ABCDE1234F")
    messages = [r.getMessage() for r in caplog.records if r.name == "app.access"]
    assert any("GET /health 200" in m for m in messages)
    assert not any("ABCDE1234F" in r.getMessage() for r in caplog.records)
    assert logging.getLogger("uvicorn.access").disabled
    # httpx logs full URLs (query string included) at INFO; outbound calls must not leak them.
    assert logging.getLogger("httpx").level == logging.WARNING
    assert logging.getLogger("httpx2").level == logging.WARNING


def test_no_cors_headers_when_origins_not_configured(client):
    response = client.get("/health", headers={"Origin": "https://evil.example.com"})
    assert "access-control-allow-origin" not in response.headers


def test_cors_allows_only_configured_origins(make_client):
    client = make_client(cors_allow_origins="https://app.example.com")
    allowed = client.options(
        "/health",
        headers={"Origin": "https://app.example.com", "Access-Control-Request-Method": "GET"},
    )
    assert allowed.status_code == 200
    assert allowed.headers["access-control-allow-origin"] == "https://app.example.com"

    denied = client.options(
        "/health",
        headers={"Origin": "https://evil.example.com", "Access-Control-Request-Method": "GET"},
    )
    assert denied.status_code == 400
    assert "access-control-allow-origin" not in denied.headers

    simple = client.get("/health", headers={"Origin": "https://app.example.com"})
    assert simple.headers["access-control-allow-origin"] == "https://app.example.com"
    assert "X-Request-ID" in simple.headers["access-control-expose-headers"]
