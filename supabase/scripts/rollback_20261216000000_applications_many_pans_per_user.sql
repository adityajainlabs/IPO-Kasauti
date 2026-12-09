-- Rollback for supabase/migrations/20261216000000_applications_many_pans_per_user.sql. Haath se chalao.
--
-- Pehle purana server aur purana app. Agar kisi user ki ek IPO me do chalti applications hain to
-- index nahi banega (unique violation): pehle unhe dekho, phir chalao.
begin;
create unique index applications_one_active_per_user_ipo
    on public.applications (user_id, ipo_id)
    where status in ('pending', 'submitted', 'queued', 'submitting') and not dry_run;
delete from supabase_migrations.schema_migrations where version = '20261216000000';
commit;
