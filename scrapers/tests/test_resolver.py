import copy
from datetime import UTC, date, datetime

import pytest

from ipo_scrapers.resolver import (
    Resolver,
    SourceRecord,
    build_canonical,
    deterministic_id,
    normalize_name,
)
from ipo_scrapers.store import MemoryStore, StoreError
from ipo_scrapers.sync_ipos import ingest

TODAY = date(2026, 12, 2)
NOW = datetime(2026, 12, 2, 10, 0, tzinfo=UTC)


def rec(source="nse", symbol="ACME", open_date="2026-12-01", name="Acme Industries Limited",
        board="mainboard", close_date="2026-12-03", price_max=172.0, isin=None, scrip=None, **extra):
    fields = {"company_name": name, "symbol": symbol, "board": board, "open_date": open_date,
              "close_date": close_date, "price_max": price_max, "status": "open", **extra}
    return SourceRecord(source=source, source_symbol=symbol, open_date=open_date, name=name,
                        fields=fields, payload={"raw": f"{source}:{symbol}"}, isin=isin, bse_scrip_code=scrip)


def bse(**kw):
    """Nakli BSE record: asli BSE scraper abhi nahi bana."""
    kw.setdefault("symbol", "544999")
    kw.setdefault("scrip", "544999")
    return rec(source="bse", **kw)


def ipos(store):
    return {r["id"]: r for r in store.rows("ipos")}


def sources(store):
    return {(r["source"], r["source_symbol"], r["open_date"]): r for r in store.rows("ipo_sources")}


# --- naam ----------------------------------------------------------------

@pytest.mark.parametrize("raw,expected", [
    ("Matangi Rubber Limited", "matangi rubber"),
    ("MATANGI RUBBER LTD.", "matangi rubber"),
    ("Foodlink F&B Holdings (India) Limited", "foodlink f and b holdings india"),
    ("Equirus Capital Limited (formerly known as Equirus Capital Private Limited)", "equirus capital"),
    ("Acme Tech Private Limited", "acme tech"),
    ("Limited", "limited"),          # poora naam hi suffix ho to khaali nahi hona chahiye
    ("", ""), (None, ""),
])
def test_normalize_name(raw, expected):
    assert normalize_name(raw) == expected


def test_deterministic_id_is_stable_and_key_specific():
    a = deterministic_id("nse", "ACME", "2026-12-01")
    assert a == deterministic_id("nse", "ACME", "2026-12-01")
    assert a != deterministic_id("bse", "ACME", "2026-12-01")
    assert a != deterministic_id("nse", "ACME", "2026-12-02")


# --- ek source -----------------------------------------------------------

def test_new_record_creates_canonical_with_deterministic_id():
    store = MemoryStore()
    stats = ingest(store, [rec()], TODAY, NOW)
    assert stats["created"] == 1
    (row,) = store.rows("ipos")
    assert row["id"] == deterministic_id("nse", "ACME", "2026-12-01")
    assert row["primary_source"] == "nse" and row["name_key"] == "acme industries"
    (src,) = store.rows("ipo_sources")
    assert src["ipo_id"] == row["id"] and src["match_method"] == "created"


def test_known_key_keeps_same_ipo_and_does_not_touch_match_method():
    store = MemoryStore()
    ingest(store, [rec()], TODAY, NOW)
    key = ("nse", "ACME", "2026-12-01")
    store.tables["ipo_sources"][key]["match_method"] = "manual"   # kisi ne haath se theek kiya
    stats = ingest(store, [rec(price_max=180.0)], TODAY, NOW)
    assert stats["known"] == 1 and len(store.rows("ipos")) == 1
    assert sources(store)[key]["match_method"] == "manual"
    assert store.rows("ipos")[0]["price_max"] == 180.0


def test_same_symbol_different_open_dates_are_separate_issues():
    store = MemoryStore()
    ingest(store, [rec(open_date="2020-03-04", close_date="2020-03-16"),
                   rec(open_date="2020-12-21", close_date="2020-12-23")], TODAY, NOW)
    assert len(store.rows("ipos")) == 2 and len(store.rows("ipo_sources")) == 2


# --- NSE + BSE -----------------------------------------------------------

def test_bse_record_merges_into_nse_ipo_by_name_and_date():
    store = MemoryStore()
    ingest(store, [rec(lot_size=87)], TODAY, NOW)
    stats = ingest(store, [bse(name="ACME INDUSTRIES LTD", allotment_date="2026-12-04")], TODAY, NOW)
    assert stats["name_date"] == 1
    (row,) = store.rows("ipos")
    assert row["primary_source"] == "nse"
    assert row["symbol"] == "ACME"                       # NSE ka data upar
    assert row["allotment_date"] == "2026-12-04"         # jo sirf BSE ke paas tha woh bhi aaya
    assert row["field_sources"]["allotment_date"] == "bse"
    assert row["field_sources"]["lot_size"] == "nse"
    src = sources(store)[("bse", "544999", "2026-12-01")]
    assert src["ipo_id"] == row["id"] and src["match_method"] == "name_date"
    assert src["bse_scrip_code"] == "544999"


def test_bse_arrives_first_then_nse_takes_over_same_uuid():
    store = MemoryStore()
    ingest(store, [bse(allotment_date="2026-12-04")], TODAY, NOW)
    (first,) = store.rows("ipos")
    assert first["primary_source"] == "bse" and first["symbol"] == "544999"

    stats = ingest(store, [rec(lot_size=87)], TODAY, NOW)
    assert stats["name_date"] == 1
    (row,) = store.rows("ipos")
    assert row["id"] == first["id"]                      # UUID nahi badla
    assert row["primary_source"] == "nse" and row["symbol"] == "ACME"
    assert row["allotment_date"] == "2026-12-04" and row["lot_size"] == 87
    assert len(store.rows("ipo_sources")) == 2


def test_isin_match_wins_even_when_names_differ():
    store = MemoryStore()
    ingest(store, [rec(isin="INE000A01011")], TODAY, NOW)
    stats = ingest(store, [bse(name="Acme Inds (India) Ltd", isin="INE000A01011")], TODAY, NOW)
    assert stats["isin"] == 1 and len(store.rows("ipos")) == 1
    assert store.rows("ipos")[0]["isin"] == "INE000A01011"


def test_isin_conflict_blocks_merge_even_when_names_match():
    store = MemoryStore()
    ingest(store, [rec(isin="INE000A01011")], TODAY, NOW)
    stats = ingest(store, [bse(isin="INE999Z01099")], TODAY, NOW)
    assert stats["created"] == 1 and len(store.rows("ipos")) == 2


def test_same_isin_on_a_different_day_is_a_different_issue():
    # IPO aur baad ka FPO: ISIN ek, issue alag
    store = MemoryStore()
    ingest(store, [rec(isin="INE000A01011", open_date="2020-01-27", close_date="2020-01-29")], TODAY, NOW)
    stats = ingest(store, [bse(isin="INE000A01011", open_date="2024-06-10", close_date="2024-06-12")],
                   TODAY, NOW)
    assert stats["created"] == 1 and len(store.rows("ipos")) == 2


# --- ambiguity: kabhi andaze se merge nahi --------------------------------

def assert_flagged(store, key, reason, n_ipos):
    assert len(store.rows("ipos")) == n_ipos
    src = sources(store)[key]
    assert src["match_method"] == "ambiguous"
    assert reason in src["review_note"] and "candidates=" in src["review_note"]
    assert ipos(store)[src["ipo_id"]]["needs_review"] is True


@pytest.mark.parametrize("kwargs,reason", [
    ({"close_date": "2026-12-05"}, "close_date_mismatch"),
    ({"price_max": 999.0}, "price_mismatch"),
    ({"board": "sme"}, "sme_cross_exchange"),
])
def test_weak_cross_exchange_match_is_flagged_not_merged(kwargs, reason):
    store = MemoryStore()
    ingest(store, [rec()], TODAY, NOW)
    stats = ingest(store, [bse(**kwargs)], TODAY, NOW)
    assert stats["ambiguous"] == 1
    assert_flagged(store, ("bse", "544999", "2026-12-01"), reason, n_ipos=2)


def test_sme_on_both_exchanges_is_flagged_not_merged():
    store = MemoryStore()
    ingest(store, [rec(board="sme")], TODAY, NOW)
    ingest(store, [bse(board="sme")], TODAY, NOW)
    assert_flagged(store, ("bse", "544999", "2026-12-01"), "sme_cross_exchange", n_ipos=2)


def test_name_collision_on_same_exchange_is_flagged_not_merged():
    # do alag symbols, normalise ke baad wahi naam, wahi din
    store = MemoryStore()
    stats = ingest(store, [rec(symbol="ACME"), rec(symbol="ACMEIND", name="ACME Industries Ltd")], TODAY, NOW)
    assert stats["created"] == 1 and stats["ambiguous"] == 1
    assert_flagged(store, ("nse", "ACMEIND", "2026-12-01"), "same_source_already_attached", n_ipos=2)
    first = ipos(store)[deterministic_id("nse", "ACME", "2026-12-01")]
    assert not first.get("needs_review")


def test_multiple_candidates_are_flagged_not_merged():
    store = MemoryStore()
    ingest(store, [rec(symbol="ACME"), rec(symbol="ACMEIND")], TODAY, NOW)
    stats = ingest(store, [bse()], TODAY, NOW)
    assert stats["ambiguous"] == 1
    assert_flagged(store, ("bse", "544999", "2026-12-01"), "multiple_candidates", n_ipos=3)


def test_review_flag_survives_later_syncs():
    store = MemoryStore()
    ingest(store, [rec()], TODAY, NOW)
    ingest(store, [bse(price_max=999.0)], TODAY, NOW)
    ingest(store, [bse(price_max=999.0)], TODAY, NOW)     # ab 'known'
    src = sources(store)[("bse", "544999", "2026-12-01")]
    assert src["match_method"] == "ambiguous"
    assert ipos(store)[src["ipo_id"]]["needs_review"] is True


def test_schema_allows_manual_merge_of_two_same_exchange_records():
    # resolver khud nahi jodta, par haath se joda gaya rishta agli sync me bana rehta hai
    store = MemoryStore()
    ingest(store, [rec(open_date="2026-03-09", close_date="2026-03-11"),
                   rec(open_date="2026-03-12", close_date="2026-03-16")], TODAY, NOW)
    keep = deterministic_id("nse", "ACME", "2026-03-09")
    store.tables["ipo_sources"][("nse", "ACME", "2026-03-12")]["ipo_id"] = keep
    ingest(store, [rec(open_date="2026-03-09", close_date="2026-03-11"),
                   rec(open_date="2026-03-12", close_date="2026-03-16")], TODAY, NOW)
    assert {s["ipo_id"] for s in store.rows("ipo_sources")} == {keep}


# --- provenance ----------------------------------------------------------

def test_source_rows_keep_raw_payload_and_parsed_fields():
    store = MemoryStore()
    ingest(store, [rec(lot_size=87)], TODAY, NOW)
    ingest(store, [bse(lot_size=90)], TODAY, NOW)
    nse_src = sources(store)[("nse", "ACME", "2026-12-01")]
    bse_src = sources(store)[("bse", "544999", "2026-12-01")]
    assert nse_src["payload"] == {"raw": "nse:ACME"} and bse_src["payload"] == {"raw": "bse:544999"}
    assert nse_src["parsed"]["lot_size"] == 87 and bse_src["parsed"]["lot_size"] == 90   # dono bache
    (row,) = store.rows("ipos")
    assert row["lot_size"] == 87 and row["field_sources"]["lot_size"] == "nse"


def test_build_canonical_prefers_nse_and_derives_status():
    row = build_canonical("x", [
        ("bse", "2026-12-01", {"company_name": "Acme Ltd", "symbol": "544999", "board": "mainboard",
                               "open_date": "2026-12-01", "close_date": "2026-12-03",
                               "listing_date": "2026-12-08", "status": "open"}),
        ("nse", "2026-12-01", {"company_name": "Acme Industries Limited", "symbol": "ACME",
                               "board": "mainboard", "open_date": "2026-12-01", "status": "open"}),
    ], today=date(2026, 12, 9))
    assert row["symbol"] == "ACME" and row["primary_source"] == "nse"
    assert row["status"] == "listed"                      # BSE ki listing date se nikla
    assert row["field_sources"]["listing_date"] == "bse" and row["field_sources"]["status"] == "derived"
    assert row["issue_type"] == "unknown"


def test_build_canonical_requires_identity_fields():
    with pytest.raises(ValueError, match="zaroori"):
        build_canonical("x", [("nse", "2026-12-01", {"symbol": "ACME"})], today=TODAY)


def test_resolver_reports_orphans():
    r = Resolver([{"id": "a", "name_key": "x", "open_date": "2026-12-01", "board": "mainboard"}], [])
    assert r.orphan_ids() == ["a"]


# --- test ke liye stores --------------------------------------------------

class Flaky(MemoryStore):
    """`fail` me jo table hai us par agli upsert fail hoti hai (ek baar)."""

    def __init__(self):
        super().__init__()
        self.fail: set[str] = set()

    def upsert(self, table, rows, on_conflict):
        if table in self.fail:
            self.fail.discard(table)
            raise StoreError("simulated network failure")
        return super().upsert(table, rows, on_conflict)


class Recording(MemoryStore):
    """Har write yaad rakhta hai: (kind, table, rows)."""

    def __init__(self):
        super().__init__()
        self.writes: list[tuple] = []

    def upsert(self, table, rows, on_conflict):
        self.writes.append(("upsert", table, copy.deepcopy(rows)))
        return super().upsert(table, rows, on_conflict)

    def update_by_id(self, table, row_id, values):
        self.writes.append(("update", table, [copy.deepcopy(values)]))
        return super().update_by_id(table, row_id, values)


def snapshot(store):
    return copy.deepcopy({t: dict(rows) for t, rows in store.tables.items()})


NSE_KEY = ("nse", "ACME", "2026-12-01")
BSE_KEY = ("bse", "544999", "2026-12-01")
NSE_ID = deterministic_id(*NSE_KEY)
BSE_ID = deterministic_id(*BSE_KEY)


def store_with_orphan(cls=MemoryStore, **kw):
    """Ek canonical IPO jiska koi source record nahi."""
    store = cls()
    ingest(store, [rec(**kw)], TODAY, NOW)
    store.tables["ipo_sources"].clear()
    if isinstance(store, Recording):
        store.writes.clear()
    return store


# --- fix 1: bina source record wale canonical IPO se auto-merge nahi -------

def test_orphan_canonical_is_never_auto_merged_by_name_and_date():
    # regression: pehle BSE record chupchaap is orphan se jud jaata tha (name_date)
    store = store_with_orphan()
    stats = ingest(store, [bse()], TODAY, NOW)
    assert stats["ambiguous"] == 1 and "name_date" not in stats
    assert_flagged(store, BSE_KEY, "candidate_has_no_source", n_ipos=2)
    assert NSE_ID in sources(store)[BSE_KEY]["review_note"]
    assert sources(store)[BSE_KEY]["ipo_id"] == BSE_ID


def test_orphan_canonical_is_never_auto_merged_even_on_isin():
    store = store_with_orphan(isin="INE000A01011")
    stats = ingest(store, [bse(isin="INE000A01011")], TODAY, NOW)
    assert stats["ambiguous"] == 1 and "isin" not in stats
    assert_flagged(store, BSE_KEY, "candidate_has_no_source", n_ipos=2)


def test_orphan_that_blocked_a_match_is_itself_flagged_for_review():
    store = store_with_orphan()
    stats = ingest(store, [bse()], TODAY, NOW)
    assert stats["orphans_flagged"] == 1 and stats["orphans_before"] == 1
    orphan = ipos(store)[NSE_ID]
    assert orphan["needs_review"] is True
    (entry,) = orphan["review_history"]
    assert entry["event"] == "orphan_blocked_match"
    assert entry["note"] == "no_source_record; blocked=bse|544999|2026-12-01"
    assert orphan["company_name"] == "Acme Industries Limited"     # baaki row jaisi thi waisi


def test_orphan_flag_is_written_once_and_a_cleared_flag_stays_cleared():
    store = store_with_orphan()
    ingest(store, [bse()], TODAY, NOW)
    store.tables["ipos"][(NSE_ID,)]["needs_review"] = False        # insaan ne dekh liya
    before = snapshot(store)
    stats = ingest(store, [bse()], TODAY, NOW)
    assert "orphans_flagged" not in stats and snapshot(store) == before


def test_orphan_is_not_flagged_when_nothing_tries_to_match_it():
    store = store_with_orphan()
    ingest(store, [rec(symbol="OTHER", name="Other Company Limited")], TODAY, NOW)
    assert not ipos(store)[NSE_ID].get("needs_review")


def test_canonical_with_a_source_still_merges_as_before():
    store = MemoryStore()
    ingest(store, [rec()], TODAY, NOW)
    assert ingest(store, [bse()], TODAY, NOW)["name_date"] == 1 and len(store.rows("ipos")) == 1


def test_resolver_blocks_orphan_match_directly():
    r = Resolver([{"id": "a", "name_key": "acme industries", "open_date": "2026-12-01",
                   "close_date": "2026-12-03", "board": "mainboard", "price_max": 172.0}], [])
    d = r.resolve(bse())
    assert (d.method, d.ipo_id, d.flag) == ("ambiguous", BSE_ID, True)
    assert d.note == "candidate_has_no_source; candidates=a"
    assert r.blocked_orphans == {"a": [BSE_KEY]}


@pytest.mark.parametrize("second_run", [["nse", "bse"], ["bse", "nse"]])
def test_recovery_of_a_merged_pair_does_not_depend_on_record_order(second_run):
    # adhuri write: ipos me NSE wali row hai, ipo_sources khaali. Agli run me BSE record pehle
    # aaye to bhi NSE wala IPO orphan nahi maana jaana chahiye: woh isi batch me recover hota hai.
    both = {"nse": rec(lot_size=87), "bse": bse(allotment_date="2026-12-04")}
    store = Flaky()
    store.fail = {"ipo_sources"}
    with pytest.raises(StoreError):
        ingest(store, [both["nse"], both["bse"]], TODAY, NOW)
    assert len(store.rows("ipos")) == 1 and not store.rows("ipo_sources")

    stats = ingest(store, [both[s] for s in second_run], TODAY, NOW)
    assert stats["recovered"] == 1 and stats["name_date"] == 1 and "ambiguous" not in stats
    (row,) = store.rows("ipos")
    assert row["id"] == NSE_ID and not row.get("needs_review")
    assert {s["ipo_id"] for s in store.rows("ipo_sources")} == {NSE_ID}


# --- fix 2: recovery aur review ki yaad ------------------------------------

def ambiguous_pair(store):
    """NSE ka ACME, phir BSE ka wahi naam par alag price: BSE record ambiguous."""
    ingest(store, [rec()], TODAY, NOW)
    return ingest(store, [bse(price_max=999.0)], TODAY, NOW)


def test_ambiguity_survives_a_partial_write():
    # regression: pehle recovery ke baad match_method 'created' aur review_note khaali ho jaata tha
    clean = MemoryStore()
    ambiguous_pair(clean)

    store = Flaky()
    ingest(store, [rec()], TODAY, NOW)
    store.fail = {"ipo_sources"}
    with pytest.raises(StoreError):
        ingest(store, [bse(price_max=999.0)], TODAY, NOW)
    assert BSE_KEY not in sources(store) and ipos(store)[BSE_ID]["needs_review"] is True   # adhuri haalat

    stats = ingest(store, [bse(price_max=999.0)], TODAY, NOW)
    assert stats["recovered"] == 1 and stats["recovered_ambiguous"] == 1
    assert_flagged(store, BSE_KEY, "price_mismatch", n_ipos=2)
    assert len(ipos(store)[BSE_ID]["review_history"]) == 1          # dobara nahi juda
    assert snapshot(store) == snapshot(clean)


def test_recovery_of_a_clean_record_stays_clean():
    store = Flaky()
    store.fail = {"ipo_sources"}
    with pytest.raises(StoreError):
        ingest(store, [rec()], TODAY, NOW)
    stats = ingest(store, [rec()], TODAY, NOW)
    assert stats["recovered"] == 1 and "recovered_ambiguous" not in stats
    src = sources(store)[NSE_KEY]
    assert src["match_method"] == "created" and src["review_note"] is None
    assert not ipos(store)[NSE_ID].get("needs_review")


def test_first_flag_writes_reason_to_history():
    store = MemoryStore()
    ambiguous_pair(store)
    (entry,) = ipos(store)[BSE_ID]["review_history"]
    assert entry == {"at": NOW.isoformat(), "event": "flagged",
                     "note": f"price_mismatch; candidates={NSE_ID}",
                     "source": "bse", "source_symbol": "544999", "open_date": "2026-12-01"}
    assert "review_history" not in ipos(store)[NSE_ID]              # saaf IPO ko nahi chheda


def test_ambiguous_record_is_reevaluated_and_unchanged_result_changes_nothing():
    store = MemoryStore()
    ambiguous_pair(store)
    before = snapshot(store)
    stats = ingest(store, [bse(price_max=999.0)], TODAY, NOW)
    assert stats["known"] == 1 and stats["reevaluated"] == 1 and "review_changed" not in stats
    assert snapshot(store) == before


def test_reevaluation_records_a_changed_result_but_never_merges_or_clears():
    store = MemoryStore()
    ambiguous_pair(store)
    later = datetime(2026, 12, 3, 10, 0, tzinfo=UTC)
    stats = ingest(store, [bse(price_max=172.0)], TODAY, later)     # BSE ne price theek kar diya
    assert stats["reevaluated"] == 1 and stats["review_changed"] == 1
    assert len(store.rows("ipos")) == 2                              # apne aap merge nahi
    src = sources(store)[BSE_KEY]
    assert src["ipo_id"] == BSE_ID and src["match_method"] == "ambiguous"
    assert src["review_note"] == f"resolvable_name_date; candidates={NSE_ID}"
    row = ipos(store)[BSE_ID]
    assert row["needs_review"] is True
    assert [(e["event"], e["note"].split(";")[0], e["at"]) for e in row["review_history"]] == [
        ("flagged", "price_mismatch", NOW.isoformat()),             # purani wajah bachi rahi
        ("reevaluated", "resolvable_name_date", later.isoformat()),
    ]


def test_needs_review_is_not_cleared_when_the_ambiguity_disappears():
    store = MemoryStore()
    ambiguous_pair(store)
    store.tables["ipos"][(NSE_ID,)]["name_key"] = "renamed company"   # ummeedvaar ab sambandhit nahi
    stats = ingest(store, [bse(price_max=999.0)], TODAY, NOW)
    assert stats["review_changed"] == 1
    row = ipos(store)[BSE_ID]
    assert row["needs_review"] is True
    assert [e["note"] for e in row["review_history"]] == [
        f"price_mismatch; candidates={NSE_ID}", "no_candidates_now; candidates="]
    src = sources(store)[BSE_KEY]
    assert src["match_method"] == "ambiguous" and src["review_note"] == "no_candidates_now; candidates="


def test_manually_cleared_flag_stays_cleared_until_something_changes():
    store = MemoryStore()
    ambiguous_pair(store)
    store.tables["ipos"][(BSE_ID,)]["needs_review"] = False          # insaan ne dekh kar hataya
    ingest(store, [bse(price_max=999.0)], TODAY, NOW)                 # wahi wajah: dobara flag nahi
    assert ipos(store)[BSE_ID]["needs_review"] is False
    ingest(store, [bse(price_max=172.0)], TODAY, NOW)                 # nayi baat: dobara flag
    row = ipos(store)[BSE_ID]
    assert row["needs_review"] is True and len(row["review_history"]) == 2


def test_manual_decision_is_not_reevaluated():
    store = MemoryStore()
    ambiguous_pair(store)
    store.tables["ipo_sources"][BSE_KEY]["match_method"] = "manual"
    store.tables["ipos"][(BSE_ID,)]["needs_review"] = False
    before = snapshot(store)
    stats = ingest(store, [bse(price_max=172.0, close_date="2026-12-03")], TODAY, NOW)
    assert "reevaluated" not in stats
    after = snapshot(store)
    assert after["ipo_sources"][BSE_KEY]["match_method"] == "manual"
    assert after["ipos"][(BSE_ID,)]["needs_review"] is False
    assert after["ipos"][(BSE_ID,)]["review_history"] == before["ipos"][(BSE_ID,)]["review_history"]


def test_partial_write_during_reevaluation_does_not_duplicate_history():
    store = Flaky()
    ambiguous_pair(store)
    store.fail = {"ipo_sources"}
    with pytest.raises(StoreError):
        ingest(store, [bse(price_max=172.0)], TODAY, NOW)
    assert len(ipos(store)[BSE_ID]["review_history"]) == 2           # ipos me nayi wajah pahunch gayi
    assert "price_mismatch" in sources(store)[BSE_KEY]["review_note"]   # ipo_sources me purani

    stats = ingest(store, [bse(price_max=172.0)], TODAY, NOW)
    assert "review_changed" not in stats
    assert len(ipos(store)[BSE_ID]["review_history"]) == 2           # dobara nahi juda
    assert sources(store)[BSE_KEY]["review_note"] == f"resolvable_name_date; candidates={NSE_ID}"


def test_sync_never_writes_needs_review_false_or_shrinks_history():
    store = Recording()
    ambiguous_pair(store)
    ingest(store, [rec(), bse(price_max=999.0)], TODAY, NOW)
    ingest(store, [rec(price_max=180.0), bse(price_max=172.0)], TODAY, NOW)
    ingest(store, [rec(), bse(price_max=172.0), rec(symbol="ACMEIND")], TODAY, NOW)
    seen: dict[str, list] = {}
    for _, table, rows in store.writes:
        if table != "ipos":
            continue
        for row in rows:
            assert row.get("needs_review", True) is True             # ya to bheja hi nahi, ya true
            assert ("needs_review" in row) == ("review_history" in row)
            if "review_history" in row:
                old = seen.get(row["id"], [])
                assert row["review_history"][:len(old)] == old        # sirf aage judta hai
                seen[row["id"]] = row["review_history"]
    assert len(seen[BSE_ID]) >= 2


def test_candidate_ids_in_review_note_are_sorted():
    store = MemoryStore()
    ingest(store, [rec(symbol="ACME"), rec(symbol="ACMEIND")], TODAY, NOW)
    ingest(store, [bse()], TODAY, NOW)
    ids = sources(store)[BSE_KEY]["review_note"].split("candidates=")[1].split(",")
    assert len(ids) == 2 and ids == sorted(ids)
