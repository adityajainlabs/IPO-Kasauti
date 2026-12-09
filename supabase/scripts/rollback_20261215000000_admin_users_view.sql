-- Rollback for supabase/migrations/20261215000000_admin_users_view.sql. Haath se chalao.
--
-- Pehle purana server deploy karo: naya server admin applications/users me is view ko padhta hai.
begin;
drop view public.admin_users;
delete from supabase_migrations.schema_migrations where version = '20261215000000';
commit;

notify pgrst, 'reload schema';
