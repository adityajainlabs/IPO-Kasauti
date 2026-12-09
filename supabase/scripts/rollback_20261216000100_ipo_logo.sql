-- Rollback for supabase/migrations/20261216000100_ipo_logo.sql. Haath se chalao.
--
-- Pehle purana server deploy karo (naya server ipo_public.logo_url padhta hai). logo_url aur
-- company_website mit jaate hain. Bucket 'ipo-logos' aur uski files yahan NAHI hatti (Supabase SQL
-- se storage delete rokta hai): Dashboard > Storage se bucket khaali karke hatao.
-- Logo/website bhare hon to script rukti hai; jaan-boojh kar mitane ke liye usi session me pehle:
--   set ipo_kasauti.drop_ipo_logo = 'yes';
-- ipo_subscription_latest aur ipo_public drop karke 20261210000100 wale roop (30 columns) me dobara
-- bante hain, grants samet. Ek transaction: koi jaanch fail ho to kuch nahi badalta.
begin;

do $$
begin
    if exists (select 1 from public.ipo_settings where logo_url is not null or company_website is not null)
       and coalesce(current_setting('ipo_kasauti.drop_ipo_logo', true), '') <> 'yes' then
        raise exception 'ipo_settings me logo/website hai; set ipo_kasauti.drop_ipo_logo = ''yes''';
    end if;
end $$;

drop view public.ipo_subscription_latest;
drop view public.ipo_public;

create view public.ipo_public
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

-- Supabase naye views par anon/authenticated ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.ipo_public from public, anon, authenticated, service_role;
grant select on public.ipo_public to ipo_api, service_role;
grant select on public.ipo_public to ipo_app;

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

-- Triggers band karke column girao (warna har row par audit 'ipo.logo.update' likhega).
alter table public.ipo_settings disable trigger user;
alter table public.ipo_settings
    drop column logo_url,
    drop column company_website;
alter table public.ipo_settings enable trigger user;

-- 20261214000000 wala audit function wapas.
create or replace function public.ipo_settings_audit() returns trigger
language plpgsql security invoker set search_path = '' as $$
declare
    v_old text;
    v_new text;
    v_old_series text;
    v_new_series text;
    v_who text;
    v_ipo uuid;
begin
    if tg_op <> 'INSERT' then
        v_old := old.application_number_prefix;
        v_old_series := old.series_prefix || lpad(old.series_start::text, old.series_width, '0')
            || '-' || old.series_prefix || lpad(old.series_end::text, old.series_width, '0');
    end if;
    if tg_op <> 'DELETE' then
        v_new := new.application_number_prefix;
        v_new_series := new.series_prefix || lpad(new.series_start::text, new.series_width, '0')
            || '-' || new.series_prefix || lpad(new.series_end::text, new.series_width, '0');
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
    return null;
end $$;

revoke all on function public.ipo_settings_audit() from public, anon, authenticated, ipo_api, ipo_app;

do $$
declare
    r text;
begin
    if (select count(*) from pg_catalog.pg_attribute
         where attrelid = 'public.ipo_public'::regclass and attnum > 0 and not attisdropped) <> 30 then
        raise exception 'ipo_public me 30 columns chahiye';
    end if;
    if (select relowner from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass)
       <> (select relowner from pg_catalog.pg_class where oid = 'public.ipos'::regclass) then
        raise exception 'ipo_public and ipos must have the same owner: run this as the owner of ipos';
    end if;
    foreach r in array array['public', 'anon', 'authenticated'] loop
        if has_table_privilege(r, 'public.ipo_public', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
           or has_table_privilege(r, 'public.ipo_subscription_latest', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') then
            raise exception '% can access the recreated views', r;
        end if;
    end loop;
    if not has_table_privilege('ipo_api', 'public.ipo_public', 'SELECT')
       or not has_table_privilege('ipo_api', 'public.ipo_subscription_latest', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.ipo_public', 'SELECT') then
        raise exception 'ipo_api / ipo_app ka SELECT wapas nahi aaya';
    end if;
    if not (select bool_and(reloptions @> array['security_invoker=false', 'security_barrier=true'])
              from pg_catalog.pg_class
             where oid in ('public.ipo_public'::regclass, 'public.ipo_subscription_latest'::regclass)) then
        raise exception 'view options not applied';
    end if;

    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261216000100';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
