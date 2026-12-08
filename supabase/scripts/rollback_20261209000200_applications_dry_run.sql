-- Rollback for supabase/migrations/20261209000200_applications_dry_run.sql. Haath se chalao,
-- rollback_20261209000100 se PEHLE. Pehle API band karo (APPLY_ENABLED=false).
--
-- Dry run rows (dry_run = true) MIT jaati hain (bids aur events samet): unke bina purana index
-- (sirf status par) asli rows ko galat tarah rok sakta tha. Asli rows nahi chhooti.
begin;

delete from public.application_events
 where application_id in (select id from public.applications where dry_run);
delete from public.application_bids
 where application_id in (select id from public.applications where dry_run);
delete from public.applications where dry_run;

drop index public.applications_one_active_per_user_ipo;
drop index public.applications_one_active_per_pan_ipo;
alter table public.applications drop column dry_run;
create unique index applications_one_active_per_user_ipo
    on public.applications (user_id, ipo_id) where status in ('pending', 'submitted');
create unique index applications_one_active_per_pan_ipo
    on public.applications (pan_hmac, ipo_id) where status in ('pending', 'submitted');

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261209000200';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
