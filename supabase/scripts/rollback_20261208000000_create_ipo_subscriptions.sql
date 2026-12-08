-- Rollback for supabase/migrations/20261208000000_create_ipo_subscriptions.sql. Haath se chalao.
-- DHYAN: saare subscription snapshots (data) mit jaate hain. Baaki tables nahi chhoota.
begin;

drop view if exists public.ipo_subscription_latest;
drop table if exists public.ipo_subscription_snapshots;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261208000000';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
