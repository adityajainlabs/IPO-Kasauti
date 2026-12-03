"""Aggregates all /api/v1 routers.

Each V1 module (ipos, calendar, analysis, subscriptions, allotment, notifications, brokers) adds
its own router module next to this file and is included here. Nothing is mounted yet in Phase 1.
"""

from fastapi import APIRouter

API_V1_PREFIX = "/api/v1"

api_router = APIRouter()
