from datetime import date

import pytest
from conftest import load

from ipo_scrapers.parse import (
    compute_status,
    detail_info,
    parse_board,
    parse_date,
    parse_detail,
    parse_int,
    parse_issue,
    parse_issue_size,
    parse_issue_type,
    parse_number,
    parse_past_issue,
    parse_price_range,
)

TODAY = date(2026, 12, 2)


@pytest.mark.parametrize("raw,expected", [
    ("01-Dec-2026", date(2026, 12, 1)),
    ("01-DEC-2026", date(2026, 12, 1)),
    (" 27-NOV-2026 ", date(2026, 11, 27)),
    ("-", None),
    ("", None),
    (None, None),
    ("TBA", None),
    ("31-Feb-2026", None),
])
def test_parse_date(raw, expected):
    assert parse_date(raw) == expected


@pytest.mark.parametrize("raw,expected", [
    ("Rs.163 to Rs.172", (163.0, 172.0)),
    ("Rs. 163 to Rs. 172 per Equity Shares", (163.0, 172.0)),
    ("Rs.99", (99.0, 99.0)),                      # fixed price IPO
    ("Rs.1,250 to Rs.1,300", (1250.0, 1300.0)),
    ("Rs.10.50 to Rs.11.25", (10.5, 11.25)),
    ("-", (None, None)),
    (None, (None, None)),
])
def test_parse_price_range(raw, expected):
    assert parse_price_range(raw) == expected


@pytest.mark.parametrize("raw,expected", [
    ("   272", 272.0), ("94", 94.0), ("-", None), ("", None), (None, None),
])
def test_parse_number(raw, expected):
    assert parse_number(raw) == expected


@pytest.mark.parametrize("raw,expected", [
    ("5093891", 5093891), ("5093891.0", 5093891),
    ("87 Equity Shares and in multiples thereof", 87),
    ('"50,93,850 Equity Shares in multiple of 87 Equity Shares"', 5093850),
    (None, None),
])
def test_parse_int(raw, expected):
    assert parse_int(raw) == expected


@pytest.mark.parametrize("raw,expected", [
    ("EQ", "mainboard"), ("Equity", "mainboard"), ("SME", "sme"),
    ("DEBT", None), (None, None), ("", None),
])
def test_parse_board(raw, expected):
    assert parse_board(raw) == expected


@pytest.mark.parametrize("today,listing,expected", [
    (date(2026, 11, 30), None, "upcoming"),
    (date(2026, 12, 1), None, "open"),              # pehla din
    (date(2026, 12, 3), None, "open"),              # aakhri din
    (date(2026, 12, 4), None, "closed"),
    (date(2026, 12, 7), date(2026, 12, 8), "closed"),   # listing kal hai
    (date(2026, 12, 8), date(2026, 12, 8), "listed"),   # listing aaj
    (date(2027, 1, 1), date(2026, 12, 8), "listed"),
    (date(2027, 1, 2), None, "closed"),             # band hue 30 din: abhi bhi closed
    (date(2027, 1, 3), None, "archived"),           # 31 din, listing date nahi
])
def test_compute_status(today, listing, expected):
    assert compute_status(date(2026, 12, 1), date(2026, 12, 3), listing, today) == expected


def test_compute_status_without_dates_is_upcoming():
    assert compute_status(None, None, None, TODAY) == "upcoming"


def test_parse_current_issues_fixture():
    rows = {r["symbol"]: r for r in (parse_issue(x, TODAY) for x in load("nse_current_issues"))}
    m = rows["MATANGI"]
    assert m == {
        "symbol": "MATANGI", "company_name": "Matangi Rubber Limited", "board": "mainboard",
        "price_min": 163.0, "price_max": 172.0, "issue_size_shares": 5093891,
        "open_date": "2026-12-01", "close_date": "2026-12-03", "status": "open",
    }
    assert rows["AJPACK"]["board"] == "sme"
    assert all(r["status"] == "open" for r in rows.values())


def test_parse_upcoming_uses_series_when_segment_is_null():
    rows = [parse_issue(x, TODAY) for x in load("nse_upcoming_issues")]
    assert all(r and r["board"] == "mainboard" for r in rows)
    assert {r["status"] for r in rows} == {"upcoming"}


def test_parse_past_fixture_skips_debt_and_handles_missing_listing():
    raw = load("nse_past_issues_first50")
    rows = [parse_past_issue(x, TODAY) for x in raw]
    kept = {r["symbol"]: r for r in rows if r}
    assert len(kept) == 49                       # 50 me se 1 DEBT hai
    assert kept["AIRPRO"]["listing_date"] is None
    assert kept["AIRPRO"]["status"] == "closed"
    assert kept["AIRPRO"]["issue_price"] is None  # '-' tha
    assert kept["SHREESIDHI"]["status"] == "listed"   # listing 02-DEC-2026 = aaj
    assert kept["CRYSTALCP"]["issue_price"] == 272.0  # '   272' tha


def test_parse_issue_rejects_bad_rows():
    assert parse_issue({"symbol": "", "companyName": "X", "series": "EQ"}, TODAY) is None
    assert parse_issue({"symbol": "X", "companyName": "X", "series": "DEBT"}, TODAY) is None
    assert parse_issue({"symbol": "X", "companyName": "", "series": "EQ"}, TODAY) is None


def test_parse_detail_fixture():
    assert parse_detail(load("nse_ipo_detail_MATANGI")) == {
        "lot_size": 87,
        "face_value": 10.0,
        "pricing_method": "Book Building",
        "issue_type": "ipo",
        "registrar": "Bigshare Services Private Limited",
        "lead_managers": "Sarthi Capital Advisors Private Limited",
        "rhp_url": "https://nsearchives.nseindia.com/content/ipo/RHP_MATANGI.zip",
        "fresh_issue_shares": 5761831,
        "ofs_shares": 1515150,
    }


def test_parse_detail_empty_or_missing_gives_no_keys():
    assert parse_detail({}) == {}
    assert parse_detail({"issueInfo": {"dataList": [{"title": "Bid Lot", "value": ""}]}}) == {}


@pytest.mark.parametrize("text,expected", [
    # dono shares me (MATANGI)
    ("Initial Public Offering comprising of Fresh Issue up to 57,61,831 Equity shares and Offer for Sale "
     "upto 15,15,150 Equity Shares (Including Anchor Allocation portion of 21,83,090 Equity Shares)",
     {"fresh_issue_shares": 5761831, "ofs_shares": 1515150}),
    # fresh rupaye me, OFS shares me (FOODLINK): 1920 ko shares nahi samajhna
    ("Initial Public offer comprising of Fresh issue aggregating up to Rs. 1920 million and Offer for Sale "
     "of up to 8,835,382 Equity Shares (Anchor Allocation portion of 84,99,483 Equity Shares)",
     {"fresh_issue_amount": 1_920_000_000.0, "ofs_shares": 8835382}),
    # dono rupaye me, bracket ke andar 'and' (SWARA)
    ("Initial Public offer comprising of Fresh issue aggregating up to Rs. 5,000 million and Offer for Sale "
     "of up to Rs. 3,000 million (Including Eligible Employee Reservation portion aggregating up to "
     "Rs. 12.50 million and Anchor Allocation portion of 2,15,87,837 Equity Shares)",
     {"fresh_issue_amount": 5_000_000_000.0, "ofs_amount": 3_000_000_000.0}),
    # sirf OFS (ENCUBE)
    ("Initial Public offer comprising of Offer for Sale aggregating up to Rs. 28,300 million "
     "(Including Eligible Employee Reservation portion aggregating up to Rs. 80 million)",
     {"ofs_amount": 28_300_000_000.0}),
    # sirf fresh, chhote akshar (MONOMARK)
    ("Initial Public Offer comprising Fresh Issue of up to 2,70,00,000 equity shares "
     "(Including Anchor Allocation portion of 80,90,100 Equity Shares)",
     {"fresh_issue_shares": 27000000}),
    # 'Offer for Sales', market maker bracket (AIRPRO)
    ("Initial Public Offer comprising of Fresh Issue up to 29,20,000 Equity Shares and Offer for Sales "
     "up to 6,80,000 Equity Shares (Including Market maker portion of 1,80,000 Equity Shares)",
     {"fresh_issue_shares": 2920000, "ofs_shares": 680000}),
    # bracket band nahi hua (AJPACK jaisa kata hua text)
    ("Fresh issue of up to 27,50,000 Equity Shares and Offer for sale up to 2,50,000 Equity Shares "
     "(including Market Maker portion",
     {"fresh_issue_shares": 2750000, "ofs_shares": 250000}),
    ("Fresh issue aggregating up to Rs. 250 crore", {"fresh_issue_amount": 2_500_000_000.0}),
    ("", {}),
    ("Kuch aur likha hai", {}),
])
def test_parse_issue_size(text, expected):
    assert parse_issue_size(text) == expected


def test_parse_detail_sme_uses_lot_size_title():
    d = parse_detail(load("nse_ipo_detail_AJPACK_sme"))
    assert d["lot_size"] == 800
    assert d["registrar"] == "Mufg Intime India Private Limited"
    assert d["fresh_issue_shares"] == 2750000 and d["ofs_shares"] == 250000


def test_parse_detail_closed_ipo_mixed_units():
    d = parse_detail(load("nse_ipo_detail_FOODLINK_closed"))
    assert d["lot_size"] == 78
    assert d["fresh_issue_amount"] == 1_920_000_000.0
    assert d["ofs_shares"] == 8835382
    assert "fresh_issue_shares" not in d


def test_rows_without_open_date_are_rejected():
    row = {"symbol": "X", "companyName": "X Limited", "series": "EQ", "issueStartDate": "-"}
    assert parse_issue(row, TODAY) is None
    past = {"symbol": "X", "company": "X Limited", "securityType": "Equity", "ipoStartDate": "-"}
    assert parse_past_issue(past, TODAY) is None


@pytest.mark.parametrize("text,expected", [
    ("Initial Public Offering comprising of Fresh Issue up to 57,61,831 Equity shares", "ipo"),
    ("Initial Public offer comprising of Offer for Sale aggregating up to Rs. 28,300 million", "ipo"),
    ("Further Public Offer of up to 1,00,00,000 Equity Shares", "fpo"),
    ("Follow-on Public Offer aggregating up to Rs. 15,000 crore", "fpo"),
    ("Fresh issue of up to 27,50,000 Equity Shares", None),
    ("", None),
])
def test_parse_issue_type(text, expected):
    assert parse_issue_type(text) == expected


def test_detail_info_keeps_raw_fields_but_drops_contact_person():
    info = detail_info(load("nse_ipo_detail_MATANGI"))
    assert info["Name of the Registrar"] == "Bigshare Services Private Limited"
    assert info["Bid Lot"].startswith("87 Equity Shares")
    assert not any("contact person" in k.lower() or "address of the registrar" in k.lower() for k in info)
