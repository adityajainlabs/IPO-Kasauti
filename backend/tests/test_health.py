"""Health endpoint tests.

Everything here runs without a real PostgreSQL: the "ok" readiness path uses a fake engine, and
the "unavailable" path uses a real psycopg connection attempt to a closed local port.
Real-database verification lives in test_db_integration.py.
"""

from __future__ import annotations

from contextlib import contextmanager

from tests.conftest import UNREACHABLE_DB_URL


def test_liveness(client):
    response = client.get("/health")
    assert response.status_code == 200
    assert response.json() == {"data": {"status": "ok"}}


def test_liveness_does_not_touch_database(make_client):
    client = make_client(database_url=UNREACHABLE_DB_URL)
    assert client.get("/health").status_code == 200


def test_readiness_when_database_not_configured(client):
    response = client.get("/health/ready")
    assert response.status_code == 503
    error = response.json()["error"]
    assert error["code"] == "service_unavailable"
    assert error["details"] == {"checks": {"database": "database_not_configured"}}
    assert error["request_id"] == response.headers["X-Request-ID"]


def test_readiness_when_database_unreachable(make_client, caplog):
    client = make_client(database_url=UNREACHABLE_DB_URL, db_connect_timeout_seconds=2)
    response = client.get("/health/ready")
    assert response.status_code == 503
    assert response.json()["error"]["details"] == {"checks": {"database": "database_unavailable"}}
    # Neither the response nor the logs reveal the connection details.
    for text in (response.text, caplog.text):
        assert "not-a-real-password" not in text
        assert "api_reader" not in text
        assert "127.0.0.1" not in text


class _FakeConnection:
    def __init__(self, executed: list[str]) -> None:
        self.executed = executed

    def execute(self, statement):
        self.executed.append(str(statement))


class _FakeEngine:
    """Mock: stands in for a healthy database. Not a real PostgreSQL check."""

    def __init__(self) -> None:
        self.executed: list[str] = []

    @contextmanager
    def connect(self):
        yield _FakeConnection(self.executed)

    def dispose(self) -> None:
        pass


def test_readiness_ok_with_mocked_healthy_database(make_client):
    client = make_client()
    fake = _FakeEngine()
    client.app.state.db_engine = fake
    response = client.get("/health/ready")
    assert response.status_code == 200
    assert response.json() == {"data": {"status": "ready", "checks": {"database": "ok"}}}
    assert fake.executed == ["SELECT 1"]
