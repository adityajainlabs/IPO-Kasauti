"""NSE ki public IPO APIs ke liye chhota client (Phase 0 spike).

NSE bina browser-jaise headers aur cookies ke request reject karta hai,
isliye pehle ek normal page kholte hain (cookies milti hain), phir API call.
"""
from __future__ import annotations

import json
import time
from pathlib import Path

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
SAMPLES = Path(__file__).parent / "samples"


class NseClient:
    def __init__(self, timeout: int = 20) -> None:
        self.timeout = timeout
        self.session = requests.Session()
        self.session.headers.update(HEADERS)
        self._warm = False

    def _warmup(self) -> None:
        self.session.get(WARMUP_PAGE, timeout=self.timeout).raise_for_status()
        self._warm = True

    def get(self, path: str, retries: int = 2):
        """`path` jaise '/api/ipo-current-issue'. JSON lautata hai."""
        last: Exception | None = None
        for attempt in range(retries + 1):
            try:
                if not self._warm:
                    self._warmup()
                r = self.session.get(BASE + path, timeout=self.timeout)
                if r.status_code in (401, 403):
                    # cookies expire ho gayi: dobara warmup
                    self._warm = False
                    raise requests.HTTPError(f"{r.status_code} for {path}")
                r.raise_for_status()
                return r.json()
            except (requests.RequestException, ValueError) as e:
                last = e
                time.sleep(2 * (attempt + 1))
        raise RuntimeError(f"NSE request fail: {path}: {last!r}")

    # --- endpoints ---
    def current_issues(self):
        return self.get("/api/ipo-current-issue")

    def upcoming_issues(self):
        return self.get("/api/all-upcoming-issues?category=ipo")

    def past_issues(self):
        return self.get("/api/public-past-issues")

    def detail(self, symbol: str, series: str = "EQ"):
        return self.get(f"/api/ipo-detail?symbol={symbol}&series={series}")

    def active_category(self, symbol: str):
        return self.get(f"/api/ipo-active-category?symbol={symbol}")


def save_sample(name: str, data) -> Path:
    SAMPLES.mkdir(exist_ok=True)
    p = SAMPLES / f"{name}.json"
    p.write_text(json.dumps(data, indent=1, ensure_ascii=False), encoding="utf-8")
    return p
