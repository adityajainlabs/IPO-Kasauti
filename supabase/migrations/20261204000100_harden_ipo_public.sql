-- IPO Kasauti: harden the public IPO view.
--
-- 1. ipo_public hides rows a person must review first (needs_review = true).
-- 2. security_barrier: the row filter is a security boundary, so caller-supplied conditions are
--    never evaluated before it.
-- 3. Clients no longer read Postgres directly (Flutter talks only to the API): SELECT is
--    revoked from PUBLIC, anon and authenticated. ipo_api and service_role keep SELECT.
--
-- Re-runnable. Requires 20261204000000_create_ipo_api_role.sql.
-- Writes no table data: view definition and grants only.
-- The column list is the exact 26-column contract of 20261202000000; CREATE OR REPLACE fails
-- (and changes nothing) if the live view differs, and keeps the view's existing privileges.
-- Rollback: supabase/scripts/rollback_20261204000100_harden_ipo_public.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_api') then
        raise exception 'apply 20261204000000_create_ipo_api_role.sql first';
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipo_public and ipos must have the same owner (owner-rights view)';
    end if;
    if (select relforcerowsecurity from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipos has FORCE ROW LEVEL SECURITY; the view would return no rows';
    end if;
    if not (select attnotnull from pg_catalog.pg_attribute
             where attrelid = 'public.ipos'::regclass and attname = 'needs_review') then
        raise exception 'ipos.needs_review must be NOT NULL';
    end if;
end $$;

create or replace view public.ipo_public
with (security_invoker = false, security_barrier = true) as
select
    id,
    company_name,
    symbol,
    isin,
    board,
    issue_type,
    status,
    price_min,
    price_max,
    issue_price,
    face_value,
    lot_size,
    issue_size_shares,
    fresh_issue_shares,
    ofs_shares,
    fresh_issue_amount,
    ofs_amount,
    pricing_method,
    open_date,
    close_date,
    allotment_date,
    listing_date,
    registrar,
    lead_managers,
    rhp_url,
    updated_at
from public.ipos
where not needs_review;

-- Only these three. ipo_api and service_role keep SELECT.
revoke all on public.ipo_public from public, anon, authenticated;

-- Contract: exact names, order, and types matching ipos.
do $$
declare
    expected text[] := array['id', 'company_name', 'symbol', 'isin', 'board', 'issue_type', 'status',
        'price_min', 'price_max', 'issue_price', 'face_value', 'lot_size', 'issue_size_shares',
        'fresh_issue_shares', 'ofs_shares', 'fresh_issue_amount', 'ofs_amount', 'pricing_method',
        'open_date', 'close_date', 'allotment_date', 'listing_date', 'registrar', 'lead_managers',
        'rhp_url', 'updated_at'];
    actual text[];
    mismatched text;
begin
    select array_agg(attname::text order by attnum) into actual
      from pg_catalog.pg_attribute
     where attrelid = 'public.ipo_public'::regclass and attnum > 0 and not attisdropped;
    if actual is distinct from expected then
        raise exception 'ipo_public column contract changed: %', actual;
    end if;
    select string_agg(v.attname, ', ') into mismatched
      from pg_catalog.pg_attribute v
      join pg_catalog.pg_attribute t on t.attrelid = 'public.ipos'::regclass and t.attname = v.attname
     where v.attrelid = 'public.ipo_public'::regclass and v.attnum > 0
       and format_type(v.atttypid, v.atttypmod) <> format_type(t.atttypid, t.atttypmod);
    if mismatched is not null then
        raise exception 'ipo_public column types differ from ipos: %', mismatched;
    end if;
end $$;

-- Protection: options, filter, grants. The same block is the drift check in
-- supabase/scripts/verify_access.sql.
do $$
declare
    found text;
begin
    if not (select reloptions @> array['security_invoker=false', 'security_barrier=true']
              from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass) then
        raise exception 'ipo_public options not applied';
    end if;
    if position('needs_review' in pg_catalog.pg_get_viewdef('public.ipo_public'::regclass)) = 0 then
        raise exception 'ipo_public lost its needs_review filter';
    end if;
    if has_table_privilege('public', 'public.ipo_public', 'SELECT')
       or has_table_privilege('anon', 'public.ipo_public', 'SELECT')
       or has_table_privilege('authenticated', 'public.ipo_public', 'SELECT') then
        raise exception 'PUBLIC/anon/authenticated can still read ipo_public';
    end if;
    if not has_table_privilege('ipo_api', 'public.ipo_public', 'SELECT') then
        raise exception 'ipo_api lost SELECT on ipo_public';
    end if;
    select string_agg(format('%s:%s', coalesce(r.rolname, 'PUBLIC'), a.privilege_type), ', ') into found
      from pg_catalog.pg_class c
      cross join lateral aclexplode(c.relacl) a
      left join pg_catalog.pg_roles r on r.oid = a.grantee
     where c.oid = 'public.ipo_public'::regclass
       and a.grantee <> c.relowner
       and (a.privilege_type <> 'SELECT' or coalesce(r.rolname, 'PUBLIC') not in ('ipo_api', 'service_role'));
    if found is not null then
        raise exception 'unexpected privileges on ipo_public: %', found;
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
