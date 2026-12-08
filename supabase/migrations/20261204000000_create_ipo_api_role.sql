-- IPO Kasauti: restricted login role for the FastAPI backend (ipo_api).
--
-- Creates the role or fails. It never adopts an existing role: memberships, default privileges,
-- settings or a password left on a same-named role would survive any ALTER/REVOKE we could write.
-- Intentionally NOT re-runnable. The migration history records it once; to redo, run
-- supabase/scripts/rollback_20261204000000_create_ipo_api_role.sql first.
--
-- No password here. Until one is set out of band (psql \password ipo_api) the role cannot log in.
-- Writes no table data: role DDL, role settings and grants only.
-- Rollback: supabase/scripts/rollback_20261204000000_create_ipo_api_role.sql
begin;

do $$
begin
    if exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_api') then
        raise exception 'role ipo_api already exists; refusing to adopt it. Audit and drop it first.';
    end if;
end $$;

create role ipo_api with login nosuperuser nocreatedb nocreaterole noinherit
    noreplication nobypassrls connection limit 20;

alter role ipo_api set default_transaction_read_only = on;
alter role ipo_api set statement_timeout = '5s';
alter role ipo_api set lock_timeout = '2s';
alter role ipo_api set idle_in_transaction_session_timeout = '15s';

-- Schema USAGE: grant it only if this executor can (owner or WITH GRANT OPTION). Otherwise the
-- GRANT would be a silent no-op with a WARNING. Either way, the post-check below requires that
-- ipo_api ends up with effective USAGE (directly or through PUBLIC), or the migration aborts.
do $$
begin
    if has_schema_privilege(current_user, 'public', 'USAGE WITH GRANT OPTION') then
        grant usage on schema public to ipo_api;
    end if;
end $$;

grant select on public.ipo_public to ipo_api;

-- Post-conditions on EFFECTIVE privileges (direct grants + anything inherited from PUBLIC).
-- Any failure aborts the whole migration, role creation included.
do $$
declare
    problems text[] := '{}';   -- always add with array_append: text[] || 'literal' parses the literal as an array
    found text;
begin
    -- ipo_api must not be a member of any role: membership allows SET ROLE (and, with INHERIT,
    -- automatic use) of that role's privileges. NOINHERIT does not stop SET ROLE.
    select string_agg(r.rolname, ', ') into found
      from pg_catalog.pg_auth_members am
      join pg_catalog.pg_roles r on r.oid = am.roleid
     where am.member = 'ipo_api'::regrole;
    if found is not null then
        problems := array_append(problems, ('ipo_api is a member of: ' || found));
    end if;

    -- No role may be a member of ipo_api (it could SET ROLE ipo_api, act as the API in audit
    -- trails, and inherit whatever ipo_api is granted later), except the grant PostgreSQL 16+
    -- gives the creating role automatically: ADMIN only, without INHERIT and without SET.
    -- inherit_option/set_option exist only on PostgreSQL 16+; to_jsonb keeps this valid on 15.
    select string_agg(format('%s(admin=%s, inherit=%s, set=%s)', m.rolname, am.admin_option,
                             coalesce(to_jsonb(am) ->> 'inherit_option', 'n/a'),
                             coalesce(to_jsonb(am) ->> 'set_option', 'n/a')), ', ') into found
      from pg_catalog.pg_auth_members am
      join pg_catalog.pg_roles m on m.oid = am.member
     where am.roleid = 'ipo_api'::regrole
       and not (m.rolname = current_user
                and am.admin_option
                and not coalesce((to_jsonb(am) ->> 'inherit_option')::boolean, false)
                and not coalesce((to_jsonb(am) ->> 'set_option')::boolean, false));
    if found is not null then
        problems := array_append(problems, ('roles are members of ipo_api: ' || found));
    end if;

    if has_database_privilege('ipo_api', current_database(), 'CREATE') then
        problems := array_append(problems, 'CREATE on database');
    end if;
    if not has_schema_privilege('ipo_api', 'public', 'USAGE') then
        problems := array_append(problems, 'missing effective USAGE on schema public');
    end if;
    if has_schema_privilege('ipo_api', 'public', 'CREATE') then
        problems := array_append(problems, 'CREATE on schema public');
    end if;
    if not has_table_privilege('ipo_api', 'public.ipo_public', 'SELECT') then
        problems := array_append(problems, 'missing SELECT on public.ipo_public');
    end if;
    if has_table_privilege('ipo_api', 'public.ipo_public', 'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') then
        problems := array_append(problems, 'write/other privilege on public.ipo_public');
    end if;

    -- Every other relation in schema public: no table- OR column-level privilege at all.
    select string_agg(c.oid::regclass::text, ', ') into found
      from pg_catalog.pg_class c
     where c.relnamespace = 'public'::regnamespace
       and c.relkind in ('r', 'p', 'v', 'm', 'f', 'S')
       and c.oid <> 'public.ipo_public'::regclass
       and (has_table_privilege('ipo_api', c.oid, 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
            or (c.relkind <> 'S' and has_any_column_privilege('ipo_api', c.oid, 'SELECT,INSERT,UPDATE,REFERENCES')));
    if found is not null then
        problems := array_append(problems, ('privileges on: ' || found));
    end if;

    -- SECURITY DEFINER functions in public that ipo_api could execute (EXECUTE is granted to
    -- PUBLIC by default for every new function; see docs/database.md, function policy).
    select string_agg(p.oid::regprocedure::text, ', ') into found
      from pg_catalog.pg_proc p
     where p.pronamespace = 'public'::regnamespace and p.prosecdef
       and has_function_privilege('ipo_api', p.oid, 'EXECUTE');
    if found is not null then
        problems := array_append(problems, ('can execute SECURITY DEFINER: ' || found));
    end if;

    if cardinality(problems) > 0 then
        raise exception 'ipo_api isolation check failed: %', array_to_string(problems, '; ');
    end if;
end $$;

commit;
