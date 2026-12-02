"""NSE ki public IPO APIs ka client.

NSE bina browser-jaise headers aur cookies ke request reject karta hai,
isliye pehle ek normal page kholte hain (cookies milti hain), phir API call.
"""
from __future__ import annotations

import time

import requests

BASE = "https://www.nseindia.com"
WARMUP_PAGE = f"{BASE}/market-data/all-upcoming-issues-ipo"
HEADERS = {
    "User-Agent": (
        "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
        "(KHTML, like Gecko) Chrome/131.0 Safari/537.36"
    ),
    "Accept": "application/json, text/plain, */*",
    "Accept-Language": "en-US,en;q=0.9",
    "Referer": WARMUP_PAGE,
}


class NseError(RuntimeError):
    pass


class NseClient:
    def __init__(self, timeout: int = 20, retries: int = 2, backoff: float = 2.0) -> None:
        self.timeout = timeout
        self.retries = retries
        self.backoff = backoff
        self.session = requests.Session()
        self.session.headers.update(HEADERS)
        self._warm = False

    def _warmup(self) -> None:
        self.session.get(WARMUP_PAGE, timeout=self.timeout).raise_for_status()
        self._warm = True

    def get(self, path: str):
        last: Exception | None = None
        for attempt in range(self.retries + 1):
            try:
                if not self._warm:
                    self._warmup()
                r = self.session.get(BASE + path, timeout=self.timeout)
                if r.status_code in (401, 403):
                    self._warm = False  # cookies expire ho gayi
                r.raise_for_status()
                return r.json()
            except (requests.RequestException, ValueError) as e:
                last = e
                if attempt < self.retries:
                    time.sleep(self.backoff * (attempt + 1))
        raise NseError(f"NSE request fail: {path}: {last!r}")

    def current_issues(self) -> list[dict]:
        return self.get("/api/ipo-current-issue")

    def upcoming_issues(self) -> list[dict]:
        return self.get("/api/all-upcoming-issues?category=ipo")

    def past_issues(self) -> list[dict]:
        return self.get("/api/public-past-issues")

    def detail(self, symbol: str, series: str = "EQ") -> dict:
        return self.get(f"/api/ipo-detail?symbol={symbol}&series={series}")
