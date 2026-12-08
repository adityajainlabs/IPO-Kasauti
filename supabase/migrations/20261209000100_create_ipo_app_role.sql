-- IPO Kasauti: writer login role for the Go API's apply features (ipo_app).
--
-- ipo_app likh sakta hai sirf applications, application_bids, eipo_job_state (SELECT, INSERT,
-- UPDATE; DELETE nahi) aur application_events (SELECT, INSERT: append-only). IPO data sirf
-- ipo_public view se padhta hai; ipos, ipo_sources, snapshots par koi haq nahi. ipo_api waisa hi
-- read-only rehta hai.
--
-- Tables par RLS on hai (20261209000000). ipo_app BYPASSRLS nahi hai, isliye sirf ipo_app ke liye
-- policies (USING true): anon/authenticated/ipo_api ke liye ab bhi koi policy nahi.
--
-- Role banata hai ya fail: kabhi pehle se bana role nahi apnata (ipo_api migration jaisa).
-- Re-runnable nahi; dobara ke liye pehle rollback script. Password yahan nahi: alag se
-- (psql \password ipo_app) set karo, tab tak login nahi hota.
-- Requires 20261209000000_create_applications.sql.
-- Rollback: supabase/scripts/rollback_20261209000100_create_ipo_app_role.sql
begin;

do $$
begin
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_app') then
        raise exception 'role ipo_app already exists; refusing to adopt it. Audit and drop it first.';
    end if;
    if to_regclass('public.applications') is null then
        raise exception 'apply 20261209000000_create_applications.sql first';
    end if;
end $$;

create role ipo_app with login nosuperuser nocreatedb nocreaterole noinherit
    noreplication nobypassrls connection limit 20;

alter role ipo_app set statement_timeout = '10s';
alter role ipo_app set lock_timeout = '2s';
alter role ipo_app set idle_in_transaction_session_timeout = '15s';

do $$
begin
    if has_schema_privilege(current_user, 'public', 'USAGE WITH GRANT OPTION') then
        grant usage on schema public to ipo_app;
    end if;
end $$;

grant select on public.ipo_public to ipo_app;
grant select, insert, update on public.applications, public.application_bids,
    public.eipo_job_state to ipo_app;
grant select, insert on public.application_events to ipo_app;
grant usage on sequence public.application_number_seq, public.application_bids_id_seq,
    public.application_events_id_seq to ipo_app;

-- Sirf ipo_app ke liye. Command-wise, taaki events par UPDATE/DELETE policy bhi na ho.
create policy ipo_app_select on public.applications for select to ipo_app using (true);
create policy ipo_app_insert on public.applications for insert to ipo_app with check (true);
create policy ipo_app_update on public.applications for update to ipo_app using (true) with check (true);
create policy ipo_app_select on public.application_bids for select to ipo_app using (true);
create policy ipo_app_insert on public.application_bids for insert to ipo_app with check (true);
create policy ipo_app_update on public.application_bids for update to ipo_app using (true) with check (true);
create policy ipo_app_select on public.eipo_job_state for select to ipo_app using (true);
create policy ipo_app_insert on public.eipo_job_state for insert to ipo_app with check (true);
create policy ipo_app_update on public.eipo_job_state for update to ipo_app using (true) with check (true);
create policy ipo_app_select on public.application_events for select to ipo_app using (true);
create policy ipo_app_insert on public.application_events for insert to ipo_app with check (true);

-- Post-conditions on EFFECTIVE privileges. Koi bhi galti poori migration (role samet) rok deti hai.
do $$
declare
    problems text[] := '{}';
    found text;
    allowed regclass[] := array['public.ipo_public'::regclass, 'public.applications'::regclass,
        'public.application_bids'::regclass, 'public.application_events'::regclass,
        'public.eipo_job_state'::regclass, 'public.application_number_seq'::regclass,
        'public.application_bids_id_seq'::regclass, 'public.application_events_id_seq'::regclass];
begin
    select string_agg(r.rolname, ', ') into found
      from pg_catalog.pg_auth_members am
      join pg_catalog.pg_roles r on r.oid = am.roleid
     where am.member = 'ipo_app'::regrole;
    if found is not null then
        problems := array_append(problems, ('ipo_app is a member of: ' || found));
    end if;

    -- Creator ko PG16+ apne aap ADMIN (bina INHERIT/SET) deta hai: woh theek. Baaki koi member nahi.
    select string_agg(m.rolname, ', ') into found
      from pg_catalog.pg_auth_members am
      join pg_catalog.pg_roles m on m.oid = am.member
     where am.roleid = 'ipo_app'::regrole
       and not (m.rolname = current_user
                and am.admin_option
                and not coalesce((to_jsonb(am) ->> 'inherit_option')::boolean, false)
                and not coalesce((to_jsonb(am) ->> 'set_option')::boolean, false));
    if found is not null then
        problems := array_append(problems, ('roles are members of ipo_app: ' || found));
    end if;

    if has_database_privilege('ipo_app', current_database(), 'CREATE') then
        problems := array_append(problems, 'CREATE on database');
    end if;
    if not has_schema_privilege('ipo_app', 'public', 'USAGE') then
        problems := array_append(problems, 'missing effective USAGE on schema public');
    end if;
    if has_schema_privilege('ipo_app', 'public', 'CREATE') then
        problems := array_append(problems, 'CREATE on schema public');
    end if;

    -- Theek yahi haq, na kam na zyada.
    if not has_table_privilege('ipo_app', 'public.ipo_public', 'SELECT')
       or has_table_privilege('ipo_app', 'public.ipo_public', 'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') then
        problems := array_append(problems, 'ipo_public must be SELECT only');
    end if;
    if not has_table_privilege('ipo_app', 'public.applications', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.applications', 'INSERT')
       or not has_table_privilege('ipo_app', 'public.applications', 'UPDATE')
       or not has_table_privilege('ipo_app', 'public.application_bids', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.application_bids', 'INSERT')
       or not has_table_privilege('ipo_app', 'public.application_bids', 'UPDATE')
       or not has_table_privilege('ipo_app', 'public.eipo_job_state', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.eipo_job_state', 'INSERT')
       or not has_table_privilege('ipo_app', 'public.eipo_job_state', 'UPDATE')
       or not has_table_privilege('ipo_app', 'public.application_events', 'SELECT')
       or not has_table_privilege('ipo_app', 'public.application_events', 'INSERT') then
        problems := array_append(problems, 'missing a required grant');
    end if;
    if has_table_privilege('ipo_app', 'public.applications', 'DELETE,TRUNCATE,REFERENCES,TRIGGER')
       or has_table_privilege('ipo_app', 'public.application_bids', 'DELETE,TRUNCATE,REFERENCES,TRIGGER')
       or has_table_privilege('ipo_app', 'public.eipo_job_state', 'DELETE,TRUNCATE,REFERENCES,TRIGGER')
       or has_table_privilege('ipo_app', 'public.application_events', 'UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') then
        problems := array_append(problems, 'delete/update-events/other privilege granted');
    end if;
    if has_sequence_privilege('ipo_app', 'public.application_number_seq', 'UPDATE')
       or has_sequence_privilege('ipo_app', 'public.application_bids_id_seq', 'UPDATE')
       or has_sequence_privilege('ipo_app', 'public.application_events_id_seq', 'UPDATE') then
        problems := array_append(problems, 'setval (UPDATE) on a sequence');
    end if;

    -- Baaki har relation (ipos, ipo_sources, snapshots, views ...): koi haq nahi.
    select string_agg(c.oid::regclass::text, ', ') into found
      from pg_catalog.pg_class c
     where c.relnamespace = 'public'::regnamespace
       and c.relkind in ('r', 'p', 'v', 'm', 'f', 'S')
       and c.oid <> all (allowed)
       and (has_table_privilege('ipo_app', c.oid, 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
            or (c.relkind <> 'S' and has_any_column_privilege('ipo_app', c.oid, 'SELECT,INSERT,UPDATE,REFERENCES')));
    if found is not null then
        problems := array_append(problems, ('privileges on: ' || found));
    end if;

    select string_agg(p.oid::regprocedure::text, ', ') into found
      from pg_catalog.pg_proc p
     where p.pronamespace = 'public'::regnamespace and p.prosecdef
       and has_function_privilege('ipo_app', p.oid, 'EXECUTE');
    if found is not null then
        problems := array_append(problems, ('can execute SECURITY DEFINER: ' || found));
    end if;

    -- Policies sirf ipo_app ke liye (koi PUBLIC/anon/authenticated/ipo_api policy nahi).
    select string_agg(format('%s.%s', pol.polrelid::regclass, pol.polname), ', ') into found
      from pg_catalog.pg_policy pol
     where pol.polrelid in ('public.applications'::regclass, 'public.application_bids'::regclass,
                            'public.application_events'::regclass, 'public.eipo_job_state'::regclass)
       and pol.polroles <> array['ipo_app'::regrole::oid];
    if found is not null then
        problems := array_append(problems, ('policies for other roles: ' || found));
    end if;
    if exists (select 1 from pg_catalog.pg_policy
                where polrelid = 'public.application_events'::regclass and polcmd in ('w', 'd', '*')) then
        problems := array_append(problems, 'application_events must be append-only');
    end if;

    -- ipo_api ab bhi read-only: nayi tables par kuch nahi.
    if has_table_privilege('ipo_api', 'public.applications', 'SELECT,INSERT,UPDATE,DELETE') then
        problems := array_append(problems, 'ipo_api can touch applications');
    end if;

    if cardinality(problems) > 0 then
        raise exception 'ipo_app isolation check failed: %', array_to_string(problems, '; ');
    end if;
end $$;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261209000100', 'create_ipo_app_role')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
