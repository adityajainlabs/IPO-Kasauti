"""Unversioned operational endpoints for load balancers and orchestrators."""

from __future__ import annotations

from typing import Literal

from fastapi import APIRouter, Request
from pydantic import BaseModel

from app.core.exceptions import DatabaseNotConfiguredError, ServiceUnavailableError
from app.core.responses import ApiResponse, ErrorResponse
from app.db.session import check_database

router = APIRouter(prefix="/health", tags=["health"])


class LivenessData(BaseModel):
    status: Literal["ok"] = "ok"


class ReadinessData(BaseModel):
    status: Literal["ready"] = "ready"
    checks: dict[str, str]


@router.get("", response_model=ApiResponse[LivenessData])
def liveness() -> ApiResponse[LivenessData]:
    """The process is up. Never touches the database."""
    return ApiResponse(data=LivenessData())


@router.get(
    "/ready",
    response_model=ApiResponse[ReadinessData],
    responses={503: {"model": ErrorResponse}},
)
def readiness(request: Request) -> ApiResponse[ReadinessData]:
    """Ready to serve traffic: the database is configured and answers ``SELECT 1``."""
    engine = request.app.state.db_engine
    if engine is None:
        raise ServiceUnavailableError(
            "Not ready.", details={"checks": {"database": DatabaseNotConfiguredError.code}}
        )
    try:
        check_database(engine)
    except ServiceUnavailableError as exc:
        raise ServiceUnavailableError("Not ready.", details={"checks": {"database": exc.code}}) from None
    return ApiResponse(data=ReadinessData(checks={"database": "ok"}))
