-- IPO Kasauti: admin dashboard ke liye users ka chhota view.
--
-- public.admin_users = auth.users ke sirf ye column: id, email, name (Google ka full_name / name),
-- created_at, last_sign_in_at. Password hash, tokens, phone, poora metadata nahi.
-- View owner ke haq se auth.users padhta hai (security_invoker nahi), isliye ipo_app ko auth schema
-- par koi haq nahi chahiye. Sirf ipo_app select kar sakta hai; anon/authenticated/ipo_api/
-- service_role ko kuch nahi (PostgREST se nahi dikhta).
-- Requires 20261209000100 (ipo_app). Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261215000000_admin_users_view.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'apply 20261209000100_create_ipo_app_role.sql first';
    end if;
    if to_regclass('auth.users') is null then
        raise exception 'auth.users nahi mili (Supabase project par chalao)';
    end if;
end $$;

create view public.admin_users as
select u.id,
       u.email::text as email,
       coalesce(u.raw_user_meta_data ->> 'full_name', u.raw_user_meta_data ->> 'name') as name,
       u.created_at,
       u.last_sign_in_at
  from auth.users u;

comment on view public.admin_users is 'Admin dashboard: users ki pehchan. Sirf ipo_app (Go API) padhta hai.';

revoke all on public.admin_users from public, anon, authenticated, ipo_api, ipo_app, service_role;
grant select on public.admin_users to ipo_app;

do $$
declare
    r text;
begin
    foreach r in array array['anon', 'authenticated', 'ipo_api', 'service_role'] loop
        if has_table_privilege(r, 'public.admin_users', 'SELECT') then
            raise exception 'admin_users_view check failed: % padh sakta hai', r;
        end if;
    end loop;
    if not has_table_privilege('ipo_app', 'public.admin_users', 'SELECT')
       or has_table_privilege('ipo_app', 'public.admin_users', 'INSERT,UPDATE,DELETE') then
        raise exception 'admin_users_view check failed: ipo_app ke haq galat';
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261215000000', 'admin_users_view')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
