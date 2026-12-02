"""Migration SQL ki static jaanch. Ye SQL ko chalata nahi, sirf padhta hai."""
import re
from pathlib import Path

import pytest

SQL_FILE = Path(__file__).resolve().parents[2] / "supabase" / "migrations" / "20261202000000_create_ipos.sql"


@pytest.fixture(scope="module")
def sql() -> str:
    text = SQL_FILE.read_text(encoding="utf-8")
    text = re.sub(r"--[^\n]*", "", text)             # comments hatao
    return re.sub(r"\s+", " ", text).lower()


def test_migration_is_non_destructive(sql):
    destructive = ("drop table", "truncate", "delete from", "drop column", "drop schema",
                   "alter table public.ipos drop")
    for bad in destructive:
        assert bad not in sql


def test_migration_is_repeatable(sql):
    assert sql.count("create table if not exists") == 2
    assert "create table public" not in sql
    assert "create view" not in sql and "create function" not in sql and "create trigger" not in sql
    assert len(re.findall(r"create index (?!if not exists)", sql)) == 0
    for policy in re.findall(r'create policy ("[^"]+") on (\S+)', sql):
        assert f"drop policy if exists {policy[0]} on {policy[1]}" in sql


def test_uuid_primary_keys(sql):
    assert sql.count("id uuid primary key default gen_random_uuid()") == 2
    assert "symbol text primary key" not in sql


def test_source_identity_constraint(sql):
    assert "unique (source, source_symbol, open_date)" in sql
    for col in ("source text not null", "source_symbol text not null", "open_date date not null"):
        assert col in sql
    assert "ipo_id uuid not null references public.ipos (id) on delete restrict" in sql


def test_no_uniqueness_on_assumptions_that_do_not_hold(sql):
    assert "unique (name_key, open_date)" not in sql     # naam takra sakte hain
    assert "unique (ipo_id, source)" not in sql          # ek exchange ke kai records ek issue ke
    assert not re.search(r"isin text[^,]*unique", sql)   # IPO aur FPO ka ISIN ek hota hai


def test_status_values_and_no_withdrawn(sql):
    assert "status in ('upcoming', 'open', 'closed', 'listed', 'archived')" in sql
    assert "withdrawn" not in sql
    assert "issue_type in ('ipo', 'fpo', 'unknown')" in sql


def test_rls_enabled_on_both_tables(sql):
    assert "alter table public.ipos enable row level security" in sql
    assert "alter table public.ipo_sources enable row level security" in sql


PRIVATE_COLUMNS = ("name_key", "field_sources", "needs_review", "review_history",
                   "primary_source", "created_at")


VIEW_RE = re.compile(
    r"create or replace view public\.ipo_public with \(([^)]*)\) as select (.+?) from public\.ipos;")
COLUMN_RE = re.compile(
    r"(?:^|, )([a-z_]+) (?:uuid|text|numeric|integer|bigint|date|jsonb|boolean|timestamptz)\b")


def view_columns(sql) -> list[str]:
    m = VIEW_RE.search(sql)
    assert m, "ipo_public view nahi mila"
    return [c.strip() for c in m.group(2).split(",")]


def table_columns(sql) -> list[str]:
    body = re.search(r"create table if not exists public\.ipos \((.+?)\); ", sql).group(1)
    return COLUMN_RE.findall(body.strip())


def test_public_view_exposes_no_internal_columns(sql):
    cols = view_columns(sql)
    for private in PRIVATE_COLUMNS:
        assert private not in cols
    assert "*" not in " ".join(cols)                     # naya column apne aap public na ho jaaye
    for needed in ("id", "company_name", "symbol", "status", "board", "open_date", "close_date",
                   "price_min", "price_max", "lot_size", "listing_date", "registrar", "updated_at"):
        assert needed in cols


def test_every_ipos_column_is_deliberately_public_or_private(sql):
    # ipos me naya column jode to yahan tay karna padega: app ko dikhega ya nahi
    assert sorted(table_columns(sql)) == sorted([*view_columns(sql), *PRIVATE_COLUMNS])


def test_public_view_runs_with_owner_rights_on_purpose(sql):
    assert "create or replace view public.ipo_public with (security_invoker = false) as" in sql
    assert "force row level security" not in sql         # warna view ka owner bhi kuch nahi padhega


def test_app_roles_can_only_read_the_public_view(sql):
    assert "grant select on public.ipo_public to anon, authenticated" in sql
    # Supabase ke default haq (anon ko ALL) teeno par se wapas liye gaye
    assert "revoke all on public.ipos from public, anon, authenticated" in sql
    assert "revoke all on public.ipo_sources from public, anon, authenticated" in sql
    assert "revoke all on public.ipo_public from public, anon, authenticated, service_role" in sql
    # anon/authenticated ko sirf view par sirf select; tables par kuch nahi
    grants = re.findall(r"grant (.+?) on (.+?) to (.+?);", sql)
    for privileges, objects, roles in grants:
        if "anon" in roles or "authenticated" in roles or "public" in roles.split(", "):
            assert privileges.strip() == "select" and objects.strip() == "public.ipo_public"
    # view par kisi ko likhne ka haq nahi (ye view owner ke haq se ipos me likh sakta hai)
    assert [g for g in grants if "ipo_public" in g[1]] == [
        ("select", "public.ipo_public", "anon, authenticated"),
        ("select", "public.ipo_public", "service_role"),
    ]


def test_revokes_come_before_grants(sql):
    assert sql.index("revoke all on public.ipo_public") < sql.index("grant select on public.ipo_public")


def test_base_tables_have_rls_and_no_policies(sql):
    assert "create policy" not in sql
    assert 'drop policy if exists "ipos public read" on public.ipos' in sql   # purani version ki safai


def test_review_history_column_and_guard(sql):
    col = "review_history jsonb not null default '[]'::jsonb check (jsonb_typeof(review_history) = 'array')"
    assert sql.count(col) == 2                            # create table + add column if not exists
    assert f"alter table public.ipos add column if not exists {col}" in sql
    assert "create or replace function public.ipos_guard_review() returns trigger" in sql
    assert "set search_path = ''" in sql
    assert ("create or replace trigger ipos_guard_review before update on public.ipos "
            "for each row execute function public.ipos_guard_review()") in sql
    assert "revoke all on function public.ipos_guard_review() from public, anon, authenticated" in sql
    # needs_review hatne par 'cleared' likha jaata hai; history chhoti ho to write fail
    assert "if old.needs_review and not new.needs_review then" in sql and "'event', 'cleared'" in sql
    # purani history nayi ka shuruaati hissa honi chahiye: na chhoti, na badli hui (sirf lambai
    # dekhne wali purani jaanch asli Postgres par entry badalne deti thi)
    assert "kept integer := jsonb_array_length(old.review_history)" in sql
    assert "jsonb_array_length(new.review_history) < kept" in sql
    assert "where new.review_history -> i is distinct from old.review_history -> i" in sql
    assert "raise exception" in sql


def test_migration_never_sets_needs_review_false(sql):
    assert not re.search(r"needs_review\s*(:=|=)\s*false", sql)
    assert not re.search(r"update public\.", sql)


def test_only_service_role_can_write(sql):
    assert "grant all on public.ipos, public.ipo_sources to service_role" in sql
    assert not re.search(r"for (insert|update|delete|all) to", sql)


def test_provenance_columns_exist(sql):
    for col in ("field_sources jsonb", "needs_review boolean", "parsed jsonb", "payload jsonb",
                "detail_payload jsonb", "match_method text", "review_note text", "bse_scrip_code text"):
        assert col in sql
