-- Rollback for supabase/migrations/20261214000000_ipo_number_series.sql. Haath se chalao.
--
-- Pehle purana server deploy karo (naya server series columns padhta hai). Series ki settings mit
-- jaayengi; jo application numbers ban chuke woh applications table me waise hi rehte hain.
-- Series bhari ho to script rukti hai; jaan-boojh kar mitane ke liye usi session me pehle:
--   set ipo_kasauti.drop_number_series = 'yes';
begin;

do $$
begin
    if exists (select 1 from public.ipo_settings where series_start is not null)
       and coalesce(current_setting('ipo_kasauti.drop_number_series', true), '') <> 'yes' then
        raise exception 'ipo_settings me series hai; set ipo_kasauti.drop_number_series = ''yes''';
    end if;
end $$;

-- Triggers band karke column girao (warna har row par audit 'ipo.series.update' likhega).
alter table public.ipo_settings disable trigger user;
alter table public.ipo_settings
    drop constraint ipo_settings_series_check,
    drop column series_prefix, drop column series_width, drop column series_start,
    drop column series_end, drop column series_next;
alter table public.ipo_settings enable trigger user;

-- 20261212000000 wale functions wapas.
create or replace function public.ipo_settings_before_write() returns trigger
language plpgsql security invoker set search_path = '' as $$
begin
    new.updated_at := now();
    if current_user <> 'ipo_app' then
        if tg_op = 'INSERT' then
            if new.updated_by is null then
                new.updated_by := 'db:' || current_user;
            end if;
        elsif new.updated_by is not distinct from old.updated_by then
            new.updated_by := 'db:' || current_user;
        end if;
    end if;
    return new;
end $$;

create or replace function public.ipo_settings_audit() returns trigger
language plpgsql security invoker set search_path = '' as $$
declare
    v_old text;
    v_new text;
    v_who text;
    v_ipo uuid;
begin
    if tg_op = 'INSERT' then
        v_new := new.application_number_prefix;
        v_who := new.updated_by;
        v_ipo := new.ipo_id;
    elsif tg_op = 'UPDATE' then
        v_old := old.application_number_prefix;
        v_new := new.application_number_prefix;
        v_who := new.updated_by;
        v_ipo := new.ipo_id;
    else
        v_old := old.application_number_prefix;
        v_who := 'db:' || current_user;
        v_ipo := old.ipo_id;
    end if;
    if v_old is not distinct from v_new then
        return null;
    end if;
    insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
    values (v_who, 'ipo.prefix.' || lower(tg_op), v_ipo, v_old, v_new);
    return null;
end $$;

revoke all on function public.ipo_settings_before_write(), public.ipo_settings_audit()
    from public, anon, authenticated, ipo_api, ipo_app;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261214000000';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
