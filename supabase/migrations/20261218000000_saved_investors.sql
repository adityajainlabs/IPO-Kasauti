-- IPO Kasauti: saved PANs on the account (app + website dono me wahi list).
--
-- public.saved_investors: ek user ke saved investors (parivaar ke PAN). Naam, PAN, depository,
--   DP id, client/BO id aur UPI sirf investor_enc me (AES-256-GCM, Go API ki APP_ENCRYPTION_KEY;
--   AAD = "saved:<user_id>:<id>"). Saaf sirf pan_last4 aur pan_hmac (keyed; ek user ka ek PAN ek baar).
-- Pehle ye list sirf phone (secure storage) ya browser (localStorage) me thi; naya app/website pehli
--   login par wahan se yahan le aata hai aur device se hata deta hai.
-- Sirf ipo_app (Go API) ke liye. anon/authenticated/ipo_api/service_role ko kuch nahi.
-- Requires 20261209000100 (ipo_app). Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261218000000_saved_investors.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'apply 20261209000100_create_ipo_app_role.sql first';
    end if;
    if to_regclass('public.saved_investors') is not null then
        raise exception 'saved_investors pehle se hai: ye migration dobara nahi chalti';
    end if;
end $$;

-- 1. Table ------------------------------------------------------------------------------------
create table public.saved_investors (
    id               uuid primary key,                                   -- app/website banata hai (upsert)
    user_id          uuid not null,                                      -- Supabase auth user id (sub)
    investor_enc     bytea not null check (octet_length(investor_enc) between 29 and 4096),
    enc_key_version  smallint not null default 1 check (enc_key_version = 1),
    pan_last4        text not null check (pan_last4 ~ '^[0-9]{3}[A-Z]$'),
    pan_hmac         bytea not null check (octet_length(pan_hmac) = 32),
    created_at       timestamptz not null default now(),
    updated_at       timestamptz not null default now(),
    constraint saved_investors_one_pan_per_user unique (user_id, pan_hmac)
);

create index saved_investors_user_idx on public.saved_investors (user_id, created_at, id);

comment on table public.saved_investors is 'Account ke saved PANs. Investor data sirf investor_enc me (encrypted). Sirf ipo_app.';

-- 2. RLS + grants -----------------------------------------------------------------------------
alter table public.saved_investors enable row level security;

-- Supabase naye objects par anon/authenticated/service_role ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.saved_investors from public, anon, authenticated, ipo_api, ipo_app, service_role;

grant select, insert, update, delete on public.saved_investors to ipo_app;

create policy ipo_app_all on public.saved_investors for all to ipo_app using (true) with check (true);

-- 3. Jaanch (effective haq) -------------------------------------------------------------------
do $$
declare
    r text;
begin
    foreach r in array array['anon', 'authenticated', 'ipo_api', 'service_role'] loop
        if has_table_privilege(r, 'public.saved_investors', 'SELECT')
           or has_table_privilege(r, 'public.saved_investors', 'INSERT')
           or has_table_privilege(r, 'public.saved_investors', 'UPDATE')
           or has_table_privilege(r, 'public.saved_investors', 'DELETE') then
            raise exception 'saved_investors check failed: % ko haq hai', r;
        end if;
    end loop;
    if not has_table_privilege('ipo_app', 'public.saved_investors', 'SELECT,INSERT,UPDATE,DELETE') then
        raise exception 'saved_investors check failed: ipo_app ke haq adhoore';
    end if;
    if (select count(*) from pg_catalog.pg_policies
         where schemaname = 'public' and tablename = 'saved_investors') <> 1 then
        raise exception 'saved_investors check failed: policies ki ginti galat';
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261218000000', 'saved_investors')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
