-- IPO Kasauti: registrars (NSE ka chhota registrar code -> poora naam) aur ipo_public.registrar_name.
--
-- NSE ipomaster sirf code deta hai ("KARVY", "LINK", "MAS" ...). registrar_name =
-- registrars.full_name, mapping na ho to wahi code (coalesce). Naya code aaye to sync log me
-- warning aati hai: yahan ek row jodo (naye migration se, ya service_role se insert).
--
-- ipo_public me column list ke AAKHIR me juda (28 columns). CREATE OR REPLACE purane 27 columns
-- ka naam/kram/type nahi badal sakta; view ke grants (ipo_api, ipo_app, service_role) waise hi
-- rehte hain. View owner-rights (security_invoker = false) hai, isliye ipo_api/ipo_app ko
-- registrars table par koi grant nahi chahiye, aur diya bhi nahi jaata.
--
-- Requires 20261208000100_add_min_bid_quantity.sql. Re-run safe nahi (table pehle se ho to fail).
-- Rollback: supabase/scripts/rollback_20261210000000_create_registrars.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_api') then
        raise exception 'apply 20261204000000_create_ipo_api_role.sql first';
    end if;
    if not exists (select 1 from pg_catalog.pg_attribute
                    where attrelid = 'public.ipo_public'::regclass and attname = 'min_bid_quantity' and not attisdropped) then
        raise exception 'apply 20261208000100_add_min_bid_quantity.sql first';
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipo_public and ipos must have the same owner (owner-rights view)';
    end if;
end $$;

-- 1. Table ----------------------------------------------------------------------------
create table public.registrars (
    code       text primary key check (code = upper(code) and code ~ '^[A-Z0-9][A-Z0-9&._ -]{0,39}$'),
    full_name  text not null check (length(btrim(full_name)) between 1 and 200),
    website    text check (website ~ '^https://[^ ]+$'),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

alter table public.registrars enable row level security;
-- Supabase naye tables par anon/authenticated ko apne aap haq deta hai: sab wapas.
revoke all on public.registrars from public, anon, authenticated;
revoke all on public.registrars from ipo_api;
do $$
begin
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        execute 'revoke all on public.registrars from ipo_app';
    end if;
end $$;
grant all on public.registrars to service_role;

-- 2. Shuru ki values ---------------------------------------------------------------------
-- Pakke (eipo_samples/ipomaster 08-12-2026 me ye codes aaye):
--   BIGSHARE (BONLONR), KARVY (GUJVICTORY, INTEGRIS ...), LINK (INCRDFIN, TMCINDIA ...),
--   MAS (SBTAPES), INTEGRATED (ACOL, YOGIRAJ), MSPL (IEMLRR).
-- ANUMAAN (pakka karna hai):
--   MSPL    = Maashitla Securities: code samples me hai, par kis registrar ka hai ye anumaan.
--   SKYLINE, CAMEO, PURVA: samples me nahi aaye; NSE ka code kya hai, pata nahi.
-- website: pakke URL milne tak null.
insert into public.registrars (code, full_name) values
    ('BIGSHARE',   'Bigshare Services'),
    ('KARVY',      'KFin Technologies'),
    ('LINK',       'MUFG Intime India (Link Intime)'),
    ('MAS',        'MAS Services'),
    ('INTEGRATED', 'Integrated Registry Management'),
    ('MSPL',       'Maashitla Securities'),            -- ANUMAAN
    ('SKYLINE',    'Skyline Financial Services'),      -- ANUMAAN (code)
    ('CAMEO',      'Cameo Corporate Services'),        -- ANUMAAN (code)
    ('PURVA',      'Purva Sharegistry')                -- ANUMAAN (code)
on conflict (code) do nothing;

-- 3. View: 27 purane columns usi kram me, registrar_name aakhir me ----------------------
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
    coalesce(r.full_name, i.registrar) as registrar_name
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
        'rhp_url', 'updated_at', 'min_bid_quantity', 'registrar_name'];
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

    -- registrars: sirf service_role (aur owner).
    foreach r in array array['public', 'anon', 'authenticated', 'ipo_api', 'ipo_app'] loop
        if (r = 'public' or exists (select 1 from pg_catalog.pg_roles where rolname = r))
           and has_table_privilege(r, 'public.registrars', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') then
            raise exception '% can access public.registrars', r;
        end if;
    end loop;
    if not (select relrowsecurity from pg_catalog.pg_class where oid = 'public.registrars'::regclass) then
        raise exception 'registrars RLS off';
    end if;
end $$;

-- 5. Migration history (Supabase CLI ki table ho tabhi) ---------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261210000000', 'create_registrars')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
