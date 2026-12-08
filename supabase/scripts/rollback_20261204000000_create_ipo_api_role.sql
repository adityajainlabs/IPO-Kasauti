-- Rollback for supabase/migrations/20261204000000_create_ipo_api_role.sql. Run by hand,
-- after rolling back 20261204000100 (otherwise the hardened view is left with no backend reader).
--
-- Before running: query R0 in supabase/scripts/verify_access.sql must show only privilege ('a')
-- dependencies on public.ipo_public and schema public.
--
-- Plain DROP ROLE on purpose: if ipo_api has gained any privilege or object elsewhere it fails and
-- names the dependency. Investigate; do not use DROP OWNED.
-- pg_terminate_backend is not transactional: if DROP ROLE fails, the sessions are already gone.
-- Writes no table data.
begin;

alter role ipo_api nologin;                          -- no new sessions

revoke select on public.ipo_public from ipo_api;

do $$
begin
    if has_schema_privilege(current_user, 'public', 'USAGE WITH GRANT OPTION') then
        revoke usage on schema public from ipo_api;
    end if;
end $$;

select pg_catalog.pg_terminate_backend(pid)          -- existing sessions (pooler server connections too)
  from pg_catalog.pg_stat_activity
 where usename = 'ipo_api';

drop role ipo_api;

commit;
