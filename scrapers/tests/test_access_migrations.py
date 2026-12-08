"""Static checks for the ipo_api role / ipo_public hardening migrations and their scripts.

Reads SQL only; never connects to a database. The live behaviour is tested against a local
Supabase stack (see docs/database.md, "Verifying access").
"""
import re
from pathlib import Path

import pytest

SUPABASE = Path(__file__).resolve().parents[2] / "supabase"
MIGRATIONS = SUPABASE / "migrations"
SCRIPTS = SUPABASE / "scripts"

ORIGINAL = MIGRATIONS / "20261202000000_create_ipos.sql"
ROLE_A = MIGRATIONS / "20261204000000_create_ipo_api_role.sql"
HARDEN_B = MIGRATIONS / "20261204000100_harden_ipo_public.sql"
ROLLBACK_A = SCRIPTS / "rollback_20261204000000_create_ipo_api_role.sql"
ROLLBACK_B = SCRIPTS / "rollback_20261204000100_harden_ipo_public.sql"
VERIFY = SCRIPTS / "verify_access.sql"
REPLACE = SCRIPTS / "replace_ipos.sql"

CONTRACT = [
    "id", "company_name", "symbol", "isin", "board", "issue_type", "status",
    "price_min", "price_max", "issue_price", "face_value", "lot_size", "issue_size_shares",
    "fresh_issue_shares", "ofs_shares", "fresh_issue_amount", "ofs_amount", "pricing_method",
    "open_date", "close_date", "allotment_date", "listing_date", "registrar", "lead_managers",
    "rhp_url", "updated_at",
]


def normalised(path: Path) -> str:
    text = re.sub(r"--[^\n]*", "", path.read_text(encoding="utf-8"))   # comments hatao
    return re.sub(r"\s+", " ", text).lower().strip()


def without_strings(sql: str) -> str:
    return re.sub(r"'(?:[^']|'')*'", "''", sql)


VIEW_RE = re.compile(
    r"create or replace view public\.ipo_public with \(([^)]*)\) as "
    r"select (.+?) from public\.ipos( where [^;]+)?;")


def view(sql: str) -> tuple[str, list[str], str]:
    m = VIEW_RE.search(sql)
    assert m, "ipo_public view nahi mila"
    return m.group(1), [c.strip() for c in m.group(2).split(",")], (m.group(3) or "").strip()


def contract_arrays(sql: str) -> list[list[str]]:
    return [re.findall(r"'([a-z_]+)'", body)
            for body in re.findall(r"expected text\[\] := array\[(.+?)\];", sql)]


@pytest.fixture(scope="module")
def a() -> str:
    return normalised(ROLE_A)


@pytest.fixture(scope="module")
def b() -> str:
    return normalised(HARDEN_B)


# --- file layout ------------------------------------------------------------------------------

def test_migrations_directory_holds_only_the_three_migrations_in_order():
    names = sorted(p.name for p in MIGRATIONS.iterdir())
    assert names == [ORIGINAL.name, ROLE_A.name, HARDEN_B.name]


def test_rollbacks_and_verification_live_outside_migrations():
    for path in (ROLLBACK_A, ROLLBACK_B, VERIFY):
        assert path.exists() and path.parent == SCRIPTS


# --- migration A ------------------------------------------------------------------------------

def test_a_refuses_an_existing_role_before_creating_one(a):
    refuse = a.index("raise exception 'role ipo_api already exists; refusing to adopt it.")
    assert refuse < a.index("create role ipo_api")
    assert "alter role ipo_api with" not in a          # never re-asserts attributes on a found role


def test_a_role_attributes_and_no_password(a):
    assert ("create role ipo_api with login nosuperuser nocreatedb nocreaterole noinherit "
            "noreplication nobypassrls connection limit 20;") in a
    assert "password" not in a


def test_a_role_settings(a):
    for setting in ("default_transaction_read_only = on", "statement_timeout = '5s'",
                    "lock_timeout = '2s'", "idle_in_transaction_session_timeout = '15s'"):
        assert f"alter role ipo_api set {setting};" in a


def test_a_grants_exactly_schema_usage_and_view_select(a):
    grants = re.findall(r"\bgrant (.+?) to (.+?);", without_strings(a))
    assert grants == [("usage on schema public", "ipo_api"), ("select on public.ipo_public", "ipo_api")]
    assert "revoke " not in a
    assert not re.search(r"\bgrant [a-z_]+ to ipo_api\b", a)       # no role membership grants
    assert not re.search(r"\bgrant ipo_api to\b", a)


def test_a_schema_usage_grant_is_conditional_on_grant_option(a):
    assert ("if has_schema_privilege(current_user, 'public', 'usage with grant option') then "
            "grant usage on schema public to ipo_api; end if;") in a


def test_a_postconditions_cover_effective_privileges(a):
    post = a[a.index("grant select on public.ipo_public to ipo_api;"):a.rindex("commit;")]
    for check in (
        "where am.member = 'ipo_api'::regrole",                       # ipo_api is a member of X
        "where am.roleid = 'ipo_api'::regrole",                       # X is a member of ipo_api
        "m.rolname = current_user and am.admin_option",               # only the creator's ADMIN grant
        "'inherit_option'", "'set_option'",
        "if not has_schema_privilege('ipo_api', 'public', 'usage') then",
        "has_schema_privilege('ipo_api', 'public', 'create')",
        "has_database_privilege('ipo_api', current_database(), 'create')",
        "has_any_column_privilege('ipo_api', c.oid",
        "p.prosecdef and has_function_privilege('ipo_api', p.oid, 'execute')",
        "raise exception 'ipo_api isolation check failed: %'",
    ):
        assert check in post, check
    # text[] || 'literal' parses the literal as an array ("malformed array literal") and would
    # hide the real failure reason. Every problem is added with array_append.
    assert "problems ||" not in a
    assert a.count("problems := array_append(problems, ") == 9


# --- migration B ------------------------------------------------------------------------------

def test_b_preserves_the_26_column_contract(b):
    original_cols = view(normalised(ORIGINAL))[1]
    assert original_cols == CONTRACT
    assert view(b)[1] == CONTRACT
    assert contract_arrays(b) == [CONTRACT]


def test_b_filters_flagged_rows_with_security_barrier(b):
    options, _, where = view(b)
    assert options == "security_invoker = false, security_barrier = true"
    assert where == "where not needs_review"


def test_b_revokes_only_client_roles_and_keeps_ipo_api(b):
    assert re.findall(r"\brevoke (.+?) on (.+?) from (.+?);", b) == [
        ("all", "public.ipo_public", "public, anon, authenticated")]
    assert not re.search(r"\bgrant ", without_strings(b))
    assert "if not has_table_privilege('ipo_api', 'public.ipo_public', 'select') then" in b
    assert "not in ('ipo_api', 'service_role')" in b


def test_b_preconditions(b):
    for message in ("apply 20261204000000_create_ipo_api_role.sql first",
                    "ipo_public and ipos must have the same owner",
                    "ipos has force row level security",
                    "ipos.needs_review must be not null"):
        assert message in b
    assert b.index(message) < b.index("create or replace view")


def test_latest_ipo_public_definition_is_hardened():
    # Any later migration that redefines ipo_public must keep the filter and the barrier.
    defining = [p for p in sorted(MIGRATIONS.glob("*.sql"))
                if "create or replace view public.ipo_public" in normalised(p)]
    options, _, where = view(normalised(defining[-1]))
    assert "security_barrier = true" in options
    assert where == "where not needs_review"


# --- rollbacks --------------------------------------------------------------------------------

def test_rollback_b_restores_the_original_view_and_grants():
    sql = normalised(ROLLBACK_B)
    options, cols, where = view(sql)
    assert cols == CONTRACT and contract_arrays(sql) == [CONTRACT]
    assert options == "security_invoker = false, security_barrier = false"
    assert where == ""
    assert "grant select on public.ipo_public to anon, authenticated;" in sql
    assert "revoke " not in sql                                        # ipo_api keeps SELECT


def test_rollback_a_drops_the_role_without_drop_owned():
    sql = normalised(ROLLBACK_A)
    assert "drop owned" not in sql
    assert sql.index("alter role ipo_api nologin;") < sql.index("pg_terminate_backend") \
        < sql.index("drop role ipo_api;")
    assert re.findall(r"\brevoke (.+?) on (.+?) from (.+?);", sql) == [
        ("select", "public.ipo_public", "ipo_api"), ("usage", "schema public", "ipo_api")]


# --- data safety ------------------------------------------------------------------------------

@pytest.mark.parametrize("path", [ROLE_A, HARDEN_B, ROLLBACK_A, ROLLBACK_B, VERIFY])
def test_scripts_never_write_table_data(path):
    sql = without_strings(normalised(path))
    for pattern in (r"\binsert into\b", r"\bupdate public\.", r"\bdelete from\b", r"\btruncate\b",
                    r"\bcopy\b", r"\balter table\b", r"\bdrop table\b", r"\bdrop view\b",
                    r"\bdrop owned\b", r"\bdrop schema\b"):
        assert not re.search(pattern, sql), f"{path.name}: {pattern}"


def test_verification_script_is_read_only():
    sql = without_strings(normalised(VERIFY))
    for word in ("create", "alter", "grant", "revoke", "insert", "update", "delete", "drop",
                 "truncate", "notify", "reset", "comment", "lock", "vacuum", "set role"):
        assert not re.search(rf"\b{word}\b", sql), word


# --- function policy --------------------------------------------------------------------------

FUNCTION_RE = re.compile(r"create (?:or replace )?function public\.([a-z_][a-z0-9_]*)\((.*?)\bas \$")


@pytest.mark.parametrize("path", sorted(MIGRATIONS.glob("*.sql")), ids=lambda p: p.name)
def test_every_public_function_revokes_default_execute(path):
    # PostgreSQL grants EXECUTE on every new function to PUBLIC, and Supabase's default
    # privileges add anon/authenticated. Each function must take those back explicitly.
    sql = normalised(path)
    for name, header in FUNCTION_RE.findall(sql):
        revoke = re.search(rf"revoke (?:all|execute) on function public\.{name}\([^)]*\) from ([^;]+);", sql)
        assert revoke, f"{name}: revoke missing"
        roles = {r.strip() for r in revoke.group(1).split(",")}
        assert {"public", "anon", "authenticated"} <= roles, f"{name}: {roles}"
        if "security definer" in header:
            assert "set search_path" in header, f"{name}: security definer without set search_path"


# --- re-run hazard markers ------------------------------------------------------------------

def test_original_migration_warns_never_to_rerun():
    text = ORIGINAL.read_text(encoding="utf-8")
    assert text.startswith("-- !!! NEVER RE-RUN THIS FILE BY HAND")
    assert "20261204000100_harden_ipo_public.sql" in text.split("\n\n", 1)[0]


def test_replace_ipos_is_marked_obsolete_but_kept():
    text = REPLACE.read_text(encoding="utf-8")
    assert text.startswith("-- !!! OBSOLETE: DO NOT RUN.")
    assert "drop table public.ipos;" in text                           # historical content kept
