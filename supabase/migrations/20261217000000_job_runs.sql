-- IPO Kasauti: jobs ka itihaas (admin "Jobs" page) aur NSE login ki ginti.
--
-- public.job_runs: sync / holidays / allotment ka har run (schedule ya manual). Ek job ki ek hi
--   'running' row (unique index): DB khud do chalu run nahi hone deta. API startup par bachi
--   'running' rows ko 'failed' ("interrupted") karti hai. 90 din se purani rows sync hatata hai.
-- public.nse_session_log: har NSE login ka waqt aur nateeja (login_ok / login_failed). Koi login
--   ID, token ya password nahi. 90 din se purani rows sync hatata hai.
-- Dono sirf ipo_app (Go API) ke liye. anon/authenticated/ipo_api/service_role ko kuch nahi.
-- Requires 20261209000100 (ipo_app). Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261217000000_job_runs.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'apply 20261209000100_create_ipo_app_role.sql first';
    end if;
    if to_regclass('public.job_runs') is not null or to_regclass('public.nse_session_log') is not null then
        raise exception 'job_runs / nse_session_log pehle se hai: ye migration dobara nahi chalti';
    end if;
end $$;

-- 1. Tables -----------------------------------------------------------------------------------
create table public.job_runs (
    id            uuid primary key default gen_random_uuid(),
    job           text not null check (job in ('sync', 'holidays', 'allotment')),
    trigger       text not null check (trigger in ('schedule', 'manual')),
    triggered_by  text check (char_length(triggered_by) between 3 and 254),
    started_at    timestamptz not null default now(),
    finished_at   timestamptz,
    status        text not null default 'running' check (status in ('running', 'success', 'failed', 'skipped')),
    summary       jsonb,
    error         text check (char_length(error) <= 500),
    constraint job_runs_running_has_no_end check ((status = 'running') = (finished_at is null)),
    constraint job_runs_manual_has_admin check (trigger = 'schedule' or triggered_by is not null)
);

create index job_runs_job_started_idx on public.job_runs (job, started_at desc);
create index job_runs_started_idx on public.job_runs (started_at desc, id desc);
create unique index job_runs_one_running_per_job on public.job_runs (job) where status = 'running';

comment on table public.job_runs is 'sync/holidays/allotment ka har run. Sirf ipo_app (Go API).';

create table public.nse_session_log (
    id    bigserial primary key,
    at    timestamptz not null default now(),
    kind  text not null check (kind in ('login_ok', 'login_failed'))
);

create index nse_session_log_at_idx on public.nse_session_log (at desc);

comment on table public.nse_session_log is 'NSE eIPO login ka waqt aur nateeja. Koi ID/token nahi. Sirf ipo_app.';

-- 2. RLS + grants -----------------------------------------------------------------------------
alter table public.job_runs enable row level security;
alter table public.nse_session_log enable row level security;

-- Supabase naye objects par anon/authenticated/service_role ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.job_runs, public.nse_session_log
    from public, anon, authenticated, ipo_api, ipo_app, service_role;
revoke all on sequence public.nse_session_log_id_seq
    from public, anon, authenticated, ipo_api, ipo_app, service_role;

grant select, insert, update, delete on public.job_runs to ipo_app;
grant select, insert, delete on public.nse_session_log to ipo_app;
grant usage on sequence public.nse_session_log_id_seq to ipo_app;

create policy ipo_app_all on public.job_runs for all to ipo_app using (true) with check (true);
create policy ipo_app_select on public.nse_session_log for select to ipo_app using (true);
create policy ipo_app_insert on public.nse_session_log for insert to ipo_app with check (true);
create policy ipo_app_delete on public.nse_session_log for delete to ipo_app using (true);

-- 3. Jaanch (effective haq) -------------------------------------------------------------------
do $$
declare
    r text;
    t text;
begin
    foreach t in array array['public.job_runs', 'public.nse_session_log'] loop
        foreach r in array array['anon', 'authenticated', 'ipo_api', 'service_role'] loop
            if has_table_privilege(r, t, 'SELECT') or has_table_privilege(r, t, 'INSERT')
               or has_table_privilege(r, t, 'UPDATE') or has_table_privilege(r, t, 'DELETE') then
                raise exception 'job_runs check failed: % ko % par haq hai', r, t;
            end if;
        end loop;
    end loop;
    if not has_table_privilege('ipo_app', 'public.job_runs', 'SELECT,INSERT,UPDATE,DELETE') then
        raise exception 'job_runs check failed: ipo_app ke haq adhoore';
    end if;
    if not has_table_privilege('ipo_app', 'public.nse_session_log', 'SELECT,INSERT,DELETE')
       or has_table_privilege('ipo_app', 'public.nse_session_log', 'UPDATE') then
        raise exception 'job_runs check failed: nse_session_log par ipo_app ke haq galat';
    end if;
    if (select count(*) from pg_catalog.pg_policies
         where schemaname = 'public' and tablename in ('job_runs', 'nse_session_log')) <> 4 then
        raise exception 'job_runs check failed: policies ki ginti galat';
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261217000000', 'job_runs')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
