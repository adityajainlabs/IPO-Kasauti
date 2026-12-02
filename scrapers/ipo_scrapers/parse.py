"""NSE ke raw response ko `ipos` table ki rows me badalna. Koi network call nahi."""
from __future__ import annotations

import re
from datetime import date, datetime, timedelta, timezone

IST = timezone(timedelta(hours=5, minutes=30))
LISTING_WAIT_DAYS = 30  # band hone ke itne din baad bhi listing date na ho to 'archived'
_NUM = re.compile(r"\d[\d,]*(?:\.\d+)?")


def today_ist() -> date:
    return datetime.now(IST).date()


def clean(value) -> str:
    """NSE kai values ko extra quotes aur spaces ke saath bhejta hai."""
    if value is None:
        return ""
    return str(value).strip().strip('"').strip()


def parse_date(value) -> date | None:
    """'01-Dec-2026' ya '01-DEC-2026' -> date. '-' ya khaali -> None."""
    s = clean(value)
    if not s or s == "-":
        return None
    try:
        return datetime.strptime(s.title(), "%d-%b-%Y").date()
    except ValueError:
        return None


def parse_number(value) -> float | None:
    """'   272', '1,250.50', 'Rs.99' -> float. Number na mile to None."""
    m = _NUM.search(clean(value))
    return float(m.group(0).replace(",", "")) if m else None


def parse_int(value) -> int | None:
    """'5093891.0', '50,93,850 Equity Shares' -> int."""
    n = parse_number(value)
    return int(n) if n is not None else None


def parse_price_range(value) -> tuple[float | None, float | None]:
    """'Rs.163 to Rs.172' -> (163, 172). 'Rs.99' -> (99, 99). '-' -> (None, None)."""
    nums = [float(n.replace(",", "")) for n in _NUM.findall(clean(value))]
    if not nums:
        return None, None
    return min(nums), max(nums)


def parse_board(value) -> str | None:
    """'EQ'/'Equity' -> mainboard, 'SME' -> sme. Baaki (DEBT, REIT...) -> None."""
    s = clean(value).upper()
    if s in ("EQ", "EQUITY"):
        return "mainboard"
    if s == "SME":
        return "sme"
    return None


def compute_status(open_date: date | None, close_date: date | None,
                   listing_date: date | None, today: date) -> str:
    if listing_date and listing_date <= today:
        return "listed"
    if open_date is None or today < open_date:
        return "upcoming"
    if close_date is None or today <= close_date:
        return "open"
    if (today - close_date).days > LISTING_WAIT_DAYS:
        # NSE ke paas listing date nahi hai aur IPO kab ka band ho chuka:
        # wapas liya gaya, fail hua, ya purana record. Ise app ki
        # "allotment/listing baaki" list me nahi aana chahiye.
        return "archived"
    return "closed"


def parse_issue(row: dict, today: date) -> dict | None:
    """Current ya upcoming list ki ek row."""
    symbol = clean(row.get("symbol")).upper()
    board = parse_board(row.get("segment")) or parse_board(row.get("series"))
    name = clean(row.get("companyName"))
    if not symbol or not board or not name:
        return None
    price_min, price_max = parse_price_range(row.get("issuePrice"))
    open_date = parse_date(row.get("issueStartDate"))
    close_date = parse_date(row.get("issueEndDate"))
    if open_date is None:
        return None  # open date pehchaan ka hissa hai: iske bina record nahi le sakte
    return {
        "symbol": symbol,
        "company_name": name,
        "board": board,
        "price_min": price_min,
        "price_max": price_max,
        "issue_size_shares": parse_int(row.get("issueSize")),
        "open_date": _iso(open_date),
        "close_date": _iso(close_date),
        "status": compute_status(open_date, close_date, None, today),
    }


def parse_past_issue(row: dict, today: date) -> dict | None:
    """Past issues list ki ek row."""
    symbol = clean(row.get("symbol")).upper()
    board = parse_board(row.get("securityType"))
    name = clean(row.get("company") or row.get("companyName"))
    if not symbol or not board or not name:
        return None
    price_min, price_max = parse_price_range(row.get("priceRange"))
    open_date = parse_date(row.get("ipoStartDate"))
    close_date = parse_date(row.get("ipoEndDate"))
    listing_date = parse_date(row.get("listingDate"))
    if open_date is None:
        return None
    return {
        "symbol": symbol,
        "company_name": name,
        "board": board,
        "price_min": price_min,
        "price_max": price_max,
        "issue_price": parse_number(row.get("issuePrice")),
        "open_date": _iso(open_date),
        "close_date": _iso(close_date),
        "listing_date": _iso(listing_date),
        "status": compute_status(open_date, close_date, listing_date, today),
    }


# Registrar ke contact person ka naam/phone/email aur pata: hume nahi chahiye, store nahi karte.
_DETAIL_SKIP = ("contact person", "address of the registrar")


def detail_info(detail: dict) -> dict:
    """ipo-detail ke 'issueInfo' ko {title: value} me badalna (provenance ke liye bhi yahi store hota hai)."""
    info = {}
    for item in (detail.get("issueInfo") or {}).get("dataList") or []:
        title = clean(item.get("title"))
        if title and not any(skip in title.lower() for skip in _DETAIL_SKIP):
            info[title] = clean(item.get("value"))
    return info


def parse_issue_type(issue_size_text: str) -> str | None:
    """'Initial Public Offer ...' -> ipo, 'Further Public Offer ...' -> fpo. Pata na chale to None."""
    text = clean(issue_size_text).lower()
    if re.search(r"further\s+public\s+off|follow[\s-]*on\s+public\s+off", text):
        return "fpo"
    if re.search(r"initial\s+public\s+off", text):
        return "ipo"
    return None


def parse_detail(detail: dict) -> dict:
    """ipo-detail ke 'issueInfo' se extra fields. Jo field na mile woh result me nahi hota."""
    info = detail_info(detail)

    out: dict = {}

    def put(key: str, value) -> None:
        if value not in (None, ""):
            out[key] = value

    # Mainboard me 'Bid Lot', SME me 'Lot Size'
    put("lot_size", parse_int(info.get("Bid Lot") or info.get("Lot Size")))
    put("face_value", parse_number(info.get("Face Value")))
    put("pricing_method", info.get("Issue Type"))  # 'Book Building' / 'Fixed Price'
    put("issue_type", parse_issue_type(info.get("Issue Size", "")))
    put("registrar", info.get("Name of the Registrar"))
    put("lead_managers", info.get("Book Running Lead Managers"))
    rhp = info.get("Red Herring Prospectus", "")
    put("rhp_url", rhp if rhp.startswith("http") else None)

    for key, value in parse_issue_size(info.get("Issue Size", "")).items():
        put(key, value)
    return out


_UNITS = {"lakh": 1e5, "lakhs": 1e5, "million": 1e6, "crore": 1e7, "crores": 1e7, "billion": 1e9}
_AMOUNT = re.compile(r"(?:Rs\.?|INR|\u20b9)\s*(\d[\d,]*(?:\.\d+)?)\s*(lakhs?|million|crores?|billion)?", re.I)
_SHARES = re.compile(r"(\d[\d,]*)\s*equity\s+shares", re.I)


def parse_issue_size(text: str) -> dict:
    """Issue Size ke vakya se fresh issue aur OFS nikaalna.

    NSE kabhi shares me batata hai, kabhi rupaye me, kabhi dono alag-alag:
      'Fresh Issue up to 57,61,831 Equity shares and Offer for Sale upto 15,15,150 Equity Shares'
      'Fresh issue aggregating up to Rs. 1920 million and Offer for Sale of up to 8,835,382 Equity Shares'
    Isliye do tarah ke fields: *_shares (ginti) aur *_amount (rupaye).
    """
    # brackets ke andar anchor/employee/market-maker hisse hote hain: unhe hatao
    main = re.sub(r"\(.*?(?:\)|$)", " ", clean(text))
    out: dict = {}
    for clause in re.split(r"\band\b", main, flags=re.I):
        if re.search(r"fresh\s+issue", clause, re.I):
            prefix = "fresh_issue"
        elif re.search(r"offer\s+for\s+sales?", clause, re.I):
            prefix = "ofs"
        else:
            continue
        amount = _AMOUNT.search(clause)
        shares = _SHARES.search(clause)
        if amount:
            value = float(amount.group(1).replace(",", ""))
            out[f"{prefix}_amount"] = value * _UNITS.get((amount.group(2) or "").lower(), 1)
        elif shares:
            out[f"{prefix}_shares"] = int(shares.group(1).replace(",", ""))
    return out


def _iso(d: date | None) -> str | None:
    return d.isoformat() if d else None
