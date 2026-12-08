"""NSE eIPO client, parser aur sync me uska judna. Koi network nahi: nakli session."""
import base64
import logging
from collections import Counter
from datetime import date

import pytest
import requests
from conftest import FakeNse

from ipo_scrapers import sync_ipos
from ipo_scrapers.eipo_client import (
    BASE_URLS,
    EipoAuthError,
    EipoClient,
    EipoConfig,
    EipoCredentials,
    EipoError,
    config_from_env,
    segment,
)
from ipo_scrapers.parse_eipo import (
    eipo_board,
    parse_catwise,
    parse_demand,
    parse_eipo_date,
    parse_ipo_master,
)
from ipo_scrapers.store import MemoryStore
from ipo_scrapers.sync_ipos import collect_nse_records, run

TODAY = date(2026, 12, 2)
PASSWORD = "Zcs@44556677"
CFG = EipoConfig(base_url=BASE_URLS["uat"], web=EipoCredentials("M0001", "U0001", PASSWORD),
                 query=EipoCredentials("M0001", "Q0001", "Query@123456"))


class Resp:
    def __init__(self, status=200, body=None, text=None):
        self.status_code, self._body, self._text = status, body, text

    def json(self):
        if self._body is None:
            raise ValueError("not json")
        return self._body


class FakeSession:
    """Har (method, path ka hissa) ke liye jawabon ki line. Har request yaad rakhta hai."""

    def __init__(self, routes):
        self.routes = {k: list(v) for k, v in routes.items()}
        self.headers = {}
        self.calls = []

    def request(self, method, url, headers=None, json=None, timeout=None):
        self.calls.append({"method": method, "url": url, "headers": dict(headers or {}), "json": json})
        for (m, part), queue in self.routes.items():
            if m == method and part in url:
                item = queue.pop(0) if len(queue) > 1 else queue[0]
                if isinstance(item, Exception):
                    raise item
                return item
        raise AssertionError(f"anjaani request {method} {url}")


def login_ok(token="tok-1"):
    return Resp(body={"member": "M0001", "loginId": "U0001", "status": "success",
                      "currentTime": "01-12-2026 09:00:00", "token": token})


def master_row(**over):
    row = {"symbol": "TESTIPO", "name": "Test Industries Limited", "issueType": "EQUITY",
           "lotSize": 40, "minBidQuantity": "40", "faceValue": 10.0, "minPrice": 350.0,
           "maxPrice": 368.0, "tickSize": 1, "cutoffPrice": 368.0,
           "biddingStartDate": "01-12-2026", "biddingEndDate": "03-12-2026",
           "dailyStartTime": "10:00:00", "dailyEndTime": "17:00:00", "isin": "INE121212121",
           "issueSize": 150000000, "registrar": "KFin Technologies Limited"}
    row.update(over)
    return row


def client(routes):
    session = FakeSession(routes)
    return EipoClient(CFG, session=session, sleep=lambda s: None), session


# --- config ----------------------------------------------------------------

def test_config_absent_means_eipo_off():
    assert config_from_env({}) is None
    assert config_from_env({"SUPABASE_URL": "x"}) is None
    assert config_from_env({"EIPO_ENV": "production", "EIPO_MEMBER": " "}) is None


def test_config_requires_explicit_environment():
    env = {"EIPO_MEMBER": "M1", "EIPO_LOGIN_ID": "U1", "EIPO_PASSWORD": "p"}
    with pytest.raises(ValueError, match="EIPO_ENV"):
        config_from_env(env)
    cfg = config_from_env({**env, "EIPO_ENV": "UAT"})
    assert cfg.base_url == "https://uat-ipo.nseindia.com/eipo"
    assert config_from_env({**env, "EIPO_ENV": "production"}).base_url == "https://eipo.nseindia.com/eipo"
    # query server ke alag credentials na hon to web wale
    assert cfg.query.login_id == "U1" and cfg.query.password == "p"


def test_config_partial_is_an_error_without_leaking_values():
    with pytest.raises(ValueError) as e:
        config_from_env({"EIPO_ENV": "uat", "EIPO_PASSWORD": "s3cret-value"})
    assert "EIPO_MEMBER" in str(e.value) and "s3cret-value" not in str(e.value)


def test_config_rejects_plain_http_base_url():
    env = {"EIPO_MEMBER": "M1", "EIPO_LOGIN_ID": "U1", "EIPO_PASSWORD": "p",
           "EIPO_BASE_URL": "http://121.241.2.63/eipo"}
    with pytest.raises(ValueError, match="https"):
        config_from_env(env)


def test_password_never_in_repr():
    assert PASSWORD not in repr(CFG) and PASSWORD not in repr(CFG.web)


# --- client ----------------------------------------------------------------

def test_login_then_master_uses_access_token():
    c, s = client({("POST", "/v1/login"): [login_ok("abc")],
                   ("GET", "/v1/ipomaster"): [Resp(body={"status": "success", "data": [master_row()]})]})
    rows = c.ipo_master()
    assert rows[0]["symbol"] == "TESTIPO"
    login, master = s.calls
    assert login["json"] == {"member": "M0001", "loginId": "U0001", "password": PASSWORD}
    assert master["headers"]["Access-Token"] == "abc"
    assert master["url"] == "https://uat-ipo.nseindia.com/eipo/v1/ipomaster"


def test_failed_login_is_auth_error_and_never_retried():
    c, s = client({("POST", "/v1/login"): [Resp(body={"status": "failed", "reason": "Invalid password"})]})
    with pytest.raises(EipoAuthError, match="Invalid password"):
        c.ipo_master()
    assert len(s.calls) == 1


def test_password_expired_is_clear():
    c, _ = client({("POST", "/v1/login"): [Resp(body={"status": "passwordExpired"})]})
    with pytest.raises(EipoAuthError, match="expire"):
        c.ipo_master()


def test_login_http_403_hints_at_whitelist():
    c, _ = client({("POST", "/v1/login"): [Resp(status=403)]})
    with pytest.raises(EipoAuthError, match="whitelist"):
        c.ipo_master()


def test_expired_token_relogins_once():
    c, s = client({("POST", "/v1/login"): [login_ok("t1"), login_ok("t2")],
                   ("GET", "/v1/ipomaster"): [Resp(status=401),
                                              Resp(body={"status": "success", "data": []})]})
    assert c.ipo_master() == []
    tokens = [x["headers"].get("Access-Token") for x in s.calls if "ipomaster" in x["url"]]
    assert tokens == ["t1", "t2"]


def test_repeated_401_stops_after_one_relogin():
    c, s = client({("POST", "/v1/login"): [login_ok("t1"), login_ok("t2")],
                   ("GET", "/v1/ipomaster"): [Resp(status=401)]})
    with pytest.raises(EipoError, match="HTTP 401"):
        c.ipo_master()
    assert sum(1 for x in s.calls if "login" in x["url"]) == 2


def test_no_records_is_empty_not_error():
    c, _ = client({("POST", "/v1/login"): [login_ok()],
                   ("GET", "/v1/ipomaster"): [Resp(body={"status": "failed", "reason": "No Records Found"})]})
    assert c.ipo_master() == []


def test_failed_status_is_error():
    c, _ = client({("POST", "/v1/login"): [login_ok()],
                   ("GET", "/v1/ipomaster"): [Resp(body={"status": "failed", "reason": "System error"})]})
    with pytest.raises(EipoError, match="System error"):
        c.ipo_master()


def test_network_error_message_has_no_url_or_secret():
    c, _ = client({("POST", "/v1/login"): [requests.ConnectionError(
        f"https://uat-ipo.nseindia.com/eipo/v1/login {PASSWORD}")]})
    with pytest.raises(EipoError) as e:
        c.ipo_master()
    assert "ConnectionError" in str(e.value)
    assert PASSWORD not in str(e.value) and "nseindia" not in str(e.value)


def test_close_logs_out_once():
    c, s = client({("POST", "/v1/login"): [login_ok()],
                   ("GET", "/v1/ipomaster"): [Resp(body={"status": "success", "data": []})],
                   ("GET", "/v1/logout"): [Resp(body={"status": "success"})]})
    with c:
        c.ipo_master()
    c.close()
    assert sum(1 for x in s.calls if "logout" in x["url"]) == 1


def test_query_api_uses_basic_auth_and_encodes_symbol():
    body = {"symbol": "A&B", "status": "success", "demand": [
        {"category": "RETAIL", "subCategory": "IND", "quantity": 500, "bidCount": 5}]}
    c, s = client({("GET", "/mktdata/v1/catwise/"): [Resp(body=body)]})
    assert c.catwise("A&B")[0]["quantity"] == 500
    (call,) = s.calls
    assert call["url"].endswith("/eipo/mktdata/v1/catwise/A%26B")
    raw = base64.b64decode(call["headers"]["Authorization"].removeprefix("Basic ")).decode()
    assert raw == "M0001^Q0001:Query@123456"
    assert "Access-Token" not in call["headers"]


def test_throttle_spaces_calls():
    waits, t = [], [0.0]
    session = FakeSession({("GET", "/mktdata/v1/demand/"): [Resp(body={"status": "success", "demand": []})]})
    c = EipoClient(CFG, session=session, min_interval=0.6,
                   sleep=lambda s: (waits.append(s), t.__setitem__(0, t[0] + s)), clock=lambda: t[0])
    c.demand("X")
    c.demand("X")
    assert waits == [pytest.approx(0.6)]


def test_segment_encodes_slash_and_space():
    assert segment("01-12-2026 09:30:00") == "01-12-2026%2009%3A30%3A00"
    assert segment("A/B") == "A%2FB"


# --- parse ------------------------------------------------------------------

def test_parse_master_mainboard():
    row = parse_ipo_master(master_row(), TODAY)
    assert row == {"symbol": "TESTIPO", "company_name": "Test Industries Limited", "board": "mainboard",
                   "price_min": 350.0, "price_max": 368.0, "face_value": 10.0, "lot_size": 40,
                   "isin": "INE121212121", "registrar": "KFin Technologies Limited",
                   "open_date": "2026-12-01", "close_date": "2026-12-03", "status": "open"}
    assert "issue_size_shares" not in row   # unit pakka nahi, jaan-boojh kar nahi


def test_parse_master_sme_and_skips():
    assert parse_ipo_master(master_row(subType="SME"), TODAY)["board"] == "sme"
    for over in ({"issueType": "DEBT"}, {"issueType": "RIGHTS"},
                 {"issueType": "EQUITY", "subType": "Call Money"}, {"biddingStartDate": ""},
                 {"symbol": " "}, {"name": None}):
        assert parse_ipo_master(master_row(**over), TODAY) is None


def test_parse_master_drops_zero_prices_and_bad_isin():
    row = parse_ipo_master(master_row(minPrice=0, maxPrice="0", isin="INE1"), TODAY)
    assert "price_min" not in row and "price_max" not in row and "isin" not in row


def test_parse_eipo_date():
    assert parse_eipo_date("03-01-2019") == date(2019, 1, 3)
    assert parse_eipo_date("15-05-2021 09:34:15") == date(2021, 5, 15)
    assert parse_eipo_date("2019-01-03") is None and parse_eipo_date(None) is None


def test_board():
    assert eipo_board({"issueType": "equity"}) == "mainboard"
    assert eipo_board({"issueType": "REITS"}) is None


def test_parse_catwise_and_demand():
    cats = parse_catwise([{"category": "QIB", "subCategory": "FII", "quantity": 200, "bidCount": 2},
                          {"category": "retail", "subcategory": "ind", "quantity": "500", "bidCount": 5},
                          {"category": ""}])
    assert cats == [{"category": "QIB", "sub_category": "FII", "quantity": 200, "bid_count": 2},
                    {"category": "RETAIL", "sub_category": "IND", "quantity": 500, "bid_count": 5}]
    dem = parse_demand([{"cutOffIndicator": True, "absoluteQuantity": 100, "cumulativeQuantity": 100,
                         "absoluteBidCount": 1},
                        {"cutOffIndicator": False, "price": 121.0, "absoluteQuantity": 200,
                         "cumulativeQuantity": 300, "absoluteBidCount": 2}])
    assert dem[0] == {"cut_off": True, "price": None, "quantity": 100,
                      "cumulative_quantity": 100, "bid_count": 1}
    assert dem[1]["price"] == 121.0 and dem[1]["cumulative_quantity"] == 300


# --- sync ke saath ------------------------------------------------------------

class FakeEipo:
    def __init__(self, rows=None, error=None):
        self.rows, self.error = rows or [], error

    def ipo_master(self):
        if self.error:
            raise self.error
        return self.rows


def test_eipo_overrides_website_fields_and_adds_isin():
    # MATANGI website par lot 87 aur registrar Bigshare hai; eIPO ka data jeetna chahiye
    eipo = FakeEipo([master_row(symbol="MATANGI", name="Matangi Rubber Limited", lotSize=88,
                                registrar="Bigshare Services Pvt Ltd", isin="INE0ABC01011",
                                biddingStartDate="01-12-2026", biddingEndDate="03-12-2026",
                                subType="SME")])
    records, stats = collect_nse_records(FakeNse(), TODAY, eipo)
    (m,) = [r for r in records if r.source_symbol == "MATANGI"]
    assert m.fields["lot_size"] == 88 and m.isin == "INE0ABC01011"
    assert m.fields["registrar"] == "Bigshare Services Pvt Ltd"
    assert "eipo" in m.payload and "live" in m.payload
    assert stats["eipo_rows"] == 1


def test_eipo_only_issue_becomes_a_record():
    eipo = FakeEipo([master_row(symbol="NEWONE", biddingStartDate="10-12-2026", biddingEndDate="12-12-2026")])
    store = MemoryStore()
    stats = run(FakeNse(), store, today=TODAY, eipo=eipo)
    (row,) = [r for r in store.rows("ipos") if r["symbol"] == "NEWONE"]
    assert row["status"] == "upcoming" and row["isin"] == "INE121212121" and row["lot_size"] == 40
    assert stats["eipo_rows"] == 1


def test_eipo_network_failure_falls_back_to_website(caplog):
    caplog.set_level(logging.WARNING)
    store = MemoryStore()
    stats = run(FakeNse(), store, today=TODAY, eipo=FakeEipo(error=EipoError("eIPO ipomaster: HTTP 502")))
    assert stats["eipo_failed"] == 1 and stats["records"] == 57
    assert "website ke data" in caplog.text


def test_eipo_auth_failure_stops_the_run_before_any_write():
    store = MemoryStore()
    with pytest.raises(EipoAuthError):
        run(FakeNse(), store, today=TODAY, eipo=FakeEipo(error=EipoAuthError("eIPO login fail: x")))
    assert store.rows("ipos") == []


def test_website_failure_with_eipo_data_continues():
    class BrokenNse(FakeNse):
        def past_issues(self):
            from ipo_scrapers.nse_client import NseError
            raise NseError("blocked")
    store = MemoryStore()
    stats = run(BrokenNse(), store, today=TODAY, eipo=FakeEipo([master_row()]))
    assert stats["website_failed"] == 1 and [r["symbol"] for r in store.rows("ipos")] == ["TESTIPO"]


def test_website_failure_without_eipo_still_fails():
    class BrokenNse(FakeNse):
        def past_issues(self):
            from ipo_scrapers.nse_client import NseError
            raise NseError("blocked")
    from ipo_scrapers.nse_client import NseError
    with pytest.raises(NseError):
        run(BrokenNse(), MemoryStore(), today=TODAY, eipo=FakeEipo([]))


def test_without_eipo_nothing_changes():
    a, sa = collect_nse_records(FakeNse(), TODAY)
    b, sb = collect_nse_records(FakeNse(), TODAY, None)
    assert [r.fields for r in a] == [r.fields for r in b] and not any(k.startswith("eipo") for k in sa)
    assert isinstance(sb, Counter)


def test_main_reports_bad_eipo_config_with_exit_2(monkeypatch, caplog):
    monkeypatch.setenv("EIPO_ENV", "uat")
    monkeypatch.setenv("EIPO_PASSWORD", "very-secret-pw")
    for n in ("EIPO_MEMBER", "EIPO_LOGIN_ID", "EIPO_BASE_URL"):
        monkeypatch.delenv(n, raising=False)
    monkeypatch.setattr(sync_ipos, "load_env", lambda path: None)
    caplog.set_level(logging.ERROR)
    assert sync_ipos.main(["--dry-run"]) == 2
    assert "EIPO_MEMBER" in caplog.text and "very-secret-pw" not in caplog.text


def test_main_eipo_login_failure_exits_2_and_redacts(monkeypatch, caplog):
    env = {"EIPO_ENV": "uat", "EIPO_MEMBER": "M1", "EIPO_LOGIN_ID": "U1", "EIPO_PASSWORD": "pw-XYZ-123"}
    for k, v in env.items():
        monkeypatch.setenv(k, v)
    monkeypatch.delenv("EIPO_BASE_URL", raising=False)
    monkeypatch.setattr(sync_ipos, "load_env", lambda path: None)
    monkeypatch.setattr(sync_ipos, "NseClient", FakeNse)

    class Broken:
        def __init__(self, cfg):
            pass

        def __enter__(self):
            return FakeEipo(error=EipoAuthError("eIPO login fail: bad pw-XYZ-123"))

        def __exit__(self, *a):
            return False
    monkeypatch.setattr(sync_ipos, "EipoClient", Broken)
    caplog.set_level(logging.INFO)
    assert sync_ipos.main(["--dry-run"]) == 2
    assert "pw-XYZ-123" not in caplog.text and "<redacted>" in caplog.text
