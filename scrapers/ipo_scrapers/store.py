"""Supabase (PostgREST) se padhna aur usme upsert karna."""
from __future__ import annotations

import copy
import re
from collections import defaultdict

import requests


class StoreError(RuntimeError):
    pass


class IncompleteReadError(StoreError):
    """Database se poora data nahi aaya (ya saabit nahi ho saka ki aaya). Sync yahin rukti hai."""


_CONTENT_RANGE = re.compile(r"^(?:(\d+)-(\d+)|\*)/(\d+)$")


def parse_content_range(value: str | None) -> tuple[int | None, int | None, int]:
    """'0-999/2345' -> (0, 999, 2345); '*/0' -> (None, None, 0). Total na ho to error."""
    m = _CONTENT_RANGE.match(value.strip()) if isinstance(value, str) else None
    if not m:
        raise IncompleteReadError(f"Content-Range me total nahi mila: {value!r}")
    first, last, total = m.groups()
    return (int(first) if first else None, int(last) if last else None, int(total))


def check_unique(table: str, rows: list[dict], key: str) -> None:
    """Pages ke beech rows khisak jaayein to wahi row do baar aati hai (aur koi doosri chhoot-ti hai)."""
    cols = [c.strip() for c in key.split(",")]
    seen = set()
    for row in rows:
        k = tuple(str(row.get(c)) for c in cols)
        if k in seen:
            raise IncompleteReadError(
                f"select {table}: row do baar aayi ({key}), pagination bharosemand nahi")
        seen.add(k)


def error_text(r) -> str:
    """HTTP error ka chhota bayaan: sirf PostgREST ka code aur message.

    `details` / `hint` jaan-boojh kar nahi: unme Postgres bheji gayi row chhaap deta hai
    ("Failing row contains ..."), aur woh log me nahi jaani chahiye.
    """
    try:
        body = r.json()
    except ValueError:
        body = None
    if isinstance(body, dict):
        return f"{body.get('code') or '-'}: {str(body.get('message') or '')[:200]}"
    return "(jawab JSON nahi tha)"


def group_by_keys(rows: list[dict]) -> list[list[dict]]:
    """PostgREST ek request me sabhi rows ke columns ek jaise chahta hai."""
    groups: dict[frozenset, list[dict]] = defaultdict(list)
    for row in rows:
        groups[frozenset(row)].append(row)
    return list(groups.values())


class SupabaseStore:
    def __init__(self, url: str, service_key: str, session: requests.Session | None = None,
                 chunk_size: int = 500, page_size: int = 1000, timeout: int = 30) -> None:
        self.base = url.rstrip("/") + "/rest/v1"
        self.session = session or requests.Session()
        self.auth = {"apikey": service_key, "Authorization": f"Bearer {service_key}"}
        self.chunk_size = chunk_size
        self.page_size = page_size
        self.timeout = timeout

    def select(self, table: str, columns: str, order: str = "id", key: str | None = None) -> list[dict]:
        """Table ki saari rows, ya IncompleteReadError. Adhura nateeja kabhi nahi lautata.

        PostgREST ek baar me seemit rows deta hai (server ka max-rows hamare limit se chhota bhi
        ho sakta hai), isliye "chhota page = aakhri page" maan lena galat hai. Har page par
        `count=exact` se table ka total maangte hain aur tab tak padhte hain jab tak utni rows
        na mil jaayein. `order` unique column par hona chahiye. `key` = unique column(s): diye
        hon to duplicate rows bhi pakde jaate hain.
        """
        rows: list[dict] = []
        total: int | None = None
        headers = {**self.auth, "Prefer": "count=exact"}
        while True:
            r = self.session.get(
                f"{self.base}/{table}", headers=headers, timeout=self.timeout,
                params={"select": columns, "order": order, "limit": self.page_size, "offset": len(rows)},
            )
            if r.status_code >= 300:
                raise StoreError(f"select {table} fail: HTTP {r.status_code}: {error_text(r)}")
            try:
                page = r.json()
            except ValueError as e:
                raise IncompleteReadError(f"select {table}: page JSON nahi hai (offset {len(rows)})") from e
            if not isinstance(page, list):
                raise IncompleteReadError(f"select {table}: page list nahi hai (offset {len(rows)})")
            first, last, count = parse_content_range(r.headers.get("Content-Range"))
            if total is None:
                total = count
            elif count != total:
                raise IncompleteReadError(
                    f"select {table}: padhte waqt table badal gayi (total {total} -> {count})")
            if page and (first != len(rows) or last != len(rows) + len(page) - 1):
                raise IncompleteReadError(
                    f"select {table}: galat page mila: maanga offset {len(rows)} ({len(page)} rows), "
                    f"mila {first}-{last}")
            rows.extend(page)
            if len(rows) == total:
                break
            if not page or len(rows) > total:
                raise IncompleteReadError(
                    f"select {table}: adhura read: {len(rows)} rows mili, total {total}")
        if key:
            check_unique(table, rows, key)
        return rows

    def update_by_id(self, table: str, row_id: str, values: dict) -> None:
        """Maujooda row ke kuch columns badalna. Upsert yahan nahi chalta: adhuri row ka INSERT
        hissa NOT NULL par fail hota hai, ON CONFLICT tak pahunchne se pehle."""
        r = self.session.patch(
            f"{self.base}/{table}", params={"id": f"eq.{row_id}", "select": "id"}, json=values,
            headers={**self.auth, "Content-Type": "application/json", "Prefer": "return=representation"},
            timeout=self.timeout,
        )
        if r.status_code >= 300:
            raise StoreError(f"update {table} fail: HTTP {r.status_code}: {error_text(r)}")
        try:
            updated = r.json()
        except ValueError as e:
            raise StoreError(f"update {table}: jawab JSON nahi hai") from e
        if not isinstance(updated, list) or len(updated) != 1:
            raise StoreError(f"update {table}: theek 1 row badalni thi ({row_id})")

    def upsert(self, table: str, rows: list[dict], on_conflict: str) -> int:
        headers = {
            **self.auth,
            "Content-Type": "application/json",
            # merge-duplicates: row ho to bheje gaye columns update, na ho to insert
            "Prefer": "resolution=merge-duplicates,return=minimal",
        }
        sent = 0
        for group in group_by_keys(rows):
            for i in range(0, len(group), self.chunk_size):
                chunk = group[i:i + self.chunk_size]
                r = self.session.post(f"{self.base}/{table}", params={"on_conflict": on_conflict},
                                      headers=headers, json=chunk, timeout=self.timeout)
                if r.status_code >= 300:
                    raise StoreError(f"upsert {table} fail: HTTP {r.status_code}: {error_text(r)}")
                sent += len(chunk)
        return sent


class MemoryStore:
    """Tests aur --dry-run ke liye. merge-duplicates aur foreign key jaisa hi vyavhaar."""

    def __init__(self) -> None:
        self.tables: dict[str, dict[tuple, dict]] = defaultdict(dict)

    def select(self, table: str, columns: str, order: str = "id", key: str | None = None) -> list[dict]:
        cols = [c.strip() for c in columns.split(",")]
        rows = [{c: copy.deepcopy(row.get(c)) for c in cols} for row in self.tables[table].values()]
        if key:
            check_unique(table, rows, key)
        return rows

    def update_by_id(self, table: str, row_id: str, values: dict) -> None:
        matches = [row for row in self.tables[table].values() if row.get("id") == row_id]
        if len(matches) != 1:
            raise StoreError(f"update {table}: theek 1 row badalni thi ({row_id})")
        matches[0].update(copy.deepcopy(values))

    def upsert(self, table: str, rows: list[dict], on_conflict: str) -> int:
        cols = [c.strip() for c in on_conflict.split(",")]
        if table == "ipo_sources":
            known = {row["id"] for row in self.tables["ipos"].values()}
            for row in rows:
                if row["ipo_id"] not in known:
                    raise StoreError(f"foreign key: ipos me {row['ipo_id']} nahi hai")
        for row in rows:
            key = tuple(row[c] for c in cols)
            self.tables[table][key] = {**self.tables[table].get(key, {}), **copy.deepcopy(row)}
        return len(rows)

    def rows(self, table: str) -> list[dict]:
        return list(self.tables[table].values())
