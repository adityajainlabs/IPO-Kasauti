-- IPO Kasauti: subscription (catwise demand) ke snapshots.
--
-- ipo_subscription_snapshots  har sync run ke catwise ka ek snapshot (category/sub-category wise).
--                             Andar ki table: sirf service_role (sync) likhta/padhta hai.
-- ipo_subscription_latest     view: har ipo + category + sub_category ki sabse taaza row, sirf un
--                             IPOs ki jo ipo_public me dikhte hain. Sirf ipo_api aur service_role padhein.
--
-- Requires 20261204000000_create_ipo_api_role.sql aur 20261204000100_harden_ipo_public.sql.
-- Re-runnable nahi: table pehle se ho to fail. Rollback:
-- supabase/scripts/rollback_20261208000000_create_ipo_subscriptions.sql
-- Koi maujooda data nahi badalta.
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_api') then
        raise exception 'apply 20261204000000_create_ipo_api_role.sql first';
    end if;
    if to_regclass('public.ipo_public') is null then
        raise exception 'public.ipo_public nahi mila: pehli migrations lagao';
    end if;
    if position('needs_review' in pg_catalog.pg_get_viewdef('public.ipo_public'::regclass)) = 0 then
        raise exception 'apply 20261204000100_harden_ipo_public.sql first';
    end if;
end $$;

-- 1. Snapshots ---------------------------------------------------------------
create table public.ipo_subscription_snapshots (
    id            bigserial primary key,
    ipo_id        uuid not null references public.ipos (id),
    captured_at   timestamptz not null,
    category      text not null,
    sub_category  text not null default '',
    quantity      bigint not null,
    bid_count     bigint not null,
    unique (ipo_id, captured_at, category, sub_category)
);

create index ipo_subscription_snapshots_latest_idx
    on public.ipo_subscription_snapshots (ipo_id, category, sub_category, captured_at desc);

-- RLS on, koi policy nahi: anon/authenticated ke liye sab band. service_role BYPASSRLS hai.
alter table public.ipo_subscription_snapshots enable row level security;

-- Supabase naye objects par anon/authenticated ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.ipo_subscription_snapshots from public, anon, authenticated;
revoke all on sequence public.ipo_subscription_snapshots_id_seq from public, anon, authenticated;
grant all on public.ipo_subscription_snapshots to service_role;
grant usage, select on sequence public.ipo_subscription_snapshots_id_seq to service_role;

-- 2. Taaza view ----------------------------------------------------------------
-- Owner ke haq se padhta hai (security_invoker = false), isliye ipo_api ko table par koi haq
-- nahi chahiye. security_barrier: ipo_public wala filter pehle lagta hai.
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

-- 3. Jaanch (effective haq, PUBLIC samet) --------------------------------------
do $$
declare
    r text;
begin
    foreach r in array array['public', 'anon', 'authenticated'] loop
        if exists (select 1 from pg_catalog.pg_roles where rolname = r) or r = 'public' then
            if has_table_privilege(r, 'public.ipo_subscription_snapshots', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
               or has_table_privilege(r, 'public.ipo_subscription_latest', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
               or has_sequence_privilege(r, 'public.ipo_subscription_snapshots_id_seq', 'USAGE,SELECT,UPDATE') then
                raise exception '% ko subscription objects par haq mila', r;
            end if;
        end if;
    end loop;
    if has_table_privilege('ipo_api', 'public.ipo_subscription_snapshots', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
       or has_any_column_privilege('ipo_api', 'public.ipo_subscription_snapshots', 'SELECT') then
        raise exception 'ipo_api table padh/likh sakta hai: sirf view chahiye';
    end if;
    if not has_table_privilege('ipo_api', 'public.ipo_subscription_latest', 'SELECT')
       or has_table_privilege('ipo_api', 'public.ipo_subscription_latest', 'INSERT,UPDATE,DELETE,TRUNCATE') then
        raise exception 'ipo_api ke paas view par sirf SELECT hona chahiye';
    end if;
    if not (select reloptions @> array['security_invoker=false', 'security_barrier=true']
              from pg_catalog.pg_class where oid = 'public.ipo_subscription_latest'::regclass) then
        raise exception 'ipo_subscription_latest options nahi lage';
    end if;
end $$;

-- 4. Migration history (Supabase CLI ki table ho tabhi) -------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261208000000', 'create_ipo_subscriptions')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
