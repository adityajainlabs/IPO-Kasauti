from unittest.mock import MagicMock

import pytest

from ipo_scrapers.store import (
    IncompleteReadError,
    MemoryStore,
    StoreError,
    SupabaseStore,
    error_text,
    group_by_keys,
    parse_content_range,
)


def make_store(status=201, chunk_size=500):
    session = MagicMock()
    session.post.return_value = MagicMock(status_code=status, text="boom")
    return SupabaseStore("https://x.supabase.co/", "KEY", session=session, chunk_size=chunk_size), session


def test_group_by_keys_separates_different_column_sets():
    rows = [{"symbol": "A", "x": 1}, {"symbol": "B"}, {"x": 2, "symbol": "C"}]
    groups = sorted(group_by_keys(rows), key=len)
    assert [len(g) for g in groups] == [1, 2]


def test_upsert_request_shape():
    store, session = make_store()
    assert store.upsert("ipos", [{"symbol": "A"}], on_conflict="symbol") == 1
    (url,), kw = session.post.call_args
    assert url == "https://x.supabase.co/rest/v1/ipos"
    assert kw["params"] == {"on_conflict": "symbol"}
    assert kw["headers"]["apikey"] == "KEY"
    assert kw["headers"]["Authorization"] == "Bearer KEY"
    assert "resolution=merge-duplicates" in kw["headers"]["Prefer"]
    assert kw["json"] == [{"symbol": "A"}]


def test_upsert_chunks_and_never_mixes_column_sets():
    store, session = make_store(chunk_size=2)
    rows = [{"symbol": str(i)} for i in range(5)] + [{"symbol": "x", "lot_size": 1}]
    assert store.upsert("ipos", rows, on_conflict="symbol") == 6
    bodies = [c.kwargs["json"] for c in session.post.call_args_list]
    assert sorted(len(b) for b in bodies) == [1, 1, 2, 2]
    assert all(len({frozenset(r) for r in b}) == 1 for b in bodies)


def test_upsert_raises_on_http_error():
    store, _ = make_store(status=401)
    with pytest.raises(StoreError, match="401"):
        store.upsert("ipos", [{"symbol": "A"}], on_conflict="symbol")


def test_upsert_empty_makes_no_request():
    store, session = make_store()
    assert store.upsert("ipos", [], on_conflict="symbol") == 0
    session.post.assert_not_called()


def test_upsert_passes_composite_conflict_target():
    store, session = make_store()
    store.upsert("ipo_sources", [{"source": "nse"}], on_conflict="source,source_symbol,open_date")
    assert session.post.call_args.kwargs["params"] == {"on_conflict": "source,source_symbol,open_date"}


AUTO = object()


def page_response(page, offset, total, content_range=AUTO, status=200):
    """PostgREST jaisa jawab: body + 'Content-Range: first-last/total'."""
    if content_range is AUTO:
        content_range = f"{offset}-{offset + len(page) - 1}/{total}" if page else f"*/{total}"
    headers = {} if content_range is None else {"Content-Range": content_range}
    return MagicMock(status_code=status, headers=headers, json=MagicMock(return_value=page), text="")


def make_reading_store(pages, page_size=2, total=None):
    """pages: rows ki list, ya pehle se bana response."""
    total = sum(len(p) for p in pages if isinstance(p, list)) if total is None else total
    responses, offset = [], 0
    for p in pages:
        if isinstance(p, list):
            responses.append(page_response(p, offset, total))
            offset += len(p)
        else:
            responses.append(p)
    session = MagicMock()
    session.get.side_effect = responses
    return SupabaseStore("https://x.supabase.co", "KEY", session=session, page_size=page_size), session


def test_select_reads_all_pages():
    store, session = make_reading_store([[{"id": 1}, {"id": 2}], [{"id": 3}, {"id": 4}], [{"id": 5}]])
    assert [r["id"] for r in store.select("ipos", "id")] == [1, 2, 3, 4, 5]
    offsets = [c.kwargs["params"]["offset"] for c in session.get.call_args_list]
    assert offsets == [0, 2, 4]
    params = session.get.call_args_list[0].kwargs["params"]
    assert params["select"] == "id" and params["order"] == "id" and params["limit"] == 2
    assert session.get.call_args_list[0].kwargs["headers"]["apikey"] == "KEY"


def test_select_stops_after_exactly_full_last_page():
    # total pata hai, isliye khaali page maangne ki zaroorat nahi
    store, session = make_reading_store([[{"id": 1}, {"id": 2}]])
    assert len(store.select("ipos", "id")) == 2 and session.get.call_count == 1


def test_select_empty_table():
    store, session = make_reading_store([[]])
    assert store.select("ipos", "id") == [] and session.get.call_count == 1


# --- read poora hua ya nahi (regression: chhota page = aakhri page maan liya jaata tha) ---

def test_select_asks_for_exact_count_on_every_page():
    store, session = make_reading_store([[{"id": 1}, {"id": 2}], [{"id": 3}]])
    store.select("ipos", "id")
    assert all(c.kwargs["headers"]["Prefer"] == "count=exact" for c in session.get.call_args_list)


def test_select_keeps_reading_when_server_caps_page_below_limit():
    # server ka max-rows (2) hamare page_size (1000) se chhota: pehle yahan 2 rows par ruk jaata tha
    store, session = make_reading_store([[{"id": 1}, {"id": 2}], [{"id": 3}, {"id": 4}], [{"id": 5}]],
                                        page_size=1000)
    assert [r["id"] for r in store.select("ipos", "id")] == [1, 2, 3, 4, 5]
    assert [c.kwargs["params"]["offset"] for c in session.get.call_args_list] == [0, 2, 4]


@pytest.mark.parametrize("content_range", [None, "", "0-1/*", "items 0-1/5", "garbage"])
def test_select_fails_closed_without_a_usable_total(content_range):
    store, _ = make_reading_store([page_response([{"id": 1}, {"id": 2}], 0, 5, content_range=content_range)])
    with pytest.raises(IncompleteReadError, match="Content-Range"):
        store.select("ipos", "id")


def test_select_detects_missing_rows_when_pages_run_out():
    # total 5 bataya, 2 rows ke baad khaali page
    store, _ = make_reading_store([[{"id": 1}, {"id": 2}], []], total=5)
    with pytest.raises(IncompleteReadError, match="2 rows mili, total 5"):
        store.select("ipos", "id")


def test_select_detects_more_rows_than_total():
    too_many = page_response([{"id": 1}, {"id": 2}, {"id": 3}], 0, 2, content_range="0-2/2")
    store, _ = make_reading_store([too_many])
    with pytest.raises(IncompleteReadError, match="adhura read"):
        store.select("ipos", "id")


def test_select_detects_table_changing_between_pages():
    store, _ = make_reading_store([page_response([{"id": 1}, {"id": 2}], 0, 5),
                                   page_response([{"id": 3}, {"id": 4}], 2, 6)])
    with pytest.raises(IncompleteReadError, match="badal gayi"):
        store.select("ipos", "id")


def test_select_detects_wrong_page_returned():
    # offset 2 maanga, server ne phir se 0-1 de diya
    store, _ = make_reading_store([page_response([{"id": 1}, {"id": 2}], 0, 4),
                                   page_response([{"id": 1}, {"id": 2}], 0, 4)])
    with pytest.raises(IncompleteReadError, match="galat page"):
        store.select("ipos", "id")


def test_select_detects_page_size_not_matching_its_range():
    store, _ = make_reading_store([page_response([{"id": 1}], 0, 4, content_range="0-1/4")])
    with pytest.raises(IncompleteReadError, match="galat page"):
        store.select("ipos", "id")


def test_select_detects_duplicate_rows_across_pages():
    store, _ = make_reading_store([[{"id": 1}, {"id": 2}], [{"id": 2}, {"id": 3}]])
    with pytest.raises(IncompleteReadError, match="do baar"):
        store.select("ipos", "id", key="id")


def test_select_detects_duplicates_on_composite_key():
    row = {"source": "nse", "source_symbol": "A", "open_date": "2026-12-01"}
    store, _ = make_reading_store([[row, {**row, "source_symbol": "B"}], [dict(row)]])
    with pytest.raises(IncompleteReadError, match="do baar"):
        store.select("ipo_sources", "source,source_symbol,open_date", key="source,source_symbol,open_date")


@pytest.mark.parametrize("body", [{"message": "timeout"}, None, "oops"])
def test_select_rejects_a_page_that_is_not_a_list(body):
    store, _ = make_reading_store([page_response(body, 0, 5, content_range="0-1/5")])
    with pytest.raises(IncompleteReadError, match="list nahi"):
        store.select("ipos", "id")


def test_select_rejects_a_page_that_is_not_json():
    bad = MagicMock(status_code=200, headers={"Content-Range": "0-1/5"},
                    json=MagicMock(side_effect=ValueError))
    store, _ = make_reading_store([bad])
    with pytest.raises(IncompleteReadError, match="JSON nahi"):
        store.select("ipos", "id")


def test_select_fails_when_a_later_page_fails():
    store, _ = make_reading_store([page_response([{"id": 1}, {"id": 2}], 0, 5),
                                   MagicMock(status_code=503, text="upstream timeout", headers={})])
    with pytest.raises(StoreError, match="503"):
        store.select("ipos", "id")


def test_incomplete_read_is_a_store_error():
    assert issubclass(IncompleteReadError, StoreError)


@pytest.mark.parametrize("value,expected", [
    ("0-999/2345", (0, 999, 2345)), ("1000-1999/2345", (1000, 1999, 2345)), ("*/0", (None, None, 0)),
])
def test_parse_content_range(value, expected):
    assert parse_content_range(value) == expected


# --- update_by_id ---------------------------------------------------------

def make_patching_store(status=200, body=None):
    session = MagicMock()
    body = [{"id": "a"}] if body is None else body
    session.patch.return_value = MagicMock(status_code=status, text="boom", json=MagicMock(return_value=body))
    return SupabaseStore("https://x.supabase.co", "KEY", session=session), session


def test_update_by_id_request_shape():
    store, session = make_patching_store()
    store.update_by_id("ipos", "a", {"needs_review": True})
    (url,), kw = session.patch.call_args
    assert url == "https://x.supabase.co/rest/v1/ipos"
    assert kw["params"] == {"id": "eq.a", "select": "id"}       # filter ke bina PATCH kabhi nahi
    assert kw["json"] == {"needs_review": True}
    assert kw["headers"]["apikey"] == "KEY" and "return=representation" in kw["headers"]["Prefer"]


def test_update_by_id_raises_on_http_error():
    store, _ = make_patching_store(status=403)
    with pytest.raises(StoreError, match="403"):
        store.update_by_id("ipos", "a", {"needs_review": True})


@pytest.mark.parametrize("body", [[], [{"id": "a"}, {"id": "b"}], {"id": "a"}])
def test_update_by_id_requires_exactly_one_row(body):
    store, _ = make_patching_store(body=body)
    with pytest.raises(StoreError, match="1 row"):
        store.update_by_id("ipos", "a", {"needs_review": True})


def test_memory_store_update_by_id():
    store = MemoryStore()
    store.upsert("ipos", [{"id": "a", "x": 1}], on_conflict="id")
    store.update_by_id("ipos", "a", {"needs_review": True})
    assert store.rows("ipos") == [{"id": "a", "x": 1, "needs_review": True}]
    with pytest.raises(StoreError):
        store.update_by_id("ipos", "missing", {"needs_review": True})


def test_select_raises_on_http_error():
    session = MagicMock()
    session.get.return_value = MagicMock(status_code=403, text="denied", headers={})
    with pytest.raises(StoreError, match="403"):
        SupabaseStore("https://x.supabase.co", "KEY", session=session).select("ipos", "id")


def test_error_messages_never_contain_the_key():
    session = MagicMock()
    session.post.return_value = MagicMock(status_code=401, text="bad jwt")
    with pytest.raises(StoreError) as e:
        SupabaseStore("https://x.supabase.co", "SUPER-SECRET", session=session).upsert(
            "ipos", [{"id": "a"}], on_conflict="id")
    assert "SUPER-SECRET" not in str(e.value)


def test_memory_store_merges_on_composite_key_and_returns_copies():
    store = MemoryStore()
    store.upsert("ipos", [{"id": "a", "x": 1, "meta": {"k": 1}}], on_conflict="id")
    store.upsert("ipos", [{"id": "a", "y": 2}], on_conflict="id")
    assert store.rows("ipos") == [{"id": "a", "x": 1, "y": 2, "meta": {"k": 1}}]
    got = store.select("ipos", "id,meta,missing")
    assert got == [{"id": "a", "meta": {"k": 1}, "missing": None}]
    got[0]["meta"]["k"] = 99                       # padhi hui copy badalne se store nahi badalna chahiye
    assert store.rows("ipos")[0]["meta"] == {"k": 1}


# --- error message: code + message, bheji hui row kabhi nahi --------------------

def test_error_text_uses_code_and_message_only():
    body = {"code": "23502", "message": 'null value in column "company_name" violates not-null constraint',
            "details": "Failing row contains (SECRET-ROW-DATA, 172, Acme).", "hint": "HINT-TEXT"}
    r = MagicMock(status_code=400, json=MagicMock(return_value=body), text=str(body))
    assert error_text(r) == '23502: null value in column "company_name" violates not-null constraint'


@pytest.mark.parametrize("call", ["upsert", "select", "update"])
def test_store_errors_do_not_echo_the_failing_row(call):
    body = {"code": "23502", "message": "not-null violation",
            "details": "Failing row contains (SECRET-ROW-DATA)."}
    bad = MagicMock(status_code=400, json=MagicMock(return_value=body), text=str(body), headers={})
    session = MagicMock()
    session.post.return_value = session.get.return_value = session.patch.return_value = bad
    store = SupabaseStore("https://x.supabase.co", "SUPER-SECRET", session=session)
    with pytest.raises(StoreError) as e:
        if call == "upsert":
            store.upsert("ipos", [{"id": "a"}], on_conflict="id")
        elif call == "select":
            store.select("ipos", "id")
        else:
            store.update_by_id("ipos", "a", {"needs_review": True})
    message = str(e.value)
    assert "400" in message and "23502" in message and "not-null violation" in message
    assert "SECRET-ROW-DATA" not in message and "SUPER-SECRET" not in message and "supabase.co" not in message


def test_error_text_handles_non_json_and_long_bodies():
    html = MagicMock(status_code=502, json=MagicMock(side_effect=ValueError), text="<html>" + "x" * 5000)
    assert error_text(html) == "(jawab JSON nahi tha)"
    long = MagicMock(status_code=400, json=MagicMock(return_value={"code": "X", "message": "m" * 5000}))
    assert len(error_text(long)) < 220
