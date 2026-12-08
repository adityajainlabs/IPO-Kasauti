-- IPO Kasauti: pre-apply queue. Bidding samay ke bahar (IPO upcoming, din shuru hone se pehle, ya
-- band hone ke baad par aage bidding din bacha ho) ki application poori validation ke baad
-- "queued" hoti hai; API ka sender agle bidding din khulne par NSE ko bhejta hai.
--
-- applications:
--   status       + 'queued' (NSE ko nahi gayi), 'submitting' (sender ne claim kiya, bhej raha hai)
--   queued_for   agla bidding din (IST date); queued par zaroori
--   sent_at      sender ke claim ka samay (NSE add ki koshish); reconcile iske hisaab se
--   fail_code    hamari taraf ki galti ka code (jaise price_band_changed); NSE ka reason alag
-- "Ek IPO me ek chalti application" (user aur PAN dono) ab queued/submitting bhi ginta hai.
-- nse_holidays: ipo_app ko sirf SELECT (bidding din ginne ke liye).
--
-- Requires 20261212000000 (aur 20261209000200 dry_run). Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261213000000_applications_queue.sql
begin;

do $$
begin
    if to_regclass('public.ipo_settings') is null then
        raise exception 'apply 20261212000000_admin_ipo_settings.sql first';
    end if;
    if to_regclass('public.nse_holidays') is null then
        raise exception 'apply 20261210000100_nse_holidays_expected_dates.sql first';
    end if;
    if not exists (select 1 from pg_catalog.pg_constraint
                    where conrelid = 'public.applications'::regclass and conname = 'applications_status_check') then
        raise exception 'applications_status_check nahi mila: constraint ka naam jaancho';
    end if;
end $$;

-- 1. Columns + status ---------------------------------------------------------------------------
alter table public.applications
    add column queued_for date,
    add column sent_at    timestamptz,
    add column fail_code  text check (fail_code ~ '^[a-z_]{3,40}$');

alter table public.applications drop constraint applications_status_check;
alter table public.applications add constraint applications_status_check
    check (status in ('pending', 'submitted', 'failed', 'cancelled', 'queued', 'submitting'));
alter table public.applications add constraint applications_queued_for_check
    check (status <> 'queued' or queued_for is not null);

-- 2. Indexes ------------------------------------------------------------------------------------
drop index public.applications_one_active_per_user_ipo;
drop index public.applications_one_active_per_pan_ipo;
create unique index applications_one_active_per_user_ipo
    on public.applications (user_id, ipo_id)
    where status in ('pending', 'submitted', 'queued', 'submitting') and not dry_run;
create unique index applications_one_active_per_pan_ipo
    on public.applications (pan_hmac, ipo_id)
    where status in ('pending', 'submitted', 'queued', 'submitting') and not dry_run;
create index applications_queued_idx on public.applications (queued_for, created_at, id) where status = 'queued';
create index applications_pending_sent_idx on public.applications ((coalesce(sent_at, created_at)))
    where status in ('pending', 'submitting');

-- 3. nse_holidays: ipo_app sirf padhe -----------------------------------------------------------
grant select on public.nse_holidays to ipo_app;
create policy ipo_app_select on public.nse_holidays for select to ipo_app using (true);

-- 4. Jaanch -------------------------------------------------------------------------------------
do $$
declare
    r text;
    def text;
begin
    select pg_catalog.pg_get_constraintdef(oid) into def from pg_catalog.pg_constraint
     where conrelid = 'public.applications'::regclass and conname = 'applications_status_check';
    if position('queued' in def) = 0 or position('submitting' in def) = 0 then
        raise exception 'status check me queued/submitting nahi: %', def;
    end if;
    foreach r in array array['applications_one_active_per_user_ipo', 'applications_one_active_per_pan_ipo'] loop
        def := pg_catalog.pg_get_indexdef(format('public.%I', r)::regclass);
        if position('queued' in def) = 0 or position('submitting' in def) = 0 or position('dry_run' in def) = 0 then
            raise exception '% galat: %', r, def;
        end if;
    end loop;

    if not has_table_privilege('ipo_app', 'public.nse_holidays', 'SELECT')
       or has_table_privilege('ipo_app', 'public.nse_holidays', 'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') then
        raise exception 'ipo_app ko nse_holidays par sirf SELECT';
    end if;
    foreach r in array array['public', 'anon', 'authenticated', 'ipo_api'] loop
        if (r = 'public' or exists (select 1 from pg_catalog.pg_roles where rolname = r))
           and has_table_privilege(r, 'public.nse_holidays', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') then
            raise exception '% can access public.nse_holidays', r;
        end if;
    end loop;
    if exists (select 1 from pg_catalog.pg_policy
                where polrelid = 'public.nse_holidays'::regclass and polroles <> array['ipo_app'::regrole::oid]) then
        raise exception 'nse_holidays par ipo_app ke alawa policy';
    end if;
    if not has_column_privilege('ipo_app', 'public.applications', 'queued_for', 'SELECT,INSERT,UPDATE')
       or has_column_privilege('anon', 'public.applications', 'queued_for', 'SELECT')
       or has_column_privilege('authenticated', 'public.applications', 'queued_for', 'SELECT')
       or has_column_privilege('ipo_api', 'public.applications', 'queued_for', 'SELECT') then
        raise exception 'queued_for column grants galat';
    end if;
end $$;

-- 5. Migration history (Supabase CLI ki table ho tabhi) -----------------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261213000000', 'applications_queue')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
