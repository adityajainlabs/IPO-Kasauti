-- IPO Kasauti: ek account se parivaar ke kai PAN, ek hi IPO me.
--
-- Pehle: ek user ki ek IPO me ek hi chalti application (applications_one_active_per_user_ipo).
-- Ab: app saare saved PANs se ek saath apply karta hai, isliye ye index hat raha hai.
-- "Ek PAN, ek IPO me ek hi chalti application" (applications_one_active_per_pan_ipo) waisa hi rehta
-- hai: wahi PAN do baar nahi ja sakta, chahe account koi bhi ho.
-- Naya table/role/grant nahi. Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261216000000_applications_many_pans_per_user.sql
begin;

drop index public.applications_one_active_per_user_ipo;

do $$
begin
    if to_regclass('public.applications_one_active_per_pan_ipo') is null then
        raise exception 'many_pans_per_user check failed: per-PAN index nahi mila';
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261216000000', 'applications_many_pans_per_user')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;
