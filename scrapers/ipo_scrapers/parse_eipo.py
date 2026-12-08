"""eIPO ke jawab ko hamare fields me badalna. Koi network call nahi.

eIPO ki tareekhein 'dd-MM-yyyy' (IST) me aati hain, website wale '01-Dec-2026' me nahi.
"""
from __future__ import annotations

from datetime import date, datetime

from .parse import clean, compute_status, parse_number

# ipomaster ke jo fields hum canonical me lete hain. issueSize jaan-boojh kar nahi: doc nahi
# batata ki ye shares hai ya rupaye. UAT ke asli data se pakka karne ke baad hi jodna.
MAPPED_KEYS = ("symbol", "name", "issueType", "subType", "biddingStartDate", "biddingEndDate",
               "minPrice", "maxPrice", "faceValue", "lotSize", "isin", "registrar")


def parse_eipo_date(value) -> date | None:
    s = clean(value)
    if not s:
        return None
    try:
        return datetime.strptime(s[:10], "%d-%m-%Y").date()
    except ValueError:
        return None


def eipo_board(row: dict) -> str | None:
    """EQUITY + subType SME -> sme, EQUITY bina subType -> mainboard. Baaki (DEBT, RIGHTS,
    REITS, INVIT, Call Money, SSE) hamare tracker ke nahi: None."""
    if clean(row.get("issueType")).upper() != "EQUITY":
        return None
    sub = clean(row.get("subType")).upper()
    if sub == "SME":
        return "sme"
    if sub == "":
        return "mainboard"
    return None


def _positive(value) -> float | None:
    n = parse_number(value)
    return n if n is not None and n > 0 else None


def parse_ipo_master(row: dict, today: date) -> dict | None:
    """ipomaster ki ek row -> sync_ipos ke NSE record jaise fields. Hamare kaam ki na ho to None."""
    symbol = clean(row.get("symbol")).upper()
    name = clean(row.get("name"))
    board = eipo_board(row)
    open_date = parse_eipo_date(row.get("biddingStartDate"))
    if not symbol or not name or not board or open_date is None:
        return None
    close_date = parse_eipo_date(row.get("biddingEndDate"))
    price_min, price_max = _positive(row.get("minPrice")), _positive(row.get("maxPrice"))
    if price_min is not None and price_max is not None and price_min > price_max:
        price_min, price_max = price_max, price_min
    lot = _positive(row.get("lotSize"))
    isin = clean(row.get("isin")).upper() or None
    out = {
        "symbol": symbol,
        "company_name": name,
        "board": board,
        "price_min": price_min,
        "price_max": price_max,
        "face_value": _positive(row.get("faceValue")),
        "lot_size": int(lot) if lot is not None else None,
        "isin": isin if isin and len(isin) == 12 else None,
        "registrar": clean(row.get("registrar")) or None,
        "open_date": open_date.isoformat(),
        "close_date": close_date.isoformat() if close_date else None,
        "status": compute_status(open_date, close_date, None, today),
    }
    return {k: v for k, v in out.items() if v is not None}


def parse_catwise(rows: list[dict]) -> list[dict]:
    """catwise -> [{category, sub_category, quantity, bid_count}]. Doc me key kabhi
    'subcategory', kabhi 'subCategory' likhi hai: dono padhte hain."""
    out = []
    for r in rows:
        category = clean(r.get("category")).upper()
        if not category:
            continue
        qty, bids = parse_number(r.get("quantity")), parse_number(r.get("bidCount"))
        out.append({
            "category": category,
            "sub_category": clean(r.get("subCategory") or r.get("subcategory")).upper() or None,
            "quantity": int(qty) if qty is not None else 0,
            "bid_count": int(bids) if bids is not None else 0,
        })
    return out


def parse_demand(rows: list[dict]) -> list[dict]:
    """demand -> [{cut_off, price, quantity, cumulative_quantity, bid_count}]."""
    out = []
    for r in rows:
        cut_off = r.get("cutOffIndicator") is True
        qty = parse_number(r.get("absoluteQuantity"))
        cum = parse_number(r.get("cumulativeQuantity"))
        bids = parse_number(r.get("absoluteBidCount"))
        out.append({
            "cut_off": cut_off,
            "price": None if cut_off else parse_number(r.get("price")),
            "quantity": int(qty) if qty is not None else 0,
            "cumulative_quantity": int(cum) if cum is not None else None,
            "bid_count": int(bids) if bids is not None else 0,
        })
    return out
