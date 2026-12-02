"""Asli NSE ko hit karta hai. Chalao:  pytest -m live"""
from datetime import date

import pytest

from ipo_scrapers.nse_client import NseClient
from ipo_scrapers.parse import parse_issue, parse_past_issue

pytestmark = pytest.mark.live


def test_nse_endpoints_still_parse():
    nse = NseClient()
    today = date.today()
    past = nse.past_issues()
    assert len(past) > 500
    parsed = [parse_past_issue(r, today) for r in past[:100]]
    assert sum(1 for p in parsed if p) > 80
    for raw in [*nse.current_issues(), *nse.upcoming_issues()]:
        row = parse_issue(raw, today)
        if row:  # DEBT wagairah skip hote hain
            assert row["open_date"] and row["close_date"]
