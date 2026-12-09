-- IPO Kasauti: IPO ka logo aur company website.
--
-- ipo_settings.logo_url         Storage ke public bucket 'ipo-logos' ka URL. Admin API upload karke bharta hai.
-- ipo_settings.company_website  Company ki website (https). Sirf admin ke liye; ipo_public me nahi jaati.
-- ipo_public ke AAKHIR me logo_url (31 columns). View owner ke haq se chalta hai, isliye ipo_api ko
-- ipo_settings par koi haq nahi milta.
-- Bucket 'ipo-logos': public (padhna sabke liye), 500 KB, sirf PNG/JPG/WebP/SVG. storage.objects par
-- koi policy nahi: likhna sirf backend ki Storage S3 key se, yaani sirf admin API ke raaste.
--
-- Audit: logo ya website badle to admin_audit_log me 'ipo.logo.*' / 'ipo.website.*' row (trigger).
-- Requires 20261214000000 (ipo_settings series) aur 20261210000100 (ipo_public 30 columns).
-- Re-runnable nahi. Rollback: supabase/scripts/rollback_20261216000100_ipo_logo.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_attribute
                    where attrelid = to_regclass('public.ipo_settings') and attname = 'series_next' and not attisdropped) then
        raise exception 'apply 20261214000000_ipo_number_series.sql first';
    end if;
    if not exists (select 1 from pg_catalog.pg_attribute
                    where attrelid = 'public.ipo_public'::regclass and attname = 'expected_listing_date' and not attisdropped) then
        raise exception 'apply 20261210000100_nse_holidays_expected_dates.sql first';
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass)
       or (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipo_settings'::regclass) then
        raise exception 'ipo_public, ipos and ipo_settings must have the same owner (owner-rights view)';
    end if;
    if to_regclass('storage.buckets') is null then
        raise exception 'storage.buckets nahi mili: Supabase Storage chalu karo';
    end if;
end $$;

-- 1. Columns ----------------------------------------------------------------------------
-- 200: admin_audit_log.old_value / new_value ki had.
alter table public.ipo_settings
    add column logo_url text
        check (logo_url ~ '^https://[^[:space:]]+$' and char_length(logo_url) <= 200),
    add column company_website text
        check (company_website ~ '^https://[^[:space:]]+$' and char_length(company_website) <= 200);

-- 2. Audit: prefix, series, logo, website. Jo badla usi ki row (old = new par kuch nahi).
create or replace function public.ipo_settings_audit() returns trigger
language plpgsql security invoker set search_path = '' as $$
declare
    v_old text;
    v_new text;
    v_old_series text;
    v_new_series text;
    v_old_logo text;
    v_new_logo text;
    v_old_site text;
    v_new_site text;
    v_who text;
    v_ipo uuid;
begin
    if tg_op <> 'INSERT' then
        v_old := old.application_number_prefix;
        v_old_series := old.series_prefix || lpad(old.series_start::text, old.series_width, '0')
            || '-' || old.series_prefix || lpad(old.series_end::text, old.series_width, '0');
        v_old_logo := old.logo_url;
        v_old_site := old.company_website;
    end if;
    if tg_op <> 'DELETE' then
        v_new := new.application_number_prefix;
        v_new_series := new.series_prefix || lpad(new.series_start::text, new.series_width, '0')
            || '-' || new.series_prefix || lpad(new.series_end::text, new.series_width, '0');
        v_new_logo := new.logo_url;
        v_new_site := new.company_website;
        v_who := new.updated_by;
        v_ipo := new.ipo_id;
    else
        v_who := 'db:' || current_user;
        v_ipo := old.ipo_id;
    end if;
    if v_old is distinct from v_new then
        insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
        values (v_who, 'ipo.prefix.' || lower(tg_op), v_ipo, v_old, v_new);
    end if;
    if v_old_series is distinct from v_new_series then
        insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
        values (v_who, 'ipo.series.' || lower(tg_op), v_ipo, v_old_series, v_new_series);
    end if;
    if v_old_logo is distinct from v_new_logo then
        insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
        values (v_who, 'ipo.logo.' || lower(tg_op), v_ipo, v_old_logo, v_new_logo);
    end if;
    if v_old_site is distinct from v_new_site then
        insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
        values (v_who, 'ipo.website.' || lower(tg_op), v_ipo, v_old_site, v_new_site);
    end if;
    return null;
end $$;

revoke all on function public.ipo_settings_audit() from public, anon, authenticated, ipo_api, ipo_app;

-- 3. View: 30 purane columns usi kram me, logo_url aakhir me -----------------------------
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
    coalesce(i.listing_date, i.est_listing_date) as expected_listing_date,
    st.logo_url
from public.ipos i
left join public.registrars r on r.code = upper(btrim(i.registrar))
left join public.ipo_settings st on st.ipo_id = i.id
where not i.needs_review;

-- 4. Bucket: public, 500 KB, sirf tasveerein. Dashboard se pehle ban chuka ho to yahi settings lagengi.
insert into storage.buckets (id, name, public, file_size_limit, allowed_mime_types)
values ('ipo-logos', 'ipo-logos', true, 512000,
        array['image/png', 'image/jpeg', 'image/webp', 'image/svg+xml'])
on conflict (id) do update set public = excluded.public, file_size_limit = excluded.file_size_limit,
    allowed_mime_types = excluded.allowed_mime_types;

-- 5. Jaanch: contract, options, filter, haq ---------------------------------------------
do $$
declare
    expected text[] := array['id', 'company_name', 'symbol', 'isin', 'board', 'issue_type', 'status',
        'price_min', 'price_max', 'issue_price', 'face_value', 'lot_size', 'issue_size_shares',
        'fresh_issue_shares', 'ofs_shares', 'fresh_issue_amount', 'ofs_amount', 'pricing_method',
        'open_date', 'close_date', 'allotment_date', 'listing_date', 'registrar', 'lead_managers',
        'rhp_url', 'updated_at', 'min_bid_quantity', 'registrar_name', 'expected_allotment_date',
        'expected_listing_date', 'logo_url'];
    actual text[];
    found text;
begin
    select array_agg(attname::text order by attnum) into actual
      from pg_catalog.pg_attribute
     where attrelid = 'public.ipo_public'::regclass and attnum > 0 and not attisdropped;
    if actual is distinct from expected then
        raise exception 'ipo_public column contract changed: %', actual;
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
    -- View ke raaste sirf logo_url bahar jaata hai; table par ipo_api/anon/authenticated ka koi haq nahi.
    if has_table_privilege('ipo_api', 'public.ipo_settings', 'SELECT,INSERT,UPDATE,DELETE')
       or has_any_column_privilege('ipo_api', 'public.ipo_settings', 'SELECT,INSERT,UPDATE')
       or has_table_privilege('anon', 'public.ipo_settings', 'SELECT')
       or has_table_privilege('authenticated', 'public.ipo_settings', 'SELECT') then
        raise exception 'ipo_logo check failed: ipo_settings par anjaan haq';
    end if;
    if has_table_privilege('ipo_api', 'public.ipos', 'SELECT,INSERT,UPDATE,DELETE')
       or has_any_column_privilege('ipo_api', 'public.ipos', 'SELECT,INSERT,UPDATE') then
        raise exception 'ipo_api can touch public.ipos';
    end if;
    if not has_table_privilege('ipo_app', 'public.ipo_settings', 'UPDATE') then
        raise exception 'ipo_logo check failed: ipo_app update nahi kar sakta';
    end if;
    if (select count(*) from pg_catalog.pg_trigger
         where tgrelid = 'public.ipo_settings'::regclass and not tgisinternal) <> 2 then
        raise exception 'ipo_logo check failed: ipo_settings par 2 trigger chahiye';
    end if;
    if not exists (select 1 from storage.buckets
                    where id = 'ipo-logos' and public and file_size_limit = 512000
                      and allowed_mime_types = array['image/png', 'image/jpeg', 'image/webp', 'image/svg+xml']) then
        raise exception 'ipo_logo check failed: bucket ipo-logos ki settings galat';
    end if;
    -- Is bucket ke liye koi policy nahi honi chahiye (warna app ka user bhi likh sakega).
    if exists (select 1 from pg_catalog.pg_policies
                where schemaname = 'storage' and tablename = 'objects'
                  and (coalesce(qual, '') like '%ipo-logos%' or coalesce(with_check, '') like '%ipo-logos%')) then
        raise exception 'ipo_logo check failed: storage.objects par ipo-logos ki policy hai, hatao';
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261216000100', 'ipo_logo')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
