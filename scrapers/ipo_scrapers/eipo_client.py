"""NSE eIPO ki member APIs ka client (scraping ki jagah asli API).

Do alag servers, do alag login tareeke:

* WEB API ("EIPO-WEB API" doc, v1.20.7): pehle POST /v1/login, jawab me token milta hai,
  phir har call me header `Access-Token`. Token 1 ghante idle rehne par expire hota hai.
  Hum sirf padhne wali calls karte hain: ipomaster, holidaymaster. Bid lagane wali
  (transactions/add waghera) calls is client me jaan-boojh kar NAHI hain.
* Query server ("EIPO Query API" doc, v1.0.3.1): har call me `Authorization: Basic
  base64(member^loginId:password)`. Isse subscription (demand, catwise) milta hai.

Suraksha ke niyam:
* Login kabhi apne aap dobara try nahi hota jab NSE "failed" bole: 5 galat password par
  account lock ho jaata hai. Ek galat login = EipoAuthError = run band.
* Password, token aur Authorization header kabhi kisi message ya log me nahi jaate.
* Sirf v1 (Basic Security). v2 (RSA + AES) ke liye NSE ke saath keys badalni padti hain.
"""
from __future__ import annotations

import base64
import os
import threading
import time
from dataclasses import dataclass, field
from urllib.parse import quote

import requests

BASE_URLS = {
    "uat": "https://uat-ipo.nseindia.com/eipo",
    "production": "https://eipo.nseindia.com/eipo",
}
API_VERSION = "v1"
USER_AGENT = "ipo-kasauti-sync/0.1"
# NSE ki seema: login 2/sec per user. Hum ek run me ek hi baar login karte hain, phir bhi
# do calls ke beech kam se kam itna gap rakhte hain taaki kisi bhi seema ke paas na jaayein.
MIN_INTERVAL_SECONDS = 0.6


class EipoError(RuntimeError):
    """eIPO se jawab nahi mila ya samajh nahi aaya. Message me koi secret nahi hota."""


class EipoAuthError(EipoError):
    """Login nahi hua (galat password, user disabled, password expired). Dobara try MAT karo."""


@dataclass(frozen=True)
class EipoCredentials:
    member: str
    login_id: str
    password: str = field(repr=False)

    def __post_init__(self) -> None:
        if not (self.member and self.login_id and self.password):
            raise ValueError("eIPO credentials adhure hain")


@dataclass(frozen=True)
class EipoConfig:
    base_url: str
    web: EipoCredentials
    query: EipoCredentials        # query server ke credentials alag mil sakte hain

    @property
    def secrets(self) -> tuple[str, ...]:
        return tuple({self.web.password, self.query.password})


def config_from_env(env: dict[str, str] | None = None) -> EipoConfig | None:
    """EIPO_* variables se config. Ek bhi credential set nahi = None (eIPO band, sirf website).

    Sirf EIPO_ENV / EIPO_BASE_URL set hona "band" hi hai (CI me variable pehle, secrets baad me).
    Koi credential set ho par baaki adhure hon to ValueError: chupchaap website par lautna galti
    chhupa deta. Value kabhi error message me nahi aati, sirf variable ka naam.
    """
    env = dict(os.environ if env is None else env)
    get = lambda name: (env.get(name) or "").strip()  # noqa: E731
    names = ("EIPO_MEMBER", "EIPO_LOGIN_ID", "EIPO_PASSWORD", "EIPO_QUERY_LOGIN_ID", "EIPO_QUERY_PASSWORD")
    if not any(get(n) for n in names):
        return None

    missing = [n for n in ("EIPO_MEMBER", "EIPO_LOGIN_ID", "EIPO_PASSWORD") if not get(n)]
    if missing:
        raise ValueError(f"eIPO ke liye ye variables bhi chahiye: {', '.join(missing)}")

    base_url = get("EIPO_BASE_URL")
    if base_url:
        if not base_url.startswith("https://"):
            raise ValueError("EIPO_BASE_URL https:// se shuru hona chahiye")
    else:
        env_name = get("EIPO_ENV").lower()
        if env_name not in BASE_URLS:
            # production galti se na lage: environment saaf-saaf batana zaroori
            raise ValueError("EIPO_ENV 'uat' ya 'production' hona chahiye (ya EIPO_BASE_URL do)")
        base_url = BASE_URLS[env_name]

    web = EipoCredentials(get("EIPO_MEMBER"), get("EIPO_LOGIN_ID"), get("EIPO_PASSWORD"))
    query = EipoCredentials(get("EIPO_MEMBER"), get("EIPO_QUERY_LOGIN_ID") or web.login_id,
                            get("EIPO_QUERY_PASSWORD") or web.password)
    return EipoConfig(base_url=base_url.rstrip("/"), web=web, query=query)


def segment(value: str) -> str:
    """URL path ka ek hissa, percent-encoded (doc ka niyam 2). '/' bhi encode hota hai."""
    return quote(str(value), safe="")


def eipo_datetime(value) -> str:
    """datetime -> 'dd-MM-yyyy HH:mm:ss' (IST, jaisa NSE chahta hai)."""
    return value.strftime("%d-%m-%Y %H:%M:%S")


class EipoClient:
    """Ek run = ek session. `with EipoClient(cfg) as c:` aakhir me logout bhi kar deta hai."""

    def __init__(self, config: EipoConfig, session: requests.Session | None = None,
                 timeout: int = 20, min_interval: float = MIN_INTERVAL_SECONDS,
                 sleep=time.sleep, clock=time.monotonic) -> None:
        self.config = config
        self.session = session or requests.Session()
        self.session.headers.update({"Content-Type": "application/json", "User-Agent": USER_AGENT,
                                     "Accept": "application/json"})
        self.timeout = timeout
        self.min_interval = min_interval
        self._sleep, self._clock = sleep, clock
        self._last_call: float | None = None
        self._lock = threading.Lock()
        self._token: str | None = None
        self._logins = 0

    # --- context manager -------------------------------------------------
    def __enter__(self) -> EipoClient:
        return self

    def __exit__(self, *exc) -> None:
        self.close()

    def close(self) -> None:
        if self._token:
            try:
                self._web("GET", "logout", auth=True, relogin=False)
            except EipoError:
                pass  # session waise bhi 1 ghante me khatam ho jaata hai
            self._token = None

    # --- HTTP -------------------------------------------------------------
    def _throttle(self) -> None:
        with self._lock:
            now = self._clock()
            if self._last_call is not None:
                wait = self.min_interval - (now - self._last_call)
                if wait > 0:
                    self._sleep(wait)
                    now = self._clock()
            self._last_call = now

    def _request(self, method: str, url: str, what: str, headers: dict | None = None,
                 json_body: dict | None = None):
        self._throttle()
        try:
            r = self.session.request(method, url, headers=headers or {}, json=json_body,
                                     timeout=self.timeout)
        except requests.RequestException as e:
            # requests ke message me URL hota hai; secret nahi, par sirf kism kaafi hai
            raise EipoError(f"eIPO {what}: network error ({type(e).__name__})") from None
        if r.status_code == 429:
            raise EipoError(f"eIPO {what}: rate limit (HTTP 429)")
        if r.status_code in (401, 403):
            return r.status_code, None
        if r.status_code >= 300:
            raise EipoError(f"eIPO {what}: HTTP {r.status_code}")
        try:
            return r.status_code, r.json()
        except ValueError:
            raise EipoError(f"eIPO {what}: jawab JSON nahi tha") from None

    def login(self) -> None:
        if self._logins >= 2:
            # ek run me do se zyada login ka matlab kuch gadbad hai: account lock se bachao
            raise EipoAuthError("eIPO login: is run me pehle hi 2 baar login ho chuka, ruk rahe hain")
        self._logins += 1
        creds = self.config.web
        status, body = self._request(
            "POST", f"{self.config.base_url}/{API_VERSION}/login", "login",
            json_body={"member": creds.member, "loginId": creds.login_id, "password": creds.password})
        if body is None:
            raise EipoAuthError(f"eIPO login: HTTP {status} (IP whitelist / credentials jaancho)")
        state = str(body.get("status") or "")
        if state == "success" and body.get("token"):
            self._token = str(body["token"])
            return
        if state == "passwordExpired":
            raise EipoAuthError("eIPO login: password expire ho gaya, NSE portal par badlo")
        reason = str(body.get("reason") or "kaaran nahi bataya")[:100]
        raise EipoAuthError(f"eIPO login fail: {reason}")

    def _web(self, method: str, path: str, auth: bool = True, relogin: bool = True,
             json_body: dict | None = None) -> dict:
        if auth and not self._token:
            self.login()
        url = f"{self.config.base_url}/{API_VERSION}/{path}"
        what = path.split("/", 1)[0]
        headers = {"Access-Token": self._token} if auth else {}
        status, body = self._request(method, url, what, headers=headers, json_body=json_body)
        if body is None:
            if status == 401 and relogin:
                # token expire (1 ghanta idle): ek baar naya login, phir wahi call
                self._token = None
                return self._web(method, path, auth, relogin=False, json_body=json_body)
            raise EipoError(f"eIPO {what}: HTTP {status}")
        if not isinstance(body, dict):
            raise EipoError(f"eIPO {what}: jawab object nahi tha")
        return body

    @staticmethod
    def _ok(body: dict, what: str, key: str) -> list:
        if body.get("status") != "success":
            reason = str(body.get("reason") or "")[:100]
            if reason.lower().startswith("no record"):
                return []
            raise EipoError(f"eIPO {what}: status={body.get('status')!r} {reason}".rstrip())
        rows = body.get(key)
        if rows is None:
            return []
        if not isinstance(rows, list):
            raise EipoError(f"eIPO {what}: '{key}' list nahi hai")
        return rows

    # --- WEB API (sirf padhna) --------------------------------------------
    def heartbeat(self) -> None:
        body = self._web("GET", "heartbeat")
        if body.get("status") != "success":
            raise EipoError("eIPO heartbeat fail")

    def ipo_master(self) -> list[dict]:
        """Saare issues jo NSE eIPO par set hain (EQUITY, DEBT, RIGHTS, REITS, INVIT)."""
        return self._ok(self._web("GET", "ipomaster"), "ipomaster", "data")

    def holiday_master(self, from_date, to_date) -> list[dict]:
        path = (f"holidaymaster/{segment(from_date.strftime('%d-%m-%Y'))}"
                f"/{segment(to_date.strftime('%d-%m-%Y'))}")
        return self._ok(self._web("GET", path), "holidaymaster", "data")

    # --- Query server: subscription --------------------------------------
    def _query(self, kind: str, symbol: str) -> dict:
        creds = self.config.query
        raw = f"{creds.member}^{creds.login_id}:{creds.password}".encode()
        headers = {"Authorization": "Basic " + base64.b64encode(raw).decode()}
        url = f"{self.config.base_url}/mktdata/{API_VERSION}/{kind}/{segment(symbol)}"
        status, body = self._request("GET", url, kind, headers=headers)
        if body is None:
            raise EipoAuthError(f"eIPO {kind}: HTTP {status} (query server ke credentials jaancho)")
        if not isinstance(body, dict):
            raise EipoError(f"eIPO {kind}: jawab object nahi tha")
        return body

    def demand(self, symbol: str) -> list[dict]:
        """Har price point par bid quantity (absolute aur cumulative)."""
        return self._ok(self._query("demand", symbol), "demand", "demand")

    def catwise(self, symbol: str) -> list[dict]:
        """Category / sub-category wise kul demand (QIB, NIB, RETAIL/INDIV ...)."""
        return self._ok(self._query("catwise", symbol), "catwise", "demand")
