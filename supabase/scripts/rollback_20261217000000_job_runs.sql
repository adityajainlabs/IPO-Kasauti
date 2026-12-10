-- Rollback for supabase/migrations/20261217000000_job_runs.sql. Haath se chalao.
--
-- Pehle purana server deploy karo: naya server har job run par job_runs me likhta hai.
-- Itihaas (job_runs, nse_session_log) hamesha ke liye chala jaata hai, isliye guard:
--   set ipo_kasauti.drop_job_runs = 'yes';
begin;

do $$
begin
    if coalesce(current_setting('ipo_kasauti.drop_job_runs', true), '') <> 'yes' then
        raise exception 'guard: pehle  set ipo_kasauti.drop_job_runs = ''yes'';  chalao (job itihaas mit jaayega)';
    end if;
end $$;

drop table public.job_runs;
drop table public.nse_session_log;
delete from supabase_migrations.schema_migrations where version = '20261217000000';
commit;

notify pgrst, 'reload schema';
