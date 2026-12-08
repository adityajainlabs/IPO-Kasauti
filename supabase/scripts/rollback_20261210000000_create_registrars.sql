-- Rollback for supabase/migrations/20261210000000_create_registrars.sql. Haath se chalao.
--
-- DHYAN: registrars table ka data mit jaata hai (shuru ki values + jo baad me jodi).
-- View se column CREATE OR REPLACE se nahi hat sakta, isliye ipo_subscription_latest aur
-- ipo_public drop karke 20261208000100 wale roop (27 columns) me dobara bante hain, grants samet:
-- ipo_api + service_role SELECT, ipo_app SELECT (agar role hai); PUBLIC/anon/authenticated kuch nahi.
-- 20261210000100 lagi ho to pehle uska rollback.
-- Ek transaction: koi bhi jaanch fail ho to kuch nahi badalta.
begin;

do $$
begin
    if exists (select 1 from pg_catalog.pg_attribute
                where attrelid = 'public.ipo_public'::regclass and attname = 'expected_listing_date' and not attisdropped) then
        raise exception '20261210000100 lagi hai: pehle rollback_20261210000100_nse_holidays_expected_dates.sql chalao';
    end if;
end $$;

drop view public.ipo_subscription_latest;
drop view public.ipo_public;

create view public.ipo_public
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

-- Supabase naye views par anon/authenticated ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.ipo_public from public, anon, authenticated, service_role;
grant select on public.ipo_public to ipo_api, service_role;
do $$
begin
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        execute 'grant select on public.ipo_public to ipo_app';
    end if;
end $$;

create view public.ipo_subscription_latest
with (security_invoker = false, security_barrier = true) as
select distinct on (s.ipo_id, s.category, s.sub_category)
    s.ipo_id,
    s.category,
    s.sub_category,
    s.quantity,
    s.bid_count,
    s.captured_at
from public.ipo_subscription_snapshots s
where s.ipo_id in (select p.id from public.ipo_public p)
order by s.ipo_id, s.category, s.sub_category, s.captured_at desc;

revoke all on public.ipo_subscription_latest from public, anon, authenticated, service_role;
grant select on public.ipo_subscription_latest to ipo_api, service_role;

drop table public.registrars;

do $$
declare
    expected text[] := array['id', 'company_name', 'symbol', 'isin', 'board', 'issue_type', 'status',
        'price_min', 'price_max', 'issue_price', 'face_value', 'lot_size', 'issue_size_shares',
        'fresh_issue_shares', 'ofs_shares', 'fresh_issue_amount', 'ofs_amount', 'pricing_method',
        'open_date', 'close_date', 'allotment_date', 'listing_date', 'registrar', 'lead_managers',
        'rhp_url', 'updated_at', 'min_bid_quantity'];
    actual text[];
    r text;
begin
    select array_agg(attname::text order by attnum) into actual
      from pg_catalog.pg_attribute
     where attrelid = 'public.ipo_public'::regclass and attnum > 0 and not attisdropped;
    if actual is distinct from expected then
        raise exception 'ipo_public column contract changed: %', actual;
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipo_public and ipos must have the same owner: run this as the owner of ipos';
    end if;
    foreach r in array array['public', 'anon', 'authenticated'] loop
        if (r = 'public' or exists (select 1 from pg_catalog.pg_roles where rolname = r))
           and (has_table_privilege(r, 'public.ipo_public', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
                or has_table_privilege(r, 'public.ipo_subscription_latest', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')) then
            raise exception '% can access the recreated views', r;
        end if;
    end loop;
    if not has_table_privilege('ipo_api', 'public.ipo_public', 'SELECT')
       or not has_table_privilege('ipo_api', 'public.ipo_subscription_latest', 'SELECT')
       or has_table_privilege('ipo_api', 'public.ipo_public', 'INSERT,UPDATE,DELETE,TRUNCATE')
       or has_table_privilege('ipo_api', 'public.ipo_subscription_latest', 'INSERT,UPDATE,DELETE,TRUNCATE') then
        raise exception 'ipo_api must have exactly SELECT on both views';
    end if;
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app')
       and (not has_table_privilege('ipo_app', 'public.ipo_public', 'SELECT')
            or has_table_privilege('ipo_app', 'public.ipo_public', 'INSERT,UPDATE,DELETE,TRUNCATE')) then
        raise exception 'ipo_app must have exactly SELECT on ipo_public';
    end if;
    if not (select bool_and(reloptions @> array['security_invoker=false', 'security_barrier=true'])
              from pg_catalog.pg_class
             where oid in ('public.ipo_public'::regclass, 'public.ipo_subscription_latest'::regclass)) then
        raise exception 'view options not applied';
    end if;

    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261210000000';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
