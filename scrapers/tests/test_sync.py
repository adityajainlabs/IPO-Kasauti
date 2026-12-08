import argparse
import base64
import copy
import json
from datetime import UTC, date, datetime
from unittest.mock import MagicMock

import pytest
import requests
from conftest import FakeNse, detail_with_issue_size

from ipo_scrapers import sync_ipos
from ipo_scrapers.nse_client import NseError
from ipo_scrapers.resolver import SourceRecord, deterministic_id
from ipo_scrapers.store import IncompleteReadError, MemoryStore, StoreError, SupabaseStore
from ipo_scrapers.sync_ipos import (
    DATA_COLUMNS,
    SyncError,
    count_orphans,
    key_problem,
    parse_only,
    read_existing,
    run,
    select_only,
    unchanged,
)

TODAY = date(2026, 12, 2)
NOW = datetime(2026, 12, 2, 10, 0, tzinfo=UTC)


def by_symbol(store, symbol):
    return sorted((r for r in store.rows("ipos") if r["symbol"] == symbol), key=lambda r: r["open_date"])


def one(store, symbol):
    (row,) = by_symbol(store, symbol)
    return row


def snapshot(store):
    return copy.deepcopy({t: dict(rows) for t, rows in store.tables.items()})


def past_row(symbol, start, end, listing="-", price="Rs.100", name=None, kind="Equity", issue_price="-"):
    return {"symbol": symbol, "company": name or f"{symbol} Limited", "securityType": kind,
            "ipoStartDate": start, "ipoEndDate": end, "listingDate": listing,
            "priceRange": price, "issuePrice": issue_price}


def live_row(symbol, start, end, price="Rs.100 to Rs.110", name=None, series="EQ"):
    return {"symbol": symbol, "companyName": name or f"{symbol} Limited", "series": series,
            "segment": "SME" if series == "SME" else "Equity", "issueStartDate": start,
            "issueEndDate": end, "issuePrice": price, "issueSize": "1000000"}


# --- poora flow ----------------------------------------------------------

def test_run_loads_all_sources(fake_nse):
    store = MemoryStore()
    stats = run(fake_nse, store, today=TODAY, now=NOW)
    assert stats["records"] == 57 and stats["created"] == 57 and stats["skipped"] == 1
    assert len(store.rows("ipos")) == 57 and len(store.rows("ipo_sources")) == 57
    m = one(store, "MATANGI")
    assert m["status"] == "open" and m["lot_size"] == 87 and m["issue_type"] == "ipo"
    assert m["registrar"] == "Bigshare Services Private Limited"
    assert m["primary_source"] == "nse" and m["name_key"] == "matangi rubber"
    assert one(store, "ENCUBE")["status"] == "upcoming"
    assert one(store, "AIRPRO")["status"] == "closed"
    assert not any(r.get("needs_review") for r in store.rows("ipos"))


def test_every_source_row_points_to_an_existing_ipo(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    ids = {r["id"] for r in store.rows("ipos")}
    assert all(s["ipo_id"] in ids for s in store.rows("ipo_sources"))
    assert all(s["source"] == "nse" for s in store.rows("ipo_sources"))


def test_provenance_is_stored(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    src = store.tables["ipo_sources"][("nse", "MATANGI", "2026-12-01")]
    assert src["payload"]["live"]["symbol"] == "MATANGI"                 # raw list row
    assert src["detail_payload"]["Name of the Registrar"] == "Bigshare Services Private Limited"
    assert not any("contact person" in k.lower() for k in src["detail_payload"])
    assert src["parsed"]["lot_size"] == 87
    fs = one(store, "MATANGI")["field_sources"]
    assert fs["lot_size"] == "nse" and fs["company_name"] == "nse" and fs["status"] == "derived"
    past_src = store.tables["ipo_sources"][("nse", "AIRPRO", "2026-11-27")]
    assert past_src["payload"]["past"]["symbol"] == "AIRPRO"


# --- idempotency ---------------------------------------------------------

def test_run_twice_changes_nothing(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    first = snapshot(store)
    stats = run(fake_nse, store, today=TODAY, now=NOW)
    assert stats["known"] == 57 and "created" not in stats
    assert snapshot(store) == first


def test_ids_are_stable_across_runs(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    ids = {(r["symbol"], r["open_date"]): r["id"] for r in store.rows("ipos")}
    run(FakeNse(), store, today=date(2026, 12, 5), now=NOW)
    assert {(r["symbol"], r["open_date"]): r["id"] for r in store.rows("ipos")} == ids
    assert ids[("MATANGI", "2026-12-01")] == deterministic_id("nse", "MATANGI", "2026-12-01")


def test_status_moves_forward_on_later_days(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    assert one(store, "ENCUBE")["status"] == "upcoming"       # 03-Dec ko khulta hai
    run(fake_nse, store, today=date(2026, 12, 3), now=NOW)
    assert one(store, "ENCUBE")["status"] == "open"
    assert one(store, "MATANGI")["status"] == "open"          # 03-Dec aakhri din
    run(fake_nse, store, today=date(2026, 12, 4), now=NOW)
    assert one(store, "MATANGI")["status"] == "closed"
    assert len(store.rows("ipos")) == 57


# --- duplicate symbols (regression) --------------------------------------

def test_two_issues_of_same_symbol_are_both_kept():
    # asli case AWHCL: March 2020 ka issue wapas liya gaya, December 2020 ka list hua.
    # NSE naye se purane kram me deta hai; pehle purana wala naye ko dhak deta tha.
    nse = FakeNse(current=[], upcoming=[], past=[
        past_row("AWHCL", "21-DEC-2020", "23-DEC-2020", listing="01-JAN-2021", price="Rs.313 to Rs.315"),
        past_row("AWHCL", "04-MAR-2020", "16-MAR-2020", price="Rs.294 to Rs.300"),
    ])
    store = MemoryStore()
    run(nse, store, today=TODAY, now=NOW)
    old, new = by_symbol(store, "AWHCL")
    assert (old["open_date"], old["status"], old["price_max"]) == ("2020-03-04", "archived", 300.0)
    assert (new["open_date"], new["status"], new["price_max"]) == ("2020-12-21", "listed", 315.0)
    assert new["listing_date"] == "2021-01-01" and old["listing_date"] is None
    assert old["id"] != new["id"] and len(store.rows("ipo_sources")) == 2


@pytest.mark.parametrize("order", ["newest_first", "oldest_first"])
def test_result_does_not_depend_on_row_order(order):
    rows = [past_row("MCL", "27-JAN-2020", "29-JAN-2020", listing="06-FEB-2020", price="Rs.102"),
            past_row("MCL", "23-JAN-2017", "25-JAN-2017", listing="02-FEB-2017", price="Rs.81")]
    if order == "oldest_first":
        rows.reverse()
    store = MemoryStore()
    run(FakeNse(current=[], upcoming=[], past=rows), store, today=TODAY, now=NOW)
    assert [(r["open_date"], r["price_max"]) for r in by_symbol(store, "MCL")] == [
        ("2017-01-23", 81.0), ("2020-01-27", 102.0)]


def test_three_tranches_of_one_symbol_are_three_rows():
    nse = FakeNse(current=[], upcoming=[], past=[
        past_row("ADANIENPP1", "06-JAN-2026", "20-JAN-2026", listing="10-FEB-2026", price="Rs.1000"),
        past_row("ADANIENPP1", "09-JUL-2025", "23-JUL-2025", listing="10-FEB-2026", price="Rs.1000"),
        past_row("ADANIENPP1", "04-SEP-2024", "18-SEP-2024", listing="10-FEB-2026", price="Rs.1000"),
    ])
    store = MemoryStore()
    run(nse, store, today=TODAY, now=NOW)
    assert [r["open_date"] for r in by_symbol(store, "ADANIENPP1")] == [
        "2024-09-04", "2025-07-09", "2026-01-06"]


def test_exact_duplicate_row_becomes_one_issue_and_keeps_listing_date():
    # asli case PKH: wahi symbol aur wahi open date do baar
    for rows in (
        [past_row("PKH", "30-JUN-2023", "04-JUL-2023"),
         past_row("PKH", "30-JUN-2023", "04-JUL-2023", listing="12-JUL-2023", issue_price="148")],
        [past_row("PKH", "30-JUN-2023", "04-JUL-2023", listing="12-JUL-2023", issue_price="148"),
         past_row("PKH", "30-JUN-2023", "04-JUL-2023")],
    ):
        store = MemoryStore()
        stats = run(FakeNse(current=[], upcoming=[], past=rows), store, today=TODAY, now=NOW)
        row = one(store, "PKH")
        assert stats["duplicate_rows"] == 1 and len(store.rows("ipo_sources")) == 1
        assert row["listing_date"] == "2023-07-12" and row["issue_price"] == 148.0
        assert row["status"] == "listed"


def test_same_issue_in_past_and_live_lists_is_merged_not_duplicated():
    nse = FakeNse(upcoming=[],
                  past=[past_row("ACME", "01-DEC-2026", "03-DEC-2026", price="Rs.100 to Rs.110")],
                  current=[live_row("ACME", "01-Dec-2026", "03-Dec-2026")])
    store = MemoryStore()
    run(nse, store, today=TODAY, now=NOW)
    row = one(store, "ACME")
    assert row["issue_size_shares"] == 1000000 and row["status"] == "open"
    src = store.tables["ipo_sources"][("nse", "ACME", "2026-12-01")]
    assert set(src["payload"]) == {"past", "live"}


# --- IPO aur FPO ek hi company ke ----------------------------------------

def test_ipo_and_fpo_of_same_company_are_separate_records():
    nse = FakeNse(
        upcoming=[],
        past=[past_row("XYZ", "10-FEB-2020", "12-FEB-2020", listing="20-FEB-2020", price="Rs.50")],
        current=[live_row("XYZ", "01-Dec-2026", "03-Dec-2026", price="Rs.210 to Rs.220")],
        details={"XYZ": detail_with_issue_size("Further Public Offer of up to 1,00,00,000 Equity Shares")},
    )
    store = MemoryStore()
    run(nse, store, today=TODAY, now=NOW)
    ipo, fpo = by_symbol(store, "XYZ")
    assert (ipo["open_date"], ipo["status"], ipo["issue_type"]) == ("2020-02-10", "listed", "unknown")
    assert (fpo["open_date"], fpo["status"], fpo["issue_type"]) == ("2026-12-01", "open", "fpo")
    assert ipo["price_max"] == 50.0 and fpo["price_max"] == 220.0      # ek ne doosre ko nahi dhaka
    assert ipo["id"] != fpo["id"]

    run(nse, store, today=TODAY, now=NOW)                               # dobara: wahi do rows
    assert len(by_symbol(store, "XYZ")) == 2 and len(store.rows("ipo_sources")) == 2


# --- detail --------------------------------------------------------------

def test_sme_detail_uses_sme_series(fake_nse):
    run(fake_nse, MemoryStore(), today=TODAY, now=NOW)
    assert ("AJPACK", "SME") in fake_nse.detail_calls
    assert ("MATANGI", "EQ") in fake_nse.detail_calls


def test_closed_ipos_also_get_detail_but_listed_do_not(fake_nse):
    run(fake_nse, MemoryStore(), today=TODAY, now=NOW)
    called = {sym for sym, _ in fake_nse.detail_calls}
    assert {"AIRPRO", "FOODLINK"} <= called
    assert "SHREESIDHI" not in called


def test_detail_failure_does_not_stop_sync():
    store = MemoryStore()
    stats = run(FakeNse(detail_error_for={"ENCUBE", "MATANGI"}), store, today=TODAY, now=NOW)
    assert stats["detail_failed"] == 2
    assert one(store, "MATANGI")["status"] == "open" and one(store, "MATANGI")["lot_size"] is None


def test_detail_failure_keeps_previously_saved_fields(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    run(FakeNse(detail_error_for={"MATANGI"}), store, today=TODAY, now=NOW)
    assert one(store, "MATANGI")["lot_size"] == 87
    src = store.tables["ipo_sources"][("nse", "MATANGI", "2026-12-01")]
    assert src["detail_payload"]["Name of the Registrar"]      # purana raw detail bhi bacha


# --- recovery: adhuri write ----------------------------------------------

class FlakyStore(MemoryStore):
    """`fail_table` par pehli `fail_times` upserts fail hoti hain."""

    def __init__(self, fail_table, fail_times=1):
        super().__init__()
        self.fail_table, self.fail_times = fail_table, fail_times

    def upsert(self, table, rows, on_conflict):
        if table == self.fail_table and self.fail_times > 0:
            self.fail_times -= 1
            raise StoreError("simulated network failure")
        return super().upsert(table, rows, on_conflict)


def test_recovers_when_source_write_failed_after_ipo_write(fake_nse):
    store = FlakyStore("ipo_sources")
    with pytest.raises(StoreError):
        run(fake_nse, store, today=TODAY, now=NOW)
    assert len(store.rows("ipos")) == 57 and len(store.rows("ipo_sources")) == 0   # adhuri haalat
    ids_before = {r["id"] for r in store.rows("ipos")}

    stats = run(fake_nse, store, today=TODAY, now=NOW)
    assert stats["recovered"] == 57 and stats["orphans_before"] == 57 and "created" not in stats
    assert {r["id"] for r in store.rows("ipos")} == ids_before                     # koi duplicate nahi
    assert len(store.rows("ipo_sources")) == 57
    assert all(s["match_method"] == "created" for s in store.rows("ipo_sources"))

    stats = run(fake_nse, store, today=TODAY, now=NOW)
    assert stats["known"] == 57 and "orphans_before" not in stats


def test_nothing_is_written_when_ipo_write_fails(fake_nse):
    store = FlakyStore("ipos")
    with pytest.raises(StoreError):
        run(fake_nse, store, today=TODAY, now=NOW)
    assert not store.rows("ipos") and not store.rows("ipo_sources")
    run(fake_nse, store, today=TODAY, now=NOW)
    assert len(store.rows("ipos")) == 57 and len(store.rows("ipo_sources")) == 57


def test_recovery_result_equals_a_clean_run(fake_nse):
    clean = MemoryStore()
    run(fake_nse, clean, today=TODAY, now=NOW)
    flaky = FlakyStore("ipo_sources")
    with pytest.raises(StoreError):
        run(FakeNse(), flaky, today=TODAY, now=NOW)
    run(FakeNse(), flaky, today=TODAY, now=NOW)
    assert snapshot(flaky) == snapshot(clean)


def test_memory_store_enforces_foreign_key():
    with pytest.raises(StoreError, match="foreign key"):
        MemoryStore().upsert("ipo_sources", [{"ipo_id": "missing", "source": "nse",
                                              "source_symbol": "X", "open_date": "2026-12-01"}],
                             on_conflict="source,source_symbol,open_date")


# --- suraksha ------------------------------------------------------------

def test_empty_nse_response_raises_and_writes_nothing():
    store = MemoryStore()
    with pytest.raises(RuntimeError):
        run(FakeNse(past=[], current=[], upcoming=[]), store, today=TODAY, now=NOW)
    assert not store.rows("ipos") and not store.rows("ipo_sources")


# --- adhura database read: ek bhi write nahi --------------------------------

class WriteSpy(MemoryStore):
    """Writes ginta hai; `drop_ipo` / `fail_read` se adhura read banata hai."""

    def __init__(self):
        super().__init__()
        self.write_calls = 0
        self.drop_ipo: str | None = None       # is id wali row ipos ke read se gayab
        self.fail_read: str | None = None      # is table ka read IncompleteReadError deta hai

    def select(self, table, columns, order="id", key=None):
        if table == self.fail_read:
            raise IncompleteReadError(f"select {table}: adhura read: 1000 rows mili, total 2345")
        rows = super().select(table, columns, order, key)
        if table == "ipos" and self.drop_ipo:
            rows = [r for r in rows if r["id"] != self.drop_ipo]
        return rows

    def upsert(self, table, rows, on_conflict):
        self.write_calls += 1
        return super().upsert(table, rows, on_conflict)

    def update_by_id(self, table, row_id, values):
        self.write_calls += 1
        return super().update_by_id(table, row_id, values)


def synced_spy(fake_nse):
    store = WriteSpy()
    run(fake_nse, store, today=TODAY, now=NOW)
    store.write_calls = 0
    return store


@pytest.mark.parametrize("table", ["ipos", "ipo_sources"])
def test_incomplete_read_aborts_before_any_write(fake_nse, table):
    store = synced_spy(fake_nse)
    before = snapshot(store)
    store.fail_read = table
    with pytest.raises(IncompleteReadError):
        run(FakeNse(), store, today=date(2026, 12, 4), now=NOW)
    assert store.write_calls == 0 and snapshot(store) == before


def test_ipos_read_missing_a_row_is_detected_and_nothing_is_written(fake_nse):
    # regression: adhure read par resolver maujooda IPO ko naya/orphan samajh kar likh deta tha.
    # ipo_sources ki har row ka ipo database me hota hai (foreign key); read me na mile = read adhura.
    store = synced_spy(fake_nse)
    before = snapshot(store)
    store.drop_ipo = deterministic_id("nse", "MATANGI", "2026-12-01")
    with pytest.raises(IncompleteReadError, match="ipos ka read adhura"):
        run(FakeNse(), store, today=date(2026, 12, 4), now=NOW)
    assert store.write_calls == 0 and snapshot(store) == before


def test_read_existing_returns_both_tables_when_complete(fake_nse):
    store = synced_spy(fake_nse)
    ipos, sources = read_existing(store)
    assert len(ipos) == 57 and len(sources) == 57 and store.write_calls == 0


def test_truncated_supabase_read_makes_no_http_write(fake_nse):
    # asli SupabaseStore, nakli HTTP: server ne total 3 bataya par 2 rows ke baad khaali page diya
    def response(page, content_range):
        return MagicMock(status_code=200, headers={"Content-Range": content_range},
                         json=MagicMock(return_value=page), text="")

    session = MagicMock()
    session.get.side_effect = [
        response([{"id": "a"}, {"id": "b"}], "0-1/3"),
        response([], "*/3"),
    ]
    store = SupabaseStore("https://x.supabase.co", "KEY", session=session, page_size=2)
    with pytest.raises(IncompleteReadError, match="2 rows mili, total 3"):
        run(fake_nse, store, today=TODAY, now=NOW)
    session.post.assert_not_called()
    session.patch.assert_not_called()
    session.put.assert_not_called()
    session.delete.assert_not_called()


def test_complete_supabase_read_then_writes_ipos_before_sources(fake_nse):
    # khaali database: dono reads '*/0', phir pehle ipos aur baad me ipo_sources
    session = MagicMock()
    session.get.return_value = MagicMock(status_code=200, headers={"Content-Range": "*/0"},
                                         json=MagicMock(return_value=[]), text="")
    session.post.return_value = MagicMock(status_code=201, text="")
    store = SupabaseStore("https://x.supabase.co", "KEY", session=session)
    stats = run(fake_nse, store, today=TODAY, now=NOW)
    assert stats["ipos_written"] == 57 and stats["sources_written"] == 57
    tables = [c.args[0].rsplit("/", 1)[1] for c in session.post.call_args_list]
    assert set(tables) == {"ipos", "ipo_sources"}
    assert tables == sorted(tables, key=["ipos", "ipo_sources"].index)
    session.patch.assert_not_called()
    ipo_posts = [c for c in session.post.call_args_list if c.args[0].endswith("/ipos")]
    sent = [row for c in ipo_posts for row in c.kwargs["json"]]
    assert len(sent) == 57 and not any("needs_review" in row or "review_history" in row for row in sent)


# --- Supabase key ki jaanch (saari keys nakli hain) -------------------------

def fake_jwt(role):
    def part(d):
        return base64.urlsafe_b64encode(json.dumps(d).encode()).decode().rstrip("=")
    return f"{part({'alg': 'HS256'})}.{part({'role': role})}.signature"


@pytest.mark.parametrize("key,ok", [
    ("sb_secret_" + "x" * 31, True),
    (fake_jwt("service_role"), True),
    ("eyJnot-a-real-jwt", True),              # padhi nahi ja saki: Supabase par chhodo
    ("sb_publishable_" + "x" * 31, False),
    (fake_jwt("anon"), False),
    (fake_jwt("authenticated"), False),
])
def test_key_problem_accepts_only_service_level_keys(key, ok):
    problem = key_problem(key)
    assert (problem is None) is ok
    assert key not in (problem or "")         # key ki value message me kabhi nahi


@pytest.fixture
def main_env(monkeypatch):
    """main() ko asli .env, asli NSE aur asli Supabase se door rakho."""
    created = []
    monkeypatch.setattr(sync_ipos, "load_env", lambda path: None)
    monkeypatch.setattr(sync_ipos, "SupabaseStore", lambda url, key: created.append((url, key)) or "store")
    monkeypatch.setattr(sync_ipos, "NseClient", lambda: "nse")
    monkeypatch.setattr(sync_ipos, "run", lambda nse, store, only=None: {"ok": 1})
    for name in ("SUPABASE_URL", "SUPABASE_SECRET_KEY", "SUPABASE_SERVICE_KEY"):
        monkeypatch.delenv(name, raising=False)
    return created


def test_main_reads_supabase_secret_key(main_env, monkeypatch):
    monkeypatch.setenv("SUPABASE_URL", "https://x.supabase.co")
    monkeypatch.setenv("SUPABASE_SECRET_KEY", "sb_secret_" + "x" * 31)
    assert sync_ipos.main([]) == 0
    assert main_env == [("https://x.supabase.co", "sb_secret_" + "x" * 31)]


def test_main_does_not_fall_back_to_the_old_variable_name(main_env, monkeypatch):
    # regression: purane naam me publishable key padi thi aur scraper wahi padhta tha
    monkeypatch.setenv("SUPABASE_URL", "https://x.supabase.co")
    monkeypatch.setenv("SUPABASE_SERVICE_KEY", "sb_secret_" + "x" * 31)
    assert sync_ipos.main([]) == 2 and main_env == []


@pytest.mark.parametrize("key", ["sb_publishable_" + "x" * 31, fake_jwt("anon")])
def test_main_refuses_a_non_secret_key_before_any_connection(main_env, monkeypatch, caplog, key):
    monkeypatch.setenv("SUPABASE_URL", "https://x.supabase.co")
    monkeypatch.setenv("SUPABASE_SECRET_KEY", key)
    assert sync_ipos.main([]) == 2 and main_env == []
    assert key not in caplog.text


def test_main_requires_both_variables(main_env, monkeypatch):
    monkeypatch.setenv("SUPABASE_SECRET_KEY", "sb_secret_" + "x" * 31)
    assert sync_ipos.main([]) == 2 and main_env == []


# --- updated_at = data kab badla, sync kab chali nahi ------------------------

LATER = datetime(2026, 12, 2, 16, 0, tzinfo=UTC)


class Spy(MemoryStore):
    """Har write ki rows yaad rakhta hai."""

    def __init__(self):
        super().__init__()
        self.sent: list[tuple[str, dict]] = []

    def upsert(self, table, rows, on_conflict):
        self.sent += [(table, copy.deepcopy(r)) for r in rows]
        return super().upsert(table, rows, on_conflict)

    def update_by_id(self, table, row_id, values):
        self.sent.append((table, copy.deepcopy(values)))
        return super().update_by_id(table, row_id, values)


def test_unchanged_rows_keep_their_updated_at(fake_nse):
    # regression: pehle har sync har row ka updated_at badal deti thi
    store = Spy()
    run(fake_nse, store, today=TODAY, now=NOW)
    assert {r["updated_at"] for r in store.rows("ipos")} == {NOW.isoformat()}
    store.sent.clear()

    stats = run(FakeNse(), store, today=TODAY, now=LATER)
    assert stats["ipos_unchanged"] == 57 and stats["ipos_written"] == 0
    assert {r["updated_at"] for r in store.rows("ipos")} == {NOW.isoformat()}
    assert not [row for table, row in store.sent if table == "ipos"]      # ipos ko chhua hi nahi
    # source record ka "aakhri baar dekha" phir bhi aage badhta hai
    assert {r["last_seen_at"] for r in store.rows("ipo_sources")} == {LATER.isoformat()}


def test_only_genuinely_changed_rows_get_a_new_updated_at(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW)
    # agle din ENCUBE khulta hai (upcoming -> open): sirf status badalne wali rows badlein
    stats = run(FakeNse(), store, today=date(2026, 12, 3), now=LATER)
    assert one(store, "ENCUBE")["status"] == "open"
    assert one(store, "ENCUBE")["updated_at"] == LATER.isoformat()
    assert one(store, "MATANGI")["updated_at"] == NOW.isoformat()          # ab bhi open: nahi badla
    changed = [r for r in store.rows("ipos") if r["updated_at"] == LATER.isoformat()]
    assert len(changed) == stats["ipos_written"] and stats["ipos_written"] + stats["ipos_unchanged"] == 57
    assert 0 < len(changed) < 57


def test_a_changed_field_updates_updated_at():
    past = [past_row("ACME", "01-DEC-2026", "03-DEC-2026", price="Rs.100 to Rs.110")]
    store = MemoryStore()
    run(FakeNse(current=[], upcoming=[], past=past), store, today=TODAY, now=NOW)
    past = [past_row("ACME", "01-DEC-2026", "03-DEC-2026", price="Rs.100 to Rs.120")]
    run(FakeNse(current=[], upcoming=[], past=past), store, today=TODAY, now=LATER)
    row = one(store, "ACME")
    assert row["price_max"] == 120.0 and row["updated_at"] == LATER.isoformat()


def test_sync_never_sends_created_at_or_first_seen_at(fake_nse):
    store = Spy()
    run(fake_nse, store, today=TODAY, now=NOW)
    run(FakeNse(), store, today=date(2026, 12, 3), now=LATER)
    assert store.sent
    for _, row in store.sent:
        assert "created_at" not in row and "first_seen_at" not in row


def test_recovery_writes_sources_without_touching_unchanged_ipos(fake_nse):
    store = FlakyStore("ipo_sources")
    with pytest.raises(StoreError):
        run(fake_nse, store, today=TODAY, now=NOW)
    stats = run(FakeNse(), store, today=TODAY, now=LATER)
    assert stats["recovered"] == 57 and stats["ipos_unchanged"] == 57 and stats["sources_written"] == 57
    assert {r["updated_at"] for r in store.rows("ipos")} == {NOW.isoformat()}


@pytest.mark.parametrize("db,new,same", [
    (172, 172.0, True),            # database numeric 172, hamara float 172.0
    (172.0, 172.5, False),
    (None, None, True), (None, 0, False), (0, None, False),
    ("2026-12-01", "2026-12-01", True), ("2026-12-01", "2026-12-02", False),
    (True, 1, False),              # bool aur number alag hain
])
def test_unchanged_compares_values_not_representations(db, new, same):
    base = dict.fromkeys(DATA_COLUMNS)
    assert unchanged({**base, "price_max": db}, {**base, "price_max": new}) is same


def test_unchanged_looks_at_every_data_column():
    base = {c: "x" for c in DATA_COLUMNS}
    assert unchanged(dict(base), dict(base))
    for col in DATA_COLUMNS:
        assert not unchanged(dict(base), {**base, col: "y"}), col
    assert unchanged({**base, "updated_at": "a", "needs_review": True}, {**base, "updated_at": "b"})


# --- orphans_after ------------------------------------------------------------

def orphan_row(ipo_id="11111111-1111-1111-1111-111111111111"):
    return {"id": ipo_id, "company_name": "Ghost Limited", "name_key": "ghost", "symbol": "GHOST",
            "board": "sme", "status": "listed", "primary_source": "nse", "open_date": "2019-01-01"}


def test_clean_sync_reports_zero_orphans_after(fake_nse):
    stats = run(fake_nse, MemoryStore(), today=TODAY, now=NOW)
    assert stats["orphans_after"] == 0 and "orphans_before" not in stats


def test_recovery_reports_orphans_before_and_zero_after(fake_nse):
    store = FlakyStore("ipo_sources")
    with pytest.raises(StoreError):
        run(fake_nse, store, today=TODAY, now=NOW)
    stats = run(FakeNse(), store, today=TODAY, now=NOW)
    assert stats["orphans_before"] == 57 and stats["orphans_after"] == 0


def test_remaining_orphan_fails_the_run(fake_nse):
    # koi record is IPO ko nahi apnaata: sync ke baad bhi orphan hai
    store = MemoryStore()
    store.upsert("ipos", [orphan_row()], on_conflict="id")
    with pytest.raises(SyncError, match="1 canonical IPO bina source record"):
        run(fake_nse, store, today=TODAY, now=NOW)


def test_ingest_reports_orphans_after_without_raising(fake_nse):
    store = MemoryStore()
    store.upsert("ipos", [orphan_row()], on_conflict="id")
    records, _ = sync_ipos.collect_nse_records(fake_nse, TODAY)
    stats = sync_ipos.ingest(store, records, TODAY, NOW)
    assert stats["orphans_before"] == 1 and stats["orphans_after"] == 1


class LosesSourceWrites(MemoryStore):
    """ipo_sources ki write "safal" lautati hai par database me kuch nahi pahunchta."""

    def upsert(self, table, rows, on_conflict):
        return len(rows) if table == "ipo_sources" else super().upsert(table, rows, on_conflict)


def test_orphans_after_comes_from_the_database_not_from_what_we_meant_to_write(fake_nse):
    store = LosesSourceWrites()
    with pytest.raises(SyncError, match="57 canonical IPO"):
        run(fake_nse, store, today=TODAY, now=NOW)
    assert count_orphans(store) == 57


def test_orphan_check_reads_after_the_last_write(fake_nse):
    events = []

    class Ordered(MemoryStore):
        def select(self, table, columns, order="id", key=None):
            events.append(("read", table))
            return super().select(table, columns, order, key)

        def upsert(self, table, rows, on_conflict):
            events.append(("write", table))
            return super().upsert(table, rows, on_conflict)

    run(fake_nse, Ordered(), today=TODAY, now=NOW)
    last_write = max(i for i, e in enumerate(events) if e[0] == "write")
    assert events[last_write + 1:] == [("read", "ipos"), ("read", "ipo_sources")]


def test_incomplete_read_during_orphan_check_is_a_failure(fake_nse):
    class FailsVerification(MemoryStore):
        writes_done = False

        def upsert(self, table, rows, on_conflict):
            self.writes_done = self.writes_done or table == "ipo_sources"
            return super().upsert(table, rows, on_conflict)

        def select(self, table, columns, order="id", key=None):
            if self.writes_done:
                raise IncompleteReadError("select ipos: adhura read: 1000 rows mili, total 2345")
            return super().select(table, columns, order, key)

    with pytest.raises(IncompleteReadError):
        run(fake_nse, FailsVerification(), today=TODAY, now=NOW)


def test_empty_nse_is_a_sync_error():
    assert issubclass(SyncError, RuntimeError)
    with pytest.raises(SyncError):
        run(FakeNse(past=[], current=[], upcoming=[]), MemoryStore(), today=TODAY, now=NOW)


# --- CLI: saaf error, sahi exit code, koi secret nahi -------------------------

FAKE_URL = "https://abcdefghijklmnop.supabase.co"
FAKE_KEY = "sb_secret_" + "k" * 31


@pytest.fixture
def cli(main_env, monkeypatch, caplog):
    monkeypatch.setenv("SUPABASE_URL", FAKE_URL)
    monkeypatch.setenv("SUPABASE_SECRET_KEY", FAKE_KEY)
    caplog.set_level("INFO")

    def go(error=None):
        def fake_run(nse, store, only=None):
            if error:
                raise error
            return {"ok": 1}
        monkeypatch.setattr(sync_ipos, "run", fake_run)
        return sync_ipos.main([])
    return go


def assert_no_secrets(text):
    assert FAKE_KEY not in text and FAKE_URL not in text and "abcdefghijklmnop" not in text


def test_cli_success_logs_done_and_returns_zero(cli, caplog):
    assert cli() == 0 and "done:" in caplog.text


@pytest.mark.parametrize("error", [
    StoreError("upsert ipos fail: HTTP 503: -: upstream timeout"),
    IncompleteReadError("select ipos: adhura read: 1000 rows mili, total 2345"),
    NseError("NSE request fail: /api/public-past-issues: Timeout()"),
    SyncError("sync ke baad 3 canonical IPO bina source record ke hain"),
])
def test_cli_expected_errors_are_one_clean_line(cli, caplog, error):
    assert cli(error) == 1
    assert "done:" not in caplog.text and "Traceback" not in caplog.text
    (record,) = [r for r in caplog.records if r.levelname == "ERROR"]
    assert type(error).__name__ in record.getMessage() and str(error) in record.getMessage()
    assert_no_secrets(caplog.text)


def test_cli_redacts_key_and_url_from_expected_errors(cli, caplog):
    assert cli(StoreError(f"select ipos fail: {FAKE_URL}/rest/v1/ipos apikey={FAKE_KEY}")) == 1
    assert_no_secrets(caplog.text)
    assert "<redacted>" in caplog.text


def test_cli_network_error_does_not_print_the_url(cli, caplog):
    error = requests.ConnectionError(f"HTTPSConnectionPool(host='{FAKE_URL[8:]}', port=443): Max retries")
    assert cli(error) == 1
    assert "network error (ConnectionError)" in caplog.text and "Traceback" not in caplog.text
    assert_no_secrets(caplog.text)


def test_cli_unexpected_error_keeps_a_traceback_without_secrets(cli, caplog):
    assert cli(KeyError(f"boom {FAKE_KEY} at {FAKE_URL}")) == 1
    assert "done:" not in caplog.text
    assert "Traceback" in caplog.text and "KeyError" in caplog.text and "fake_run" in caplog.text
    assert_no_secrets(caplog.text)


def test_cli_orphans_after_failure_end_to_end(main_env, monkeypatch, caplog):
    # asli run(): orphan bacha -> exit 1, "done" nahi
    store = MemoryStore()
    store.upsert("ipos", [orphan_row()], on_conflict="id")
    monkeypatch.setenv("SUPABASE_URL", FAKE_URL)
    monkeypatch.setenv("SUPABASE_SECRET_KEY", FAKE_KEY)
    monkeypatch.setattr(sync_ipos, "SupabaseStore", lambda url, key: store)
    monkeypatch.setattr(sync_ipos, "NseClient", FakeNse)
    monkeypatch.setattr(sync_ipos, "run", run)
    caplog.set_level("INFO")
    assert sync_ipos.main([]) == 1
    assert "done:" not in caplog.text and "SyncError" in caplog.text and "orphans_before=1" in caplog.text


def test_cli_success_summary_includes_orphans_after(main_env, monkeypatch, caplog):
    monkeypatch.setenv("SUPABASE_URL", FAKE_URL)
    monkeypatch.setenv("SUPABASE_SECRET_KEY", FAKE_KEY)
    monkeypatch.setattr(sync_ipos, "SupabaseStore", lambda url, key: MemoryStore())
    monkeypatch.setattr(sync_ipos, "NseClient", FakeNse)
    monkeypatch.setattr(sync_ipos, "run", run)
    caplog.set_level("INFO")
    assert sync_ipos.main([]) == 0
    assert "done:" in caplog.text and "'orphans_after': 0" in caplog.text


# --- --only: theek ek record (canary) ------------------------------------------

MATANGI_KEY = ("nse", "MATANGI", "2026-12-01")


class CountingStore(MemoryStore):
    """Database ko kitni baar chhua gaya (padhna bhi ginti me)."""

    def __init__(self):
        super().__init__()
        self.calls: list[tuple[str, str]] = []

    def select(self, table, columns, order="id", key=None):
        self.calls.append(("select", table))
        return super().select(table, columns, order, key)

    def upsert(self, table, rows, on_conflict):
        self.calls.append(("upsert", table))
        return super().upsert(table, rows, on_conflict)

    def update_by_id(self, table, row_id, values):
        self.calls.append(("update", table))
        return super().update_by_id(table, row_id, values)


def test_only_syncs_exactly_the_one_matching_record(fake_nse):
    store = CountingStore()
    stats = run(fake_nse, store, today=TODAY, now=NOW, only=MATANGI_KEY)
    assert stats["only"] == 1 and stats["records"] == 57          # NSE se sab aaya, aage ek gaya
    assert stats["created"] == 1 and stats["ipos_written"] == 1 and stats["sources_written"] == 1
    assert stats["orphans_after"] == 0
    (ipo,), (src,) = store.rows("ipos"), store.rows("ipo_sources")
    assert ipo["id"] == deterministic_id(*MATANGI_KEY) == src["ipo_id"]
    assert (src["source"], src["source_symbol"], src["open_date"]) == MATANGI_KEY
    assert ipo["symbol"] == "MATANGI" and ipo["lot_size"] == 87 and ipo["status"] == "open"


def test_only_goes_through_the_same_path_as_a_full_sync(fake_nse):
    # poori sync me MATANGI ki jo rows banti hain, --only me bhi bilkul wahi
    full, canary = MemoryStore(), CountingStore()
    run(fake_nse, full, today=TODAY, now=NOW)
    run(FakeNse(), canary, today=TODAY, now=NOW, only=MATANGI_KEY)
    assert canary.rows("ipos") == [one(full, "MATANGI")]
    assert canary.rows("ipo_sources") == [full.tables["ipo_sources"][MATANGI_KEY]]
    # wahi kram: poora read -> ipos -> ipo_sources -> orphan jaanch ka read
    assert canary.calls == [("select", "ipos"), ("select", "ipo_sources"), ("upsert", "ipos"),
                            ("upsert", "ipo_sources"), ("select", "ipos"), ("select", "ipo_sources")]


def test_only_then_full_sync_keeps_the_canary_row(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW, only=MATANGI_KEY)
    stats = run(FakeNse(), store, today=TODAY, now=LATER)
    assert stats["known"] == 1 and stats["created"] == 56 and stats["orphans_after"] == 0
    assert one(store, "MATANGI")["updated_at"] == NOW.isoformat()   # canary row badli nahi
    assert len(store.rows("ipos")) == 57 and len(store.rows("ipo_sources")) == 57


def test_only_twice_is_idempotent(fake_nse):
    store = MemoryStore()
    run(fake_nse, store, today=TODAY, now=NOW, only=MATANGI_KEY)
    first = snapshot(store)
    stats = run(FakeNse(), store, today=TODAY, now=NOW, only=MATANGI_KEY)
    assert stats["known"] == 1 and stats["ipos_unchanged"] == 1 and stats["ipos_written"] == 0
    assert snapshot(store) == first


@pytest.mark.parametrize("only", [
    ("nse", "NOSUCH", "2026-12-01"),          # symbol nahi
    ("nse", "MATANGI", "2026-12-02"),         # symbol sahi, tareekh galat
    ("bse", "MATANGI", "2026-12-01"),         # source galat
    ("nse", "matangi", "2026-12-01"),         # case alag: andaze se match nahi
])
def test_only_with_no_match_aborts_before_touching_the_database(fake_nse, only):
    store = CountingStore()
    with pytest.raises(SyncError, match="0 mile; database nahi chheda"):
        run(fake_nse, store, today=TODAY, now=NOW, only=only)
    assert store.calls == [] and not store.rows("ipos") and not store.rows("ipo_sources")


def test_only_with_multiple_matches_aborts_before_touching_the_database(fake_nse, monkeypatch):
    def twice(nse, today, eipo=None):
        records, stats = collect(nse, today, eipo)
        dup = next(r for r in records if r.key == MATANGI_KEY)
        return [*records, copy.deepcopy(dup)], stats
    collect = sync_ipos.collect_nse_records
    monkeypatch.setattr(sync_ipos, "collect_nse_records", twice)
    store = CountingStore()
    with pytest.raises(SyncError, match="2 mile; database nahi chheda"):
        run(fake_nse, store, today=TODAY, now=NOW, only=MATANGI_KEY)
    assert store.calls == []


def test_select_only_requires_exactly_one():
    def rec(symbol):
        return SourceRecord(source="nse", source_symbol=symbol, open_date="2026-12-01",
                            name=symbol, fields={})
    a, b = rec("A"), rec("B")
    assert select_only([a, b], ("nse", "A", "2026-12-01")) == [a]
    for records in ([b], [a, rec("A")], []):
        with pytest.raises(SyncError):
            select_only(records, ("nse", "A", "2026-12-01"))


def test_parse_only():
    assert parse_only("nse:SWARA:2026-12-02") == ("nse", "SWARA", "2026-12-02")
    for bad in ("SWARA", "nse:SWARA", "nse:SWARA:02-12-2026", "nse::2026-12-02",
                "nse:SWARA:2026-12-02:x", ""):
        with pytest.raises(argparse.ArgumentTypeError):
            parse_only(bad)


def test_cli_passes_only_to_run(main_env, monkeypatch):
    seen = {}
    monkeypatch.setenv("SUPABASE_URL", FAKE_URL)
    monkeypatch.setenv("SUPABASE_SECRET_KEY", FAKE_KEY)
    monkeypatch.setattr(sync_ipos, "run", lambda nse, store, only=None: seen.update(only=only) or {"ok": 1})
    assert sync_ipos.main(["--only", "nse:SWARA:2026-12-02"]) == 0
    assert seen["only"] == ("nse", "SWARA", "2026-12-02")
    assert sync_ipos.main([]) == 0 and seen["only"] is None           # flag ke bina: poori sync


def test_cli_rejects_a_malformed_only_before_doing_anything(main_env, capsys):
    with pytest.raises(SystemExit) as e:
        sync_ipos.main(["--only", "SWARA"])
    assert e.value.code == 2 and main_env == []
    assert "SOURCE:SYMBOL:OPEN_DATE" in capsys.readouterr().err


def test_cli_only_with_no_match_exits_1_without_a_database_request(main_env, monkeypatch, caplog):
    store = CountingStore()
    monkeypatch.setenv("SUPABASE_URL", FAKE_URL)
    monkeypatch.setenv("SUPABASE_SECRET_KEY", FAKE_KEY)
    monkeypatch.setattr(sync_ipos, "SupabaseStore", lambda url, key: store)
    monkeypatch.setattr(sync_ipos, "NseClient", FakeNse)
    monkeypatch.setattr(sync_ipos, "run", run)
    caplog.set_level("INFO")
    assert sync_ipos.main(["--only", "nse:NOSUCH:2026-12-01"]) == 1
    assert store.calls == [] and "done:" not in caplog.text and "0 mile" in caplog.text
