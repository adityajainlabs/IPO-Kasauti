-- Rollback for supabase/migrations/20261212000000_admin_ipo_settings.sql. Haath se chalao.
--
-- Pehle API me ADMIN_EMAILS hatao. ipo_settings ke override aur poora admin_audit_log mit jaayenge:
-- zaroorat ho to pehle export karo. Data ho to script rukti hai; jaan-boojh kar mitane ke liye
-- usi session me pehle:  set ipo_kasauti.drop_admin_settings = 'yes';
-- Applications ke number nahi badalte (woh applications table me hain).
begin;

do $$
begin
    if (exists (select 1 from public.ipo_settings) or exists (select 1 from public.admin_audit_log))
       and coalesce(current_setting('ipo_kasauti.drop_admin_settings', true), '') <> 'yes' then
        raise exception 'ipo_settings/admin_audit_log me data hai; export karke set ipo_kasauti.drop_admin_settings = ''yes''';
    end if;
end $$;

drop policy ipo_app_select on public.ipo_settings;
drop policy ipo_app_insert on public.ipo_settings;
drop policy ipo_app_update on public.ipo_settings;
drop policy ipo_app_select on public.admin_audit_log;
drop policy ipo_app_insert on public.admin_audit_log;

-- Pehle ipo_settings (uska trigger audit log me likhta hai), phir audit log.
drop table public.ipo_settings;
drop table public.admin_audit_log;

drop function public.ipo_settings_before_write();
drop function public.ipo_settings_audit();
drop function public.admin_audit_log_append_only();

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261212000000';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
