-- Rollback of 20261211000000_access_token_email_verified.sql.
--
-- PEHLE Supabase Dashboard: Authentication > Hooks > Customize Access Token hook BAND karo.
-- Hook on rehte function hata to Supabase naya token nahi de paayega (saare logins fail). Ye
-- script hook ki setting nahi dekh sakta, isliye ek pakka switch maangta hai:
--   set ipo_kasauti.hook_disabled = 'yes';  (isi session me, script se pehle)
-- Rollback ke baad API har token par 403 deta hai (email_verified nahi).
begin;

do $$
begin
    if coalesce(current_setting('ipo_kasauti.hook_disabled', true), '') <> 'yes' then
        raise exception 'pehle dashboard me hook band karo, phir: set ipo_kasauti.hook_disabled = ''yes'';';
    end if;
    if to_regprocedure('public.access_token_email_verified(jsonb)') is null then
        raise exception 'public.access_token_email_verified(jsonb) nahi hai: rollback ki zaroorat nahi';
    end if;
end $$;

drop function public.access_token_email_verified(jsonb);

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261211000000';
    end if;
end $$;

commit;
