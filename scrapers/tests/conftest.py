import json
from pathlib import Path

import pytest

FIXTURES = Path(__file__).parent / "fixtures"


def load(name: str):
    return json.loads((FIXTURES / f"{name}.json").read_text(encoding="utf-8"))


def detail_with_issue_size(text: str, lot: str = "100 Equity Shares") -> dict:
    return {"issueInfo": {"dataList": [
        {"title": "Issue Size", "value": text},
        {"title": "Bid Lot", "value": lot},
        {"title": "Name of the Registrar", "value": "KFin Technologies Limited"},
    ]}}


class FakeNse:
    """Saved NSE responses lautata hai, network nahi chhoota. Lists aur details badle ja sakte hain."""

    def __init__(self, detail_error_for=None, past=None, current=None, upcoming=None, details=None) -> None:
        self.detail_error_for = set(detail_error_for or ())
        self._past = load("nse_past_issues_first50") if past is None else past
        self._current = load("nse_current_issues") if current is None else current
        self._upcoming = load("nse_upcoming_issues") if upcoming is None else upcoming
        self._details = {"MATANGI": load("nse_ipo_detail_MATANGI"), **(details or {})}
        self.detail_calls: list[tuple[str, str]] = []

    def current_issues(self):
        return self._current

    def upcoming_issues(self):
        return self._upcoming

    def past_issues(self):
        return self._past

    def detail(self, symbol, series="EQ"):
        from ipo_scrapers.nse_client import NseError

        self.detail_calls.append((symbol, series))
        if symbol in self.detail_error_for:
            raise NseError(f"no detail for {symbol}")
        return self._details.get(symbol, {"issueInfo": {"dataList": []}})


@pytest.fixture
def fake_nse():
    return FakeNse()
