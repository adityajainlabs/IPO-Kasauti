-- IPO Kasauti: ipos.min_bid_quantity (eIPO ka minBidQuantity) aur ipo_public me naya column.
--
-- min_bid_quantity  kam se kam kitne shares ki bid (SME me aksar 2 lot). NULL = NSE ne nahi diya.
--                   API: min_investment = price_max * coalesce(min_bid_quantity, lot_size).
--
-- ipo_public me column list ke AAKHIR me juda (27 columns). CREATE OR REPLACE purane 26 columns
-- ka naam/kram/type nahi badal sakta, aur view ke grants (ipo_api, service_role) waise hi rehte
-- hain. security_barrier aur needs_review filter dobara likhe gaye hain.
--
-- Requires 20261204000100_harden_ipo_public.sql. Re-run safe nahi: column pehle se ho to fail.
-- Koi maujooda data nahi badalta (naya column NULL se shuru).
-- Rollback: supabase/scripts/rollback_20261208000100_add_min_bid_quantity.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_api') then
        raise exception 'apply 20261204000000_create_ipo_api_role.sql first';
    end if;
    if position('needs_review' in pg_catalog.pg_get_viewdef('public.ipo_public'::regclass)) = 0 then
        raise exception 'apply 20261204000100_harden_ipo_public.sql first';
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipo_public and ipos must have the same owner (owner-rights view)';
    end if;
end $$;

-- 1. Column ---------------------------------------------------------------------------
alter table public.ipos
    add column min_bid_quantity integer check (min_bid_quantity > 0);

-- 2. View: 26 purane columns usi kram me, naya aakhir me --------------------------------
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
    updated_at,
    min_bid_quantity
from public.ipos
where not needs_review;

-- 3. Jaanch: contract, options, filter, grants -----------------------------------------
do $$
declare
    expected text[] := array['id', 'company_name', 'symbol', 'isin', 'board', 'issue_type', 'status',
        'price_min', 'price_max', 'issue_price', 'face_value', 'lot_size', 'issue_size_shares',
        'fresh_issue_shares', 'ofs_shares', 'fresh_issue_amount', 'ofs_amount', 'pricing_method',
        'open_date', 'close_date', 'allotment_date', 'listing_date', 'registrar', 'lead_managers',
        'rhp_url', 'updated_at', 'min_bid_quantity'];
    actual text[];
    mismatched text;
    found text;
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
        raise exception 'PUBLIC/anon/authenticated can read ipo_public';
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
    -- ipo_api ko table par ab bhi kuch nahi (naye column par bhi nahi)
    if has_table_privilege('ipo_api', 'public.ipos', 'SELECT,INSERT,UPDATE,DELETE')
       or has_any_column_privilege('ipo_api', 'public.ipos', 'SELECT,INSERT,UPDATE') then
        raise exception 'ipo_api can touch public.ipos';
    end if;
end $$;

-- 4. Migration history (Supabase CLI ki table ho tabhi) ---------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261208000100', 'add_min_bid_quantity')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
