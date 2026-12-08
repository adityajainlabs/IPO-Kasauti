"""Job: NSE se IPO laakar `ipos` (canonical) aur `ipo_sources` (exchange record) me upsert karna.

Chalao (scrapers/ folder se):
    python -m ipo_scrapers.sync_ipos --dry-run     # database ko haath nahi lagata
    python -m ipo_scrapers.sync_ipos               # SUPABASE_URL + SUPABASE_SECRET_KEY chahiye
    python -m ipo_scrapers.sync_ipos --only nse:SYMBOL:2026-12-02    # sirf ek record (canary)

NSE eIPO (member API) ke EIPO_* variables set hon to ipomaster bhi padha jaata hai: uske fields
(tareekhein, price band, lot, face value, ISIN, registrar) website wale data par bhaari padte hain.
eIPO na chale (network, HTTP) to sync website ke data se chalti rehti hai; login hi fail ho to
run band, kyunki baar-baar galat login se NSE account lock kar deta hai.
"""
from __future__ import annotations

import argparse
import base64
import json
import logging
import os
import sys
import traceback
from collections import Counter, defaultdict
from datetime import UTC, date, datetime
from pathlib import Path

import requests

from .eipo_client import EipoAuthError, EipoClient, EipoError, config_from_env
from .nse_client import NseClient, NseError
from .parse import detail_info, parse_detail, parse_issue, parse_past_issue, today_ist
from .parse_eipo import parse_ipo_master
from .resolver import CANON_FIELDS, Resolver, SourceRecord, build_canonical, review_entry
from .store import IncompleteReadError, MemoryStore, StoreError, SupabaseStore

log = logging.getLogger("sync_ipos")
SOURCE_KEY = "source,source_symbol,open_date"
NEEDS_DETAIL = ("upcoming", "open", "closed")  # closed: allotment ke liye registrar chahiye
# ipos ke woh columns jo sync likhti hai (updated_at aur review ke columns chhod kar).
# Inhi se tay hota hai ki row sach me badli ya nahi.
DATA_COLUMNS = (*CANON_FIELDS, "name_key", "primary_source", "status", "field_sources")


class SyncError(RuntimeError):
    """Sync ki apni jaanch fail hui (NSE khaali, orphan bache). Run safal nahi maani jaati."""


def _non_null(d: dict) -> dict:
    return {k: v for k, v in d.items() if v is not None}


def _better(a: dict, b: dict) -> dict:
    """Ek hi key ki do rows me se behtar: listing date wali, phir zyada bhari hui."""
    def score(row: dict) -> tuple[int, int]:
        return (1 if row.get("listing_date") else 0, len(_non_null(row)))
    return b if score(b) > score(a) else a


def collect_eipo_rows(eipo, today: date, stats: Counter) -> dict[tuple, tuple[dict, dict]]:
    """eIPO ipomaster -> {(symbol, open_date): (fields, raw)}. Login fail ho to EipoAuthError
    upar jaata hai (run band); baaki eIPO galti par khaali dict aur warning."""
    try:
        master = eipo.ipo_master()
    except EipoAuthError:
        raise
    except EipoError as e:
        stats["eipo_failed"] += 1
        log.warning("eIPO ipomaster nahi mila, sirf website ke data se chal rahe hain: %s", e)
        return {}
    out: dict[tuple, tuple[dict, dict]] = {}
    for raw in master:
        row = parse_ipo_master(raw, today) if isinstance(raw, dict) else None
        if not row:
            stats["eipo_skipped"] += 1   # DEBT, RIGHTS, REIT ... ya adhuri row
            continue
        key = (row["symbol"], row["open_date"])
        if key in out:
            stats["eipo_duplicate_rows"] += 1
        out[key] = (row, raw)
    stats["eipo_rows"] = len(out)
    return out


def collect_nse_records(nse, today: date, eipo=None) -> tuple[list[SourceRecord], Counter]:
    """NSE ki teeno lists (past, upcoming, open) + detail + (ho to) eIPO se SourceRecord banana."""
    stats: Counter = Counter()
    fields: dict[tuple, dict] = {}
    payload: dict[tuple, dict] = defaultdict(dict)

    eipo_rows = collect_eipo_rows(eipo, today, stats) if eipo is not None else {}
    try:
        past, upcoming, current = nse.past_issues(), nse.upcoming_issues(), nse.current_issues()
    except NseError as e:
        if not eipo_rows:
            raise
        # eIPO ka data aa gaya: website ke bina bhi khule/aane wale IPO update ho sakte hain
        stats["website_failed"] += 1
        log.warning("NSE website ki lists nahi mili, sirf eIPO ke data se chal rahe hain: %s", e)
        past, upcoming, current = [], [], []

    for raw in past:
        row = parse_past_issue(raw, today)
        if not row:
            stats["skipped"] += 1
            continue
        key = (row["symbol"], row["open_date"])
        if key in fields:
            stats["duplicate_rows"] += 1  # NSE ki list me wahi issue do baar
            if _better(fields[key], row) is row:
                fields[key], payload[key]["past"] = row, raw
        else:
            fields[key], payload[key]["past"] = row, raw

    for raw in [*upcoming, *current]:
        row = parse_issue(raw, today)
        if not row:
            stats["skipped"] += 1
            continue
        key = (row["symbol"], row["open_date"])
        # live list ka taaza data upar, past list ke extra fields (listing date) bache rahein
        fields[key] = {**fields.get(key, {}), **_non_null(row)}
        payload[key]["live"] = raw

    for key, (row, raw) in eipo_rows.items():
        # eIPO exchange ka apna master data hai: website wale par bhaari
        fields[key] = {**fields.get(key, {}), **row}
        payload[key]["eipo"] = raw

    records = []
    for key, row in fields.items():
        detail_payload = None
        if row["status"] in NEEDS_DETAIL:
            try:
                detail = nse.detail(row["symbol"], "SME" if row["board"] == "sme" else "EQ")
                row.update(parse_detail(detail))
                detail_payload = detail_info(detail)
            except NseError as e:
                # upcoming IPO ka detail page kai baar abhi bana nahi hota
                stats["detail_failed"] += 1
                log.warning("detail nahi mila %s: %s", row["symbol"], e)
            if key in eipo_rows:
                row.update(eipo_rows[key][0])   # detail page bhi eIPO ko nahi badal sakta
        records.append(SourceRecord(
            source="nse", source_symbol=row["symbol"], open_date=row["open_date"],
            name=row["company_name"], fields=row, payload=dict(payload[key]),
            detail_payload=detail_payload, isin=row.get("isin"),
        ))
    stats["records"] = len(records)
    return records, stats


def _same(a, b) -> bool:
    if isinstance(a, bool) or isinstance(b, bool):
        return a is b
    if isinstance(a, int | float) and isinstance(b, int | float):
        return float(a) == float(b)          # database numeric 172 aur hamara 172.0 ek hi hain
    return a == b


def unchanged(existing: dict, row: dict) -> bool:
    """Kya nayi canonical row database wali row jaisi hi hai (har data column me)?"""
    return all(_same(existing.get(col), row.get(col)) for col in DATA_COLUMNS)


def count_orphans(store) -> int:
    """Database me abhi kitne canonical IPO bina source record ke hain. Taaza, poora read."""
    ipos = store.select("ipos", "id", key="id")
    sources = store.select("ipo_sources", "ipo_id,source,source_symbol,open_date", key=SOURCE_KEY)
    linked = {row["ipo_id"] for row in sources}
    return sum(1 for row in ipos if row["id"] not in linked)


def read_existing(store) -> tuple[list[dict], list[dict]]:
    """Dono tables poori padhna. Read adhura ho to IncompleteReadError: kuch likhne se pehle.

    Resolver ka har faisla is baat par tika hai ki use saare maujooda IPO dikhe. Adhure read par
    woh maujooda IPO ko "naya" samajh kar duplicate bana dega, isliye adhura read = sync band.
    """
    ipos = store.select("ipos", ",".join(("id", *DATA_COLUMNS, "review_history")), key="id")
    sources = store.select(
        "ipo_sources", "ipo_id,source,source_symbol,open_date,parsed,match_method,review_note",
        key=SOURCE_KEY)
    # foreign key ki wajah se har ipo_sources row ka ipo database me zaroor hai. Hamare read me
    # na mile to ipos ka read adhura hai (ya do reads ke beech kisi aur ne likha).
    known = {row["id"] for row in ipos}
    dangling = sorted({str(row["ipo_id"]) for row in sources if row["ipo_id"] not in known})
    if dangling:
        raise IncompleteReadError(
            f"ipos ka read adhura: {len(dangling)} ipo_sources rows ke ipo nahi mile (jaise {dangling[0]})")
    return ipos, sources


def ingest(store, records: list[SourceRecord], today: date, now: datetime) -> Counter:
    """Kisi bhi source ke records ko canonical IPO se jodna aur dono tables me likhna.

    Pehle sab kuch padha aur jaancha jaata hai; koi bhi read adhura ho to ek bhi write nahi hoti.
    Likhne ka kram: pehle ipos, phir ipo_sources (foreign key). Beech me ruk jaaye to agli
    run usi UUID par dobara likhti hai, isliye duplicate nahi banta. Review ki wajah ipos me
    (review_history) jaati hai, isliye woh bhi adhuri write me bachi rehti hai.
    """
    stats: Counter = Counter()
    stamp = now.isoformat()

    existing_ipos, existing_sources = read_existing(store)
    existing_by_id = {row["id"]: row for row in existing_ipos}
    history = {row["id"]: list(row.get("review_history") or []) for row in existing_ipos}
    resolver = Resolver(existing_ipos, existing_sources)

    orphans = resolver.orphan_ids()
    if orphans:
        stats["orphans_before"] = len(orphans)
        log.warning("%d canonical IPO bina source record ke mile (pichhli adhuri write?)", len(orphans))

    # ipo_id -> {source key -> (source, open_date, parsed)}
    parsed_by_ipo: dict[str, dict[tuple, tuple]] = defaultdict(dict)
    old_parsed: dict[tuple, dict] = {}
    for row in existing_sources:
        key = (row["source"], row["source_symbol"], str(row["open_date"])[:10])
        old_parsed[key] = row.get("parsed") or {}
        parsed_by_ipo[row["ipo_id"]][key] = (row["source"], key[2], old_parsed[key])

    source_rows: list[dict] = []
    review_ids: set[str] = set()
    touched: list[str] = []
    for rec, decision in zip(records, resolver.resolve_all(records), strict=True):
        stats[decision.method] += 1
        if decision.reevaluated:
            stats["reevaluated"] += 1

        # pehle mile fields bache rahein (jaise detail fail ho to purana lot size)
        parsed = {**old_parsed.get(rec.key, {}), **_non_null(rec.fields)}
        if rec.isin:
            parsed["isin"] = rec.isin
        parsed_by_ipo[decision.ipo_id][rec.key] = (rec.source, rec.open_date, parsed)
        if decision.ipo_id not in touched:
            touched.append(decision.ipo_id)

        row = {
            "ipo_id": decision.ipo_id, "source": rec.source, "source_symbol": rec.source_symbol,
            "open_date": rec.open_date, "source_name": rec.name, "source_isin": rec.isin,
            "bse_scrip_code": rec.bse_scrip_code, "parsed": parsed, "payload": rec.payload,
            "last_seen_at": stamp,
        }
        if rec.detail_payload is not None:
            row["detail_payload"] = rec.detail_payload
        if decision.stored_match_method:
            row["match_method"] = decision.stored_match_method
            row["review_note"] = decision.note
        elif decision.sync_note:
            row["review_note"] = decision.note   # dobara jaanch ki taaza wajah; match_method wahi
        if decision.method == "recovered" and decision.note is not None:
            stats["recovered_ambiguous"] += 1
        if decision.flag:
            # Nayi wajah: flag lagao aur history me jodo. Purani entries kabhi nahi hat-ti.
            review_ids.add(decision.ipo_id)
            history.setdefault(decision.ipo_id, []).append(
                review_entry(stamp, decision.event, decision.note, rec.key))
            if decision.reevaluated:
                stats["review_changed"] += 1
                log.warning("ambiguous record ki haalat badli: %s %s %s: %s",
                            rec.source, rec.source_symbol, rec.open_date, decision.note)
            else:
                log.warning("ambiguous match, alag IPO banaya: %s %s %s: %s",
                            rec.source, rec.source_symbol, rec.open_date, decision.note)
        source_rows.append(row)

    ipo_rows = []
    for ipo_id in touched:
        row = build_canonical(ipo_id, list(parsed_by_ipo[ipo_id].values()), today)
        if (ipo_id not in review_ids and ipo_id in existing_by_id
                and unchanged(existing_by_id[ipo_id], row)):
            # Kuch nahi badla: row bhejte hi nahi, isliye updated_at wahi rehta hai.
            # updated_at = "data kab badla", "sync kab chali" nahi.
            stats["ipos_unchanged"] += 1
            continue
        row["updated_at"] = stamp
        if ipo_id in review_ids:
            # Baaki rows me ye columns nahi bhejte, isliye sync kabhi needs_review ko false nahi
            # karti: flag sirf insaan hatata hai, aur haath se hataya flag bana rehta hai.
            row["needs_review"] = True
            row["review_history"] = history[ipo_id]
        ipo_rows.append(row)
    if any(row.get("needs_review") is False for row in ipo_rows):
        raise RuntimeError("bug: sync needs_review ko false karne ja rahi thi")

    # Orphan (bina source record ka IPO) jis se match roka gaya: use bhi review ke liye flag karo.
    # Wahi wajah pehle se history me ho to dobara nahi likhte (insaan ka hataya flag bana rahe).
    orphan_updates = []
    for ipo_id, keys in resolver.blocked_orphans.items():
        note = "no_source_record; blocked=" + ",".join("|".join(k) for k in sorted(keys))
        if not any(e.get("event") == "orphan_blocked_match" and e.get("note") == note
                   for e in history.get(ipo_id, [])):
            history.setdefault(ipo_id, []).append(review_entry(stamp, "orphan_blocked_match", note))
            orphan_updates.append((ipo_id, {"needs_review": True, "review_history": history[ipo_id]}))
            log.warning("orphan IPO %s se match roka, review ke liye flag: %s", ipo_id, note)

    # Yahan se pehle database me kuch nahi likha gaya.
    for ipo_id, values in orphan_updates:
        store.update_by_id("ipos", ipo_id, values)
    stats["orphans_flagged"] += len(orphan_updates)
    store.upsert("ipos", ipo_rows, on_conflict="id")
    store.upsert("ipo_sources", source_rows, on_conflict=SOURCE_KEY)
    stats = +stats   # shunya wali ginti hata do
    stats["ipos_written"], stats["sources_written"] = len(ipo_rows), len(source_rows)
    # Saari writes ke baad database se dobara poochho: anumaan nahi, asli ginti.
    stats["orphans_after"] = count_orphans(store)
    return stats


def parse_only(text: str) -> tuple[str, str, str]:
    """'nse:SWARA:2026-12-02' -> ('nse', 'SWARA', '2026-12-02'). Poori source key, andaza nahi."""
    parts = text.split(":")
    if len(parts) != 3 or not all(parts):
        raise argparse.ArgumentTypeError("SOURCE:SYMBOL:OPEN_DATE chahiye, jaise nse:SWARA:2026-12-02")
    source, symbol, open_date = parts
    try:
        date.fromisoformat(open_date)
    except ValueError as e:
        raise argparse.ArgumentTypeError(f"open date YYYY-MM-DD me chahiye: {open_date!r}") from e
    return (source, symbol, open_date)


def select_only(records: list[SourceRecord], only: tuple[str, str, str]) -> list[SourceRecord]:
    """Theek ek record jiski source key `only` hai. Shunya ya ek se zyada mile to SyncError."""
    matches = [rec for rec in records if rec.key == tuple(only)]
    if len(matches) != 1:
        raise SyncError(
            f"--only {':'.join(only)}: theek 1 record milna chahiye tha, {len(matches)} mile; "
            "database nahi chheda")
    return matches


def run(nse, store, today: date | None = None, now: datetime | None = None,
        only: tuple[str, str, str] | None = None, eipo=None) -> dict:
    """Poori sync. `only` = ek source key: sirf wahi record aage jaata hai (canary), baaki sab
    (resolver, poore read ki jaanch, ingest, store, orphan jaanch) bilkul wahi rehta hai."""
    today = today or today_ist()
    now = now or datetime.now(UTC)
    records, stats = collect_nse_records(nse, today, eipo)
    if not records:
        raise SyncError("NSE se ek bhi IPO nahi aaya: kuch toota hai, database nahi chheda")
    if only is not None:
        records = select_only(records, only)    # fail ho to yahin: database tak pahunchne se pehle
        stats["only"] = len(records)
    stats.update(ingest(store, records, today, now))
    if stats["orphans_after"]:
        # writes ho chuki hain (wapas nahi hotin), par run safal nahi: insaan dekhe
        raise SyncError(
            f"sync ke baad {stats['orphans_after']} canonical IPO bina source record ke hain "
            f"(orphans_before={stats.get('orphans_before', 0)}); agli run se pehle jaancho")
    return dict(stats)


def load_env(path: Path) -> None:
    if not path.exists():
        return
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if line and not line.startswith("#") and "=" in line:
            k, v = line.split("=", 1)
            os.environ.setdefault(k.strip(), v.strip().strip('"').strip("'"))


def key_problem(key: str) -> str | None:
    """Scraper ko secret (service-level) key chahiye. Galat tarah ki key ho to wajah, warna None.

    Key ki value kabhi message me nahi aati.
    """
    if key.startswith("sb_publishable_"):
        return "ye publishable (anon) key hai; scraper ko secret key (sb_secret_...) chahiye"
    if key.startswith("eyJ"):   # purani JWT key: role dekho
        try:
            body = key.split(".")[1]
            role = json.loads(base64.urlsafe_b64decode(body + "=" * (-len(body) % 4))).get("role")
        except (IndexError, ValueError, AttributeError):
            return None         # padh nahi paaye: Supabase khud tay karega
        if role != "service_role":
            return f"ye '{role}' role ki key hai; scraper ko service_role / secret key chahiye"
    return None


def redact(text: str, secrets: tuple[str | None, ...]) -> str:
    """Log me jaane se pehle key aur project URL hata do."""
    for secret in secrets:
        if secret:
            text = text.replace(secret, "<redacted>")
            host = secret.split("://", 1)[-1].strip("/").split("/")[0] if "://" in secret else ""
            if host:
                text = text.replace(host, "<redacted-host>")
    return text


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--dry-run", action="store_true", help="database me kuch na likho, sirf dikhao")
    ap.add_argument("--only", type=parse_only, metavar="SOURCE:SYMBOL:OPEN_DATE",
                    help="sirf is source key wala ek record sync karo, jaise nse:SWARA:2026-12-02")
    args = ap.parse_args(argv)
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")

    url = key = None
    load_env(Path(__file__).resolve().parents[1] / ".env")
    try:
        eipo_config = config_from_env()
    except ValueError as e:
        log.error("eIPO configuration galat: %s", e)   # sirf variable ke naam, value nahi
        return 2
    secrets: tuple[str | None, ...] = eipo_config.secrets if eipo_config else ()
    if args.dry_run:
        store = MemoryStore()
    else:
        url, key = os.environ.get("SUPABASE_URL"), os.environ.get("SUPABASE_SECRET_KEY")
        if not url or not key:
            log.error("SUPABASE_URL aur SUPABASE_SECRET_KEY set karo (scrapers/.env.example dekho)")
            return 2
        problem = key_problem(key)
        if problem:
            log.error("SUPABASE_SECRET_KEY galat hai: %s", problem)
            return 2
        store = SupabaseStore(url, key)

    # Exit code: 0 safal, 1 sync fail, 2 configuration galat.
    secrets = (key, url, *secrets)
    log.info("eIPO: %s", eipo_config.base_url if eipo_config else "band (EIPO_* set nahi)")
    try:
        if eipo_config:
            with EipoClient(eipo_config) as eipo:
                stats = run(NseClient(), store, only=args.only, eipo=eipo)
        else:
            stats = run(NseClient(), store, only=args.only)
    except EipoAuthError as e:
        # dobara chalane se pehle insaan dekhe: galat password baar-baar = account lock
        log.error("sync fail (eIPO login): %s", redact(str(e), secrets))
        return 2
    except (StoreError, NseError, SyncError, EipoError) as e:
        # jaani-pehchaani galti: ek saaf line, traceback nahi
        log.error("sync fail (%s): %s", type(e).__name__, redact(str(e), secrets))
        return 1
    except requests.RequestException as e:
        # network: message me URL hota hai, isliye sirf kism batao
        log.error("sync fail: network error (%s)", type(e).__name__)
        return 1
    except Exception:
        # anjaani galti: poora traceback chahiye, par key / URL ke bina
        log.error("sync fail: anjaani galti\n%s", redact(traceback.format_exc(), secrets))
        return 1
    log.info("done: %s", stats)

    if args.dry_run:
        rows = store.rows("ipos")
        for status in ("open", "upcoming", "closed"):
            for r in (r for r in rows if r["status"] == status):
                print(f"  {status:<9}{r['symbol']:<12}{r['board']:<10}{r['issue_type']:<8}"
                      f"{r['open_date']} -> {r['close_date']}  {r['price_min']}-{r['price_max']}  "
                      f"lot={r.get('lot_size')}  registrar={r.get('registrar')}")
        counts = Counter(r["status"] for r in rows)
        print(f"  listed {counts['listed']}, archived {counts['archived']}, "
              f"review ke liye {sum(1 for r in rows if r.get('needs_review'))}; "
              f"ipos {len(rows)}, ipo_sources {len(store.rows('ipo_sources'))}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
