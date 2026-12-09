-- IPO Kasauti: IPO-wise application number series (merchant banker ki di hui form number range).
--
-- Jaise JBL121690001 se JBL121691001: series_prefix 'JBL', series_width 9, series_start 121690001,
-- series_end 121691001. series_next = agla number jo milega (end + 1 = series khatam).
-- Number = series_prefix || lpad(series_next, series_width, '0'). Paanchon column saath NULL
-- (series nahi) ya saath bhare. Series ho to asli (dry run nahi) application ka number yahin se
-- aata hai aur wahi har bid ke remark me jaata hai; khatam ho jaaye to prefix + sequence par wapas.
--
-- Audit: series badle (start/end/prefix/width) to admin_audit_log me 'ipo.series.*' row.
-- Sirf series_next badhne (number allot hone) par na audit row, na updated_at.
-- Naye table/role nahi: ipo_app ke paas ipo_settings par select/insert/update pehle se hai.
-- Requires 20261212000000 (ipo_settings). Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261214000000_ipo_number_series.sql
begin;

do $$
begin
    if to_regclass('public.ipo_settings') is null then
        raise exception 'apply 20261212000000_admin_ipo_settings.sql first';
    end if;
end $$;

alter table public.ipo_settings
    add column series_prefix text check (series_prefix ~ '^[A-Z]{0,8}$'),
    add column series_width  smallint check (series_width between 1 and 16),
    add column series_start  bigint check (series_start >= 0),
    add column series_end    bigint,
    add column series_next   bigint,
    add constraint ipo_settings_series_check check (
        (series_prefix is null and series_width is null and series_start is null
            and series_end is null and series_next is null)
        or (series_prefix is not null and series_width is not null and series_start is not null
            and series_end is not null and series_next is not null
            and series_end >= series_start
            and series_next between series_start and series_end + 1
            and char_length(series_prefix) + series_width <= 16
            and char_length(series_end::text) <= series_width)
    );

-- updated_at: sirf series_next badla ho (number allot hua) to mat chhedo.
create or replace function public.ipo_settings_before_write() returns trigger
language plpgsql security invoker set search_path = '' as $$
begin
    if tg_op = 'UPDATE'
       and new.application_number_prefix is not distinct from old.application_number_prefix
       and new.series_prefix is not distinct from old.series_prefix
       and new.series_width is not distinct from old.series_width
       and new.series_start is not distinct from old.series_start
       and new.series_end is not distinct from old.series_end
       and new.updated_by is not distinct from old.updated_by
       and new.series_next is distinct from old.series_next then
        new.updated_at := old.updated_at;
        return new;
    end if;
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

-- Prefix ya series badle tabhi audit row (old = new par kuch nahi). Series ka value 'START-END'.
create or replace function public.ipo_settings_audit() returns trigger
language plpgsql security invoker set search_path = '' as $$
declare
    v_old text;
    v_new text;
    v_old_series text;
    v_new_series text;
    v_who text;
    v_ipo uuid;
begin
    if tg_op <> 'INSERT' then
        v_old := old.application_number_prefix;
        v_old_series := old.series_prefix || lpad(old.series_start::text, old.series_width, '0')
            || '-' || old.series_prefix || lpad(old.series_end::text, old.series_width, '0');
    end if;
    if tg_op <> 'DELETE' then
        v_new := new.application_number_prefix;
        v_new_series := new.series_prefix || lpad(new.series_start::text, new.series_width, '0')
            || '-' || new.series_prefix || lpad(new.series_end::text, new.series_width, '0');
        v_who := new.updated_by;
        v_ipo := new.ipo_id;
    else
        v_who := 'db:' || current_user;
        v_ipo := old.ipo_id;
    end if;
    if v_old is distinct from v_new then
        insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
        values (v_who, 'ipo.prefix.' || lower(tg_op), v_ipo, v_old, v_new);
    end if;
    if v_old_series is distinct from v_new_series then
        insert into public.admin_audit_log (admin_email, action, ipo_id, old_value, new_value)
        values (v_who, 'ipo.series.' || lower(tg_op), v_ipo, v_old_series, v_new_series);
    end if;
    return null;
end $$;

revoke all on function public.ipo_settings_before_write(), public.ipo_settings_audit()
    from public, anon, authenticated, ipo_api, ipo_app;

-- Jaanch: haq nahi badle (naye column purane table grants ke andar hain).
do $$
begin
    if has_table_privilege('ipo_api', 'public.ipo_settings', 'SELECT')
       or has_table_privilege('anon', 'public.ipo_settings', 'SELECT')
       or has_table_privilege('authenticated', 'public.ipo_settings', 'SELECT') then
        raise exception 'ipo_number_series check failed: ipo_settings par anjaan haq';
    end if;
    if not has_table_privilege('ipo_app', 'public.ipo_settings', 'UPDATE') then
        raise exception 'ipo_number_series check failed: ipo_app update nahi kar sakta';
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261214000000', 'ipo_number_series')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
