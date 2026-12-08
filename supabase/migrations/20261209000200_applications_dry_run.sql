-- IPO Kasauti: applications.dry_run (APPLY_DRY_RUN). Dry run me NSE ko kuch nahi jaata; aisi rows
-- asli orders se alag dikhni chahiye aur asli application ko rokni nahi chahiye.
--
-- - Naya column dry_run boolean not null default false (purani rows = asli).
-- - "Ek chalti application" wale dono partial unique index ab sirf asli (not dry_run) rows par.
-- ipo_app ke grants table-level hain: naya column apne aap shamil. Koi policy nahi badalti.
-- Requires 20261209000100. Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261209000200_applications_dry_run.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'apply 20261209000100_create_ipo_app_role.sql first';
    end if;
end $$;

alter table public.applications add column dry_run boolean not null default false;

drop index public.applications_one_active_per_user_ipo;
drop index public.applications_one_active_per_pan_ipo;
create unique index applications_one_active_per_user_ipo
    on public.applications (user_id, ipo_id) where status in ('pending', 'submitted') and not dry_run;
create unique index applications_one_active_per_pan_ipo
    on public.applications (pan_hmac, ipo_id) where status in ('pending', 'submitted') and not dry_run;

do $$
begin
    if not has_column_privilege('ipo_app', 'public.applications', 'dry_run', 'SELECT,INSERT')
       or has_column_privilege('anon', 'public.applications', 'dry_run', 'SELECT')
       or has_column_privilege('authenticated', 'public.applications', 'dry_run', 'SELECT')
       or has_column_privilege('ipo_api', 'public.applications', 'dry_run', 'SELECT') then
        raise exception 'dry_run column grants galat';
    end if;
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261209000200', 'applications_dry_run')
        on conflict do nothing;
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
