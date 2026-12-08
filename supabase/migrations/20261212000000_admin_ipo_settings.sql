-- IPO Kasauti: admin ke IPO-wise settings (abhi sirf application number ka prefix) aur audit log.
--
-- ipo_settings      ek IPO ki ek row. application_number_prefix NULL = default (env
--                   APPLICATION_NUMBER_PREFIX). Go API (ipo_app) ya Supabase Table Editor se badle.
-- admin_audit_log   append-only. Row sirf ipo_settings ke trigger likhte hain, isliye Table Editor
--                   ka badlaav bhi darj hota hai. UPDATE/DELETE/TRUNCATE kisi ko nahi (trigger rokta
--                   hai, owner/service_role ko bhi).
--
-- updated_by: API admin ka email likhta hai. Koi aur role (Table Editor = postgres) updated_by na
-- de / na badle to trigger 'db:' || current_user likhta hai.
-- Prefix badalne se purani applications ke number NAHI badalte; sirf nayi applications par lagta hai.
--
-- RLS on. anon/authenticated/ipo_api ko kuch nahi. ipo_app: ipo_settings select/insert/update,
-- admin_audit_log select/insert (policies sirf ipo_app ke liye).
-- Requires 20261209000100 (ipo_app). Re-runnable nahi.
-- Rollback: supabase/scripts/rollback_20261212000000_admin_ipo_settings.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'apply 20261209000100_create_ipo_app_role.sql first';
    end if;
    if to_regclass('public.applications') is null then
        raise exception 'apply 20261209000000_create_applications.sql first';
    end if;
end $$;

-- 1. Tables -----------------------------------------------------------------------------------
create table public.ipo_settings (
    ipo_id                     uuid primary key references public.ipos (id),
    application_number_prefix  text check (application_number_prefix ~ '^[A-Z]{1,4}$'),
    updated_at                 timestamptz not null default now(),
    updated_by                 text not null check (char_length(updated_by) between 3 and 254)
);

create table public.admin_audit_log (
    id           bigserial primary key,
    at           timestamptz not null default now(),
    admin_email  text not null check (char_length(admin_email) between 3 and 254),
    action       text not null check (action ~ '^[a-z][a-z0-9_.]{2,39}$'),
    ipo_id       uuid,
    old_value    text check (char_length(old_value) <= 200),
    new_value    text check (char_length(new_value) <= 200)
);

create index admin_audit_log_at_idx on public.admin_audit_log (at desc, id desc);

-- 2. Triggers ---------------------------------------------------------------------------------
-- updated_at hamesha; ipo_app ke alawa koi updated_by na de/na badle to 'db:<role>'.
create function public.ipo_settings_before_write() returns trigger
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

-- Prefix badla ho tabhi audit row (old = new par kuch nahi).
create function public.ipo_settings_audit() returns trigger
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

create function public.admin_audit_log_append_only() returns trigger
language plpgsql security invoker set search_path = '' as $$
begin
    raise exception 'admin_audit_log append-only hai: % mana', tg_op;
end $$;

revoke all on function public.ipo_settings_before_write(), public.ipo_settings_audit(),
    public.admin_audit_log_append_only() from public, anon, authenticated, ipo_api, ipo_app;

create trigger ipo_settings_before_write before insert or update on public.ipo_settings
    for each row execute function public.ipo_settings_before_write();
create trigger ipo_settings_audit after insert or update or delete on public.ipo_settings
    for each row execute function public.ipo_settings_audit();
create trigger admin_audit_log_no_change before update or delete on public.admin_audit_log
    for each row execute function public.admin_audit_log_append_only();
create trigger admin_audit_log_no_truncate before truncate on public.admin_audit_log
    for each statement execute function public.admin_audit_log_append_only();

-- 3. RLS + grants -----------------------------------------------------------------------------
alter table public.ipo_settings enable row level security;
alter table public.admin_audit_log enable row level security;

-- Supabase naye objects par anon/authenticated/service_role ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.ipo_settings, public.admin_audit_log
    from public, anon, authenticated, ipo_api, ipo_app, service_role;
revoke all on sequence public.admin_audit_log_id_seq
    from public, anon, authenticated, ipo_api, ipo_app, service_role;

grant select, insert, update, delete on public.ipo_settings to service_role;
grant select, insert on public.admin_audit_log to service_role;
grant usage, select on sequence public.admin_audit_log_id_seq to service_role;

grant select, insert, update on public.ipo_settings to ipo_app;
grant select, insert on public.admin_audit_log to ipo_app;
grant usage on sequence public.admin_audit_log_id_seq to ipo_app;

create policy ipo_app_select on public.ipo_settings for select to ipo_app using (true);
create policy ipo_app_insert on public.ipo_settings for insert to ipo_app with check (true);
create policy ipo_app_update on public.ipo_settings for update to ipo_app using (true) with check (true);
create policy ipo_app_select on public.admin_audit_log for select to ipo_app using (true);
create policy ipo_app_insert on public.admin_audit_log for insert to ipo_app with check (true);

-- 4. Jaanch (effective haq) -------------------------------------------------------------------
do $$
declare
    problems text[] := '{}';
    found text;
    r text;
    t text;
begin
    foreach r in array array['public', 'anon', 'authenticated', 'ipo_api'] loop
        if r <> 'public' and not exists (select 1 from pg_catalog.pg_roles where rolname = r) then
            continue;
        end if;
        foreach t in array array['public.ipo_settings', 'public.admin_audit_log'] loop
            if has_table_privilege(r, t, 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
               or has_any_column_privilege(r, t, 'SELECT,INSERT,UPDATE,REFERENCES') then
                problems := array_append(problems, format('%s ko %s par haq', r, t));
            end if;
        end loop;
        if has_sequence_privilege(r, 'public.admin_audit_log_id_seq', 'USAGE,SELECT,UPDATE') then
            problems := array_append(problems, format('%s ko admin_audit_log_id_seq par haq', r));
        end if;
    end loop;

    if not has_table_privilege('ipo_app', 'public.ipo_settings', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.ipo_settings', 'INSERT')
       or not has_table_privilege('ipo_app', 'public.ipo_settings', 'UPDATE')
       or not has_table_privilege('ipo_app', 'public.admin_audit_log', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.admin_audit_log', 'INSERT')
       or not has_sequence_privilege('ipo_app', 'public.admin_audit_log_id_seq', 'USAGE') then
        problems := array_append(problems, 'ipo_app ka zaroori haq nahi');
    end if;
    if has_table_privilege('ipo_app', 'public.ipo_settings', 'DELETE,TRUNCATE,REFERENCES,TRIGGER')
       or has_sequence_privilege('ipo_app', 'public.admin_audit_log_id_seq', 'UPDATE') then
        problems := array_append(problems, 'ipo_app ko zyada haq');
    end if;

    -- Audit log: update/delete/truncate kisi role ko grant nahi (owner ko trigger rokta hai).
    select string_agg(r2.rolname, ', ') into found
      from pg_catalog.pg_roles r2
     where r2.rolname in ('anon', 'authenticated', 'ipo_api', 'ipo_app', 'service_role')
       and has_table_privilege(r2.oid, 'public.admin_audit_log', 'UPDATE,DELETE,TRUNCATE');
    if found is not null then
        problems := array_append(problems, ('admin_audit_log par update/delete: ' || found));
    end if;
    if (select count(*) from pg_catalog.pg_trigger
         where tgrelid = 'public.admin_audit_log'::regclass and not tgisinternal) <> 2 then
        problems := array_append(problems, 'admin_audit_log ke append-only triggers nahi');
    end if;
    if (select count(*) from pg_catalog.pg_trigger
         where tgrelid = 'public.ipo_settings'::regclass and not tgisinternal) <> 2 then
        problems := array_append(problems, 'ipo_settings ke triggers nahi');
    end if;

    if exists (select 1 from pg_catalog.pg_class
                where oid in ('public.ipo_settings'::regclass, 'public.admin_audit_log'::regclass)
                  and not relrowsecurity) then
        problems := array_append(problems, 'RLS on nahi hua');
    end if;
    select string_agg(format('%s.%s', pol.polrelid::regclass, pol.polname), ', ') into found
      from pg_catalog.pg_policy pol
     where pol.polrelid in ('public.ipo_settings'::regclass, 'public.admin_audit_log'::regclass)
       and pol.polroles <> array['ipo_app'::regrole::oid];
    if found is not null then
        problems := array_append(problems, ('policies for other roles: ' || found));
    end if;
    if exists (select 1 from pg_catalog.pg_policy
                where polrelid = 'public.admin_audit_log'::regclass and polcmd in ('w', 'd', '*')) then
        problems := array_append(problems, 'admin_audit_log must be append-only');
    end if;
    if exists (select 1 from pg_catalog.pg_policy
                where polrelid = 'public.ipo_settings'::regclass and polcmd in ('d', '*')) then
        problems := array_append(problems, 'ipo_settings par delete policy');
    end if;

    if cardinality(problems) > 0 then
        raise exception 'admin_ipo_settings check failed: %', array_to_string(problems, '; ');
    end if;
end $$;

-- 5. Migration history (Supabase CLI ki table ho tabhi) ---------------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261212000000', 'admin_ipo_settings')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
