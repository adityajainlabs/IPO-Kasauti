-- Rollback for supabase/migrations/20261209000100_create_ipo_app_role.sql. Haath se chalao,
-- rollback_20261209000200 ke BAAD,
-- rollback_20261209000000 se PEHLE.
--
-- Pehle API ka apply band karo (APPLY_ENABLED=false) aur DATABASE_APP_URL hatao.
-- Plain DROP ROLE jaan-boojh kar: ipo_app ko kahin aur koi haq/object mila ho to fail hoga aur
-- dependency batayega. Jaancho; DROP OWNED mat chalao.
-- pg_terminate_backend transactional nahi: DROP ROLE fail ho to bhi sessions band ho chuke honge.
-- Koi table data nahi badalta.
begin;

do $$
begin
    if exists (select 1 from information_schema.columns
                where table_schema = 'public' and table_name = 'applications' and column_name = 'dry_run') then
        raise exception 'pehle rollback_20261209000200_applications_dry_run.sql chalao';
    end if;
end $$;

alter role ipo_app nologin;                          -- naye sessions band

drop policy ipo_app_select on public.applications;
drop policy ipo_app_insert on public.applications;
drop policy ipo_app_update on public.applications;
drop policy ipo_app_select on public.application_bids;
drop policy ipo_app_insert on public.application_bids;
drop policy ipo_app_update on public.application_bids;
drop policy ipo_app_select on public.eipo_job_state;
drop policy ipo_app_insert on public.eipo_job_state;
drop policy ipo_app_update on public.eipo_job_state;
drop policy ipo_app_select on public.application_events;
drop policy ipo_app_insert on public.application_events;

revoke all on public.applications, public.application_bids, public.application_events,
    public.eipo_job_state, public.ipo_public from ipo_app;
revoke all on sequence public.application_number_seq, public.application_bids_id_seq,
    public.application_events_id_seq from ipo_app;

do $$
begin
    if has_schema_privilege(current_user, 'public', 'USAGE WITH GRANT OPTION') then
        revoke usage on schema public from ipo_app;
    end if;
end $$;

select pg_catalog.pg_terminate_backend(pid)          -- chalte sessions (pooler ke bhi)
  from pg_catalog.pg_stat_activity
 where usename = 'ipo_app';

drop role ipo_app;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261209000100';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
