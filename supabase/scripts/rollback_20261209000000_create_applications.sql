-- Rollback for supabase/migrations/20261209000000_create_applications.sql. Haath se chalao,
-- rollback_20261209000100_create_ipo_app_role.sql ke BAAD.
--
-- DHYAN: saari applications, bids, events aur allotment checkpoint MIT jaate hain. Ye asli NSE
-- orders ka record hai. Agar applications me ek bhi row hai to script ruk jaati hai; tab bhi
-- mitana ho to (pehle backup lekar) isi session me pehle chalao:
--     set ipo_kasauti.drop_applications = 'yes';
-- ipos, ipo_public aur baaki tables nahi chhoota.
begin;

do $$
begin
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'pehle rollback_20261209000100_create_ipo_app_role.sql chalao';
    end if;
    if exists (select 1 from public.applications)
       and coalesce(current_setting('ipo_kasauti.drop_applications', true), '') <> 'yes' then
        raise exception 'applications me rows hain (asli orders). Backup lo; phir set ipo_kasauti.drop_applications = ''yes''';
    end if;
end $$;

drop table public.application_events;
drop table public.application_bids;
drop table public.applications;
drop table public.eipo_job_state;
drop sequence public.application_number_seq;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261209000000';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
