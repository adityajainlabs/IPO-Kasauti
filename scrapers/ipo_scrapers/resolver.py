"""Kaun sa exchange record kis canonical IPO ka hai, ye tay karna. Koi network call nahi.

Niyam (kram se):
1. Record ki apni key (source, source_symbol, open_date) pehle se judi hai -> wahi IPO.
2. Is key ka UUIDv5 pehle se `ipos` me hai -> pichhli adhuri write: usi se jodo (recovery).
3. Usi open_date ke canonical IPO me se sambandhit dhoondho (ISIN barabar, ya naam barabar
   aur ISIN ka takraav nahi). Theek ek ho aur pakka mile -> jodo. Shak ho -> alag IPO banao
   aur review ke liye flag karo. Kabhi andaze se merge nahi.
   Jis canonical IPO ke paas ek bhi source record nahi (orphan), us se kabhi auto-merge nahi:
   hum nahi jaante woh kahan se aaya. Record aur orphan dono review ke liye flag hote hain.
4. Koi sambandhit nahi -> naya canonical IPO.

Review ki yaad `ipos.review_history` me rehti hai (ipos pehle likhi jaati hai), isliye adhuri
write ke baad bhi ambiguity ki wajah nahi khoti. Jo record 'ambiguous' hai woh har sync me
dobara jaancha jaata hai; nateeja badle to nayi history entry banti hai. Resolver khud kabhi
needs_review nahi hatata aur kabhi record ko doosre IPO par nahi le jaata: woh insaan ka kaam hai.
"""
from __future__ import annotations

import re
import uuid
from collections import defaultdict
from dataclasses import dataclass, field
from datetime import date

from .parse import compute_status

# Is namespace ko kabhi mat badalna: saare canonical ids isi se bante hain.
NAMESPACE = uuid.UUID("6f1d3b1e-5c1b-4e0a-9d57-1b0c4f6a2e11")

# Chhota number = zyada bharosa. Canonical field sabse bharosemand source se aata hai.
PRIORITY = {"nse": 0, "bse": 1}

_NAME_SUFFIXES = {"limited", "ltd", "private", "pvt"}

# Canonical `ipos` ke woh columns jo sources se bhare jaate hain.
CANON_FIELDS = (
    "company_name", "symbol", "isin", "board", "issue_type",
    "price_min", "price_max", "issue_price", "face_value", "lot_size",
    "issue_size_shares", "fresh_issue_shares", "ofs_shares", "fresh_issue_amount", "ofs_amount",
    "pricing_method", "open_date", "close_date", "allotment_date", "listing_date",
    "registrar", "lead_managers", "rhp_url",
)


def normalize_name(name: str | None) -> str:
    """'Foodlink F&B Holdings (India) Limited' -> 'foodlink f and b holdings india'."""
    s = (name or "").lower()
    s = re.sub(r"\(\s*formerly.*?(?:\)|$)", " ", s)
    s = s.replace("&", " and ")
    s = re.sub(r"[^a-z0-9 ]+", " ", s)
    tokens = s.split()
    while len(tokens) > 1 and tokens[-1] in _NAME_SUFFIXES:
        tokens.pop()
    return " ".join(tokens)


def deterministic_id(source: str, source_symbol: str, open_date: str) -> str:
    return str(uuid.uuid5(NAMESPACE, f"{source}|{source_symbol}|{open_date}"))


@dataclass
class SourceRecord:
    """Ek exchange ka ek issue record, parse hone ke baad."""

    source: str
    source_symbol: str
    open_date: str                      # ISO 'YYYY-MM-DD'
    name: str
    fields: dict                        # CANON_FIELDS me se jo is source ne diye
    payload: dict | None = None         # raw list row(s)
    detail_payload: dict | None = None  # raw detail fields
    isin: str | None = None
    bse_scrip_code: str | None = None

    @property
    def key(self) -> tuple[str, str, str]:
        return (self.source, self.source_symbol, self.open_date)

    @property
    def name_key(self) -> str:
        return normalize_name(self.name)

    @property
    def board(self) -> str | None:
        return self.fields.get("board")


@dataclass
class Decision:
    ipo_id: str
    method: str            # known | recovered | created | isin | name_date | ambiguous
    note: str | None = None
    flag: bool = False         # ipos.needs_review = true aur review_history me nayi entry
    event: str | None = None   # history entry ka event: 'flagged' | 'reevaluated'
    sync_note: bool = False    # known record: ipo_sources.review_note ko `note` se milao
    reevaluated: bool = False  # ambiguous record is sync me dobara jaancha gaya

    @property
    def stored_match_method(self) -> str | None:
        """ipo_sources.match_method me kya likhna hai. None = maujooda value mat chhedo."""
        if self.method == "known":
            return None
        if self.method == "recovered":
            # adhuri write se pehle ye ambiguous tha (ipos.review_history me likha hai): wahi rahe
            return "ambiguous" if self.note is not None else "created"
        return self.method


def review_entry(at: str, event: str, note: str | None, key: tuple | None = None) -> dict:
    """ipos.review_history ki ek entry. `key` = jis source record ki wajah se bani."""
    entry = {"at": at, "event": event, "note": note}
    if key:
        entry["source"], entry["source_symbol"], entry["open_date"] = key
    return entry


def last_note_for(history: list[dict], key: tuple) -> str | None:
    """Is source record ki sabse nayi review wajah; None = iske baare me kuch nahi likha."""
    for entry in reversed(history or []):
        if (entry.get("source"), entry.get("source_symbol"), entry.get("open_date")) == tuple(key):
            return entry.get("note")
    return None


@dataclass
class _Canon:
    id: str
    name_key: str
    open_date: str
    close_date: str | None
    isin: str | None
    board: str | None
    price_max: float | None
    sources: set = field(default_factory=set)
    history: list = field(default_factory=list)


class Resolver:
    def __init__(self, ipos: list[dict], sources: list[dict]) -> None:
        self._canon: dict[str, _Canon] = {}
        self._by_day: dict[str, list[str]] = defaultdict(list)
        self._key_to_ipo: dict[tuple, str] = {}
        self._src_meta: dict[tuple, tuple[str | None, str | None]] = {}   # key -> (match_method, review_note)
        self._recovered: set[tuple] = set()
        # orphan id -> un records ki keys jinka match is orphan ki wajah se roka gaya
        self.blocked_orphans: dict[str, list[tuple]] = {}
        for row in ipos:
            self._add_canon(_Canon(
                id=row["id"], name_key=row.get("name_key") or "", open_date=_iso(row.get("open_date")),
                close_date=_iso(row.get("close_date")), isin=row.get("isin"), board=row.get("board"),
                price_max=_num(row.get("price_max")), history=list(row.get("review_history") or []),
            ))
        for row in sources:
            key = (row["source"], row["source_symbol"], _iso(row["open_date"]))
            self._key_to_ipo[key] = row["ipo_id"]
            self._src_meta[key] = (row.get("match_method"), row.get("review_note"))
            if row["ipo_id"] in self._canon:
                self._canon[row["ipo_id"]].sources.add(row["source"])

    def orphan_ids(self) -> list[str]:
        """Canonical IPO jinke paas ek bhi source record nahi (adhuri write ka nishaan)."""
        return [c.id for c in self._canon.values() if not c.sources]

    def resolve_all(self, records: list[SourceRecord]) -> list[Decision]:
        """Poore batch ka faisla, usi kram me.

        Pehle adhuri write wale records apne canonical IPO se jud jaate hain, phir baaki ka
        matching hota hai. Is se nateeja records ke kram par nirbhar nahi karta: jo IPO isi
        batch me recover hone wala hai woh matching ke waqt orphan nahi dikhta.
        """
        for rec in records:
            self._recover(rec)
        return [self.resolve(rec) for rec in records]

    def resolve(self, rec: SourceRecord) -> Decision:
        if rec.key in self._recovered or self._recover(rec):
            # ambiguity ki wajah ipos.review_history se wapas: woh adhuri write me bhi bachi thi
            ipo_id = self._key_to_ipo[rec.key]
            return Decision(ipo_id, "recovered", note=last_note_for(self._canon[ipo_id].history, rec.key))
        if rec.key in self._key_to_ipo:
            return self._known(rec)

        own_id = deterministic_id(*rec.key)
        related = self._related_to(rec)
        if not related:
            self._create(rec, own_id)
            return Decision(own_id, "created")

        method, problem = self._judge(rec, related)
        if method:
            self._attach(rec, related[0].id)
            return Decision(related[0].id, method)

        # Shak hai: merge mat karo, alag IPO banao aur flag karo.
        self._create(rec, own_id)
        return Decision(own_id, "ambiguous", note=_note(problem, related), flag=True, event="flagged")

    def _recover(self, rec: SourceRecord) -> bool:
        """ipos me row hai par ipo_sources me nahi: pichhli sync beech me ruki thi."""
        own_id = deterministic_id(*rec.key)
        if rec.key in self._key_to_ipo or own_id not in self._canon:
            return False
        self._attach(rec, own_id)
        self._recovered.add(rec.key)
        return True

    def _known(self, rec: SourceRecord) -> Decision:
        ipo_id = self._key_to_ipo[rec.key]
        stored_method, stored_note = self._src_meta.get(rec.key, (None, None))
        if stored_method != "ambiguous":
            return Decision(ipo_id, "known")   # 'manual' bhi yahin: insaan ka faisla nahi chhedte

        # Ambiguous record har sync me dobara jaancho. Sirf wajah taaza hoti hai: record kahin
        # nahi jaata aur needs_review kabhi nahi hat-ta.
        related = self._related_to(rec, exclude=ipo_id)
        if not related:
            note = _note("no_candidates_now", related)
        else:
            method, problem = self._judge(rec, related)
            note = _note(f"resolvable_{method}" if method else problem, related)
        last = last_note_for(self._canon[ipo_id].history, rec.key) if ipo_id in self._canon else None
        if last is None:
            last = stored_note
        return Decision(ipo_id, "known", note=note, flag=note != last, event="reevaluated",
                        sync_note=note != stored_note, reevaluated=True)

    def _related_to(self, rec: SourceRecord, exclude: str | None = None) -> list[_Canon]:
        related = [c for c in (self._canon[i] for i in self._by_day.get(rec.open_date, []))
                   if c.id != exclude and self._related(rec, c)]
        for c in related:
            if not c.sources:
                keys = self.blocked_orphans.setdefault(c.id, [])
                if rec.key not in keys:
                    keys.append(rec.key)
        return sorted(related, key=lambda c: c.id)

    def _judge(self, rec: SourceRecord, related: list[_Canon]) -> tuple[str | None, str]:
        if len(related) > 1:
            return None, "multiple_candidates"
        return self._strong_match(rec, related[0])

    # --- matching ke niyam ---

    @staticmethod
    def _related(rec: SourceRecord, c: _Canon) -> bool:
        if rec.isin and c.isin:
            return rec.isin == c.isin          # ISIN alag = pakka alag security, naam mile to bhi
        return bool(rec.name_key) and rec.name_key == c.name_key

    @staticmethod
    def _strong_match(rec: SourceRecord, c: _Canon) -> tuple[str | None, str]:
        """(method, '') agar auto-merge surakshit hai; warna (None, wajah)."""
        if not c.sources:
            # orphan: iska koi source record nahi, to hum jaante hi nahi ye kis exchange ka kya hai.
            # ISIN mile to bhi merge nahi: insaan dekhe.
            return None, "candidate_has_no_source"
        if rec.source in c.sources:
            return None, "same_source_already_attached"
        # yahan tak aaye to c par sirf doosre exchange ka record juda hai: cross-exchange match
        if rec.board != "mainboard" or c.board != "mainboard":
            return None, "sme_cross_exchange"   # SME sirf ek exchange par aata hai
        if rec.board != c.board:
            return None, "board_mismatch"
        if rec.isin and c.isin and rec.isin == c.isin:
            return "isin", ""
        rec_close = rec.fields.get("close_date")
        if rec_close and c.close_date and rec_close != c.close_date:
            return None, "close_date_mismatch"
        rec_price = _num(rec.fields.get("price_max"))
        if rec_price is not None and c.price_max is not None and rec_price != c.price_max:
            return None, "price_mismatch"
        return "name_date", ""

    # --- andar ki state ---

    def _add_canon(self, c: _Canon) -> None:
        self._canon[c.id] = c
        self._by_day[c.open_date].append(c.id)

    def _create(self, rec: SourceRecord, ipo_id: str) -> None:
        self._add_canon(_Canon(
            id=ipo_id, name_key=rec.name_key, open_date=rec.open_date,
            close_date=rec.fields.get("close_date"), isin=rec.isin, board=rec.board,
            price_max=_num(rec.fields.get("price_max")),
        ))
        self._attach(rec, ipo_id)

    def _attach(self, rec: SourceRecord, ipo_id: str) -> None:
        self._key_to_ipo[rec.key] = ipo_id
        self._canon[ipo_id].sources.add(rec.source)


def build_canonical(ipo_id: str, source_parsed: list[tuple[str, str, dict]], today: date) -> dict:
    """Ek IPO ke saare source records se canonical row banana.

    source_parsed: [(source, open_date, parsed_fields), ...].
    Har field sabse bharosemand source se aata hai jiske paas woh field hai;
    `field_sources` me likha jaata hai kis se aaya.
    """
    ordered = sorted(source_parsed, key=lambda t: (PRIORITY.get(t[0], 99), _neg_date(t[1])))
    row: dict = {"id": ipo_id}
    field_sources: dict = {}
    for name in CANON_FIELDS:
        row[name] = None
        for source, _, parsed in ordered:
            if parsed.get(name) is not None:
                row[name] = parsed[name]
                field_sources[name] = source
                break

    missing = [f for f in ("company_name", "symbol", "board", "open_date") if not row[f]]
    if missing:
        raise ValueError(f"ipo {ipo_id}: zaroori fields nahi mile: {missing}")

    row["issue_type"] = row["issue_type"] or "unknown"
    row["name_key"] = normalize_name(row["company_name"])
    row["primary_source"] = ordered[0][0]
    # status ek exchange ka nahi: mili hui dates se nikalta hai
    row["status"] = compute_status(_date(row["open_date"]), _date(row["close_date"]),
                                   _date(row["listing_date"]), today)
    field_sources["status"] = "derived"
    row["field_sources"] = field_sources
    return row


def _note(problem: str, related: list[_Canon]) -> str:
    return f"{problem}; candidates={','.join(sorted(c.id for c in related))}"


def _iso(value) -> str | None:
    return str(value)[:10] if value else None


def _date(value) -> date | None:
    return date.fromisoformat(str(value)[:10]) if value else None


def _neg_date(value) -> int:
    d = _date(value)
    return -d.toordinal() if d else 0


def _num(value) -> float | None:
    try:
        return float(value) if value is not None else None
    except (TypeError, ValueError):
        return None
