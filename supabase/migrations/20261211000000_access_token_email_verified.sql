-- IPO Kasauti: Supabase "Custom Access Token" hook jo token me top-level email_verified daalta hai.
--
-- Login sirf Google Sign-In. API (backend-go/internal/auth) har token me email_verified === true
-- maangta hai, warna 403. Supabase ka access token ye claim khud nahi deta; user_metadata wala
-- email_verified user khud updateUser(data: ...) se badal sakta hai, isliye uspar bharosa nahi.
-- Ye function auth.users.email_confirmed_at se claim bharta hai (Google verified email par
-- Supabase ise bharta hai); user ise badal nahi sakta.
--
-- Migration ke BAAD Supabase Dashboard: Authentication > Hooks > Customize Access Token (JWT)
-- Claims hook > Postgres > schema public, function access_token_email_verified > Enable.
-- Hook on hone tak API har token par 403 sign_in_not_allowed deta hai.
--
-- Function supabase_auth_admin ke roop me chalta hai (security invoker), jo auth.users ka owner
-- hai. Sirf supabase_auth_admin execute kar sakta hai; anon/authenticated/PUBLIC/ipo_api/ipo_app nahi.
-- Re-run safe nahi (function pehle se ho to fail).
-- Rollback: supabase/scripts/rollback_20261211000000_access_token_email_verified.sql
-- (PEHLE dashboard me hook band karo, warna saare logins fail).
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'supabase_auth_admin') then
        raise exception 'role supabase_auth_admin nahi: ye Supabase database nahi lagta';
    end if;
    if to_regclass('auth.users') is null then
        raise exception 'auth.users nahi: ye Supabase database nahi lagta';
    end if;
    if to_regprocedure('public.access_token_email_verified(jsonb)') is not null then
        raise exception 'public.access_token_email_verified(jsonb) pehle se hai (migration dobara?)';
    end if;
end $$;

-- 1. Function ---------------------------------------------------------------------------
create function public.access_token_email_verified(event jsonb)
returns jsonb
language plpgsql
stable
security invoker
set search_path = ''
as $$
declare
    claims    jsonb := coalesce(event -> 'claims', '{}'::jsonb);
    confirmed boolean;
begin
    select u.email_confirmed_at is not null
      into confirmed
      from auth.users u
     where u.id = (event ->> 'user_id')::uuid;
    -- User na mile = false (kabhi true ka anumaan nahi).
    claims := jsonb_set(claims, '{email_verified}', to_jsonb(coalesce(confirmed, false)));
    return jsonb_set(event, '{claims}', claims);
end;
$$;

-- 2. Haq: sirf supabase_auth_admin ----------------------------------------------------
revoke all on function public.access_token_email_verified(jsonb) from public, anon, authenticated;
do $$
declare
    r text;
begin
    foreach r in array array['ipo_api', 'ipo_app'] loop
        if exists (select 1 from pg_catalog.pg_roles where rolname = r) then
            execute format('revoke all on function public.access_token_email_verified(jsonb) from %I', r);
        end if;
    end loop;
end $$;
grant usage on schema public to supabase_auth_admin;
grant execute on function public.access_token_email_verified(jsonb) to supabase_auth_admin;

-- 3. Jaanch ----------------------------------------------------------------------------
do $$
declare
    r text;
begin
    if not has_function_privilege('supabase_auth_admin', 'public.access_token_email_verified(jsonb)', 'EXECUTE') then
        raise exception 'supabase_auth_admin cannot execute the hook';
    end if;
    foreach r in array array['public', 'anon', 'authenticated', 'ipo_api', 'ipo_app'] loop
        if (r = 'public' or exists (select 1 from pg_catalog.pg_roles where rolname = r))
           and has_function_privilege(r, 'public.access_token_email_verified(jsonb)', 'EXECUTE') then
            raise exception '% can execute public.access_token_email_verified', r;
        end if;
    end loop;
end $$;

-- 4. Migration history (Supabase CLI ki table ho tabhi) ---------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261211000000', 'access_token_email_verified')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;
