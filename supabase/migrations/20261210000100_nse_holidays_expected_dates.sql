-- IPO Kasauti: NSE holidays (holidaymaster) aur anumaanit allotment/listing tareekhein.
--
-- nse_holidays        NSE eIPO GET /v1/holidaymaster ki chhuttiyan. Sync din me ek baar bharta hai.
--                     segments = segmentEligibility (IPO = Equity, SME, FPO).
-- ipos.est_allotment_date / est_listing_date
--                     sync ka anumaan (SEBI T+3): close ke baad 1 / 3 working days. Working day =
--                     Sat/Sun nahi aur "IPO" segment wali NSE chhutti nahi. Holidays na hon to NULL.
-- ipo_public ke AAKHIR me (30 columns):
--   expected_allotment_date = coalesce(allotment_date, est_allotment_date)
--   expected_listing_date   = coalesce(listing_date, est_listing_date)
--   Asli tareekh ho to wahi; warna anumaan.
--
-- Requires 20261210000000_create_registrars.sql. Re-run safe nahi.
-- Rollback: supabase/scripts/rollback_20261210000100_nse_holidays_expected_dates.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_attribute
                    where attrelid = 'public.ipo_public'::regclass and attname = 'registrar_name' and not attisdropped) then
        raise exception 'apply 20261210000000_create_registrars.sql first';
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipo_public and ipos must have the same owner (owner-rights view)';
    end if;
end $$;

-- 1. nse_holidays ------------------------------------------------------------------------
create table public.nse_holidays (
    holiday_date date primary key,
    description  text check (length(description) <= 250),
    segments     text[] not null default '{}',
    fetched_at   timestamptz not null default now()
);

alter table public.nse_holidays enable row level security;
-- Supabase naye tables par anon/authenticated ko apne aap haq deta hai: sab wapas.
revoke all on public.nse_holidays from public, anon, authenticated;
revoke all on public.nse_holidays from ipo_api;
do $$
begin
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        execute 'revoke all on public.nse_holidays from ipo_app';
    end if;
end $$;
grant all on public.nse_holidays to service_role;

-- 2. Anumaanit tareekhein ---------------------------------------------------------------
alter table public.ipos
    add column est_allotment_date date,
    add column est_listing_date   date;

-- 3. View: 28 purane columns usi kram me, do naye aakhir me -----------------------------
create or replace view public.ipo_public
with (security_invoker = false, security_barrier = true) as
select
    i.id,
    i.company_name,
    i.symbol,
    i.isin,
    i.board,
    i.issue_type,
    i.status,
    i.price_min,
    i.price_max,
    i.issue_price,
    i.face_value,
    i.lot_size,
    i.issue_size_shares,
    i.fresh_issue_shares,
    i.ofs_shares,
    i.fresh_issue_amount,
    i.ofs_amount,
    i.pricing_method,
    i.open_date,
    i.close_date,
    i.allotment_date,
    i.listing_date,
    i.registrar,
    i.lead_managers,
    i.rhp_url,
    i.updated_at,
    i.min_bid_quantity,
    coalesce(r.full_name, i.registrar) as registrar_name,
    coalesce(i.allotment_date, i.est_allotment_date) as expected_allotment_date,
    coalesce(i.listing_date, i.est_listing_date) as expected_listing_date
from public.ipos i
left join public.registrars r on r.code = upper(btrim(i.registrar))
where not i.needs_review;

-- 4. Jaanch: contract, options, filter, grants -----------------------------------------
do $$
declare
    expected text[] := array['id', 'company_name', 'symbol', 'isin', 'board', 'issue_type', 'status',
        'price_min', 'price_max', 'issue_price', 'face_value', 'lot_size', 'issue_size_shares',
        'fresh_issue_shares', 'ofs_shares', 'fresh_issue_amount', 'ofs_amount', 'pricing_method',
        'open_date', 'close_date', 'allotment_date', 'listing_date', 'registrar', 'lead_managers',
        'rhp_url', 'updated_at', 'min_bid_quantity', 'registrar_name', 'expected_allotment_date',
        'expected_listing_date'];
    actual text[];
    mismatched text;
    found text;
    r text;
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
    if (select format_type(atttypid, atttypmod) from pg_catalog.pg_attribute
         where attrelid = 'public.ipo_public'::regclass and attname = 'expected_listing_date') <> 'date' then
        raise exception 'expected_listing_date must be date';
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
    select string_agg(format('%s:%s', coalesce(ro.rolname, 'PUBLIC'), a.privilege_type), ', ') into found
      from pg_catalog.pg_class c
      cross join lateral aclexplode(c.relacl) a
      left join pg_catalog.pg_roles ro on ro.oid = a.grantee
     where c.oid = 'public.ipo_public'::regclass
       and a.grantee <> c.relowner
       and (a.privilege_type <> 'SELECT' or coalesce(ro.rolname, 'PUBLIC') not in ('ipo_api', 'ipo_app', 'service_role'));
    if found is not null then
        raise exception 'unexpected privileges on ipo_public: %', found;
    end if;
    if has_table_privilege('ipo_api', 'public.ipos', 'SELECT,INSERT,UPDATE,DELETE')
       or has_any_column_privilege('ipo_api', 'public.ipos', 'SELECT,INSERT,UPDATE') then
        raise exception 'ipo_api can touch public.ipos';
    end if;

    foreach r in array array['public', 'anon', 'authenticated', 'ipo_api', 'ipo_app'] loop
        if (r = 'public' or exists (select 1 from pg_catalog.pg_roles where rolname = r))
           and has_table_privilege(r, 'public.nse_holidays', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') then
            raise exception '% can access public.nse_holidays', r;
        end if;
    end loop;
    if not (select relrowsecurity from pg_catalog.pg_class where oid = 'public.nse_holidays'::regclass) then
        raise exception 'nse_holidays RLS off';
    end if;
end $$;

-- 5. Migration history (Supabase CLI ki table ho tabhi) ---------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261210000100', 'nse_holidays_expected_dates')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
