-- Rollback for supabase/migrations/20261218000000_saved_investors.sql. Haath se chalao.
--
-- Pehle purana server, purana app aur purani website: naye wale saved PANs isi table se padhte hain.
-- Users ke saved PANs hamesha ke liye chale jaate hain (device par bhi nahi bache, naye app ne hata
-- diye the), isliye guard:
--   set ipo_kasauti.drop_saved_investors = 'yes';
begin;

do $$
begin
    if coalesce(current_setting('ipo_kasauti.drop_saved_investors', true), '') <> 'yes' then
        raise exception 'guard: pehle  set ipo_kasauti.drop_saved_investors = ''yes'';  chalao (saved PANs mit jaayenge)';
    end if;
end $$;

drop table public.saved_investors;
delete from supabase_migrations.schema_migrations where version = '20261218000000';
commit;

notify pgrst, 'reload schema';
