-- IPO Kasauti: READ-ONLY access verification queries. Nothing here writes, grants or revokes.
-- Run section by section (Supabase SQL editor as postgres, or psql). Expected results and abort
-- conditions: docs/database.md, "Verifying access".
--
--   V1-V12  before migrations 20261204000000 / 20261204000100 (and any time after)
--   H1-H3   migration history
--   D1      data fingerprint: run right before and after each migration or rollback
--   P1-P3   after 20261204000000 (ipo_api exists)
--   R0      before rollback_20261204000000_create_ipo_api_role.sql
--   F1      function policy audit
--   M1-M2   flagged-IPO review monitoring
--   DRIFT   after 20261204000100: raises an error if the hardening has been undone
--   V14     after 20261210000000: registrars (only service_role) and ipo_public.registrar_name
--   V15     after 20261210000100: nse_holidays (only service_role), holidays age, estimates

-- V1 platform facts --------------------------------------------------------------------------
select current_setting('server_version') as pg_version,
       current_setting('createrole_self_grant') as createrole_self_grant,
       current_user,
       (select rolsuper from pg_roles where rolname = current_user) as i_am_superuser,
       pg_get_userbyid((select nspowner from pg_namespace where nspname = 'public')) as public_schema_owner,
       has_schema_privilege(current_user, 'public', 'USAGE WITH GRANT OPTION') as can_grant_schema_usage,
       pg_has_role(current_user, 'pg_signal_backend', 'USAGE') as can_terminate_other_sessions;

-- V2 ipo_api must not exist yet (before 20261204000000: 0 rows from both) --------------------
select rolname, rolcanlogin, rolsuper, rolinherit, rolbypassrls from pg_roles where rolname = 'ipo_api';
select r.rolname as granted_role, m.rolname as member
  from pg_auth_members am join pg_roles r on r.oid = am.roleid join pg_roles m on m.oid = am.member
 where 'ipo_api' in (r.rolname, m.rolname);

-- V3 PUBLIC privileges on the database and on every schema -----------------------------------
select 'database' as kind, d.datname as name, a.privilege_type
  from pg_database d, aclexplode(coalesce(d.datacl, acldefault('d', d.datdba))) a
 where d.datname = current_database() and a.grantee = 0
union all
select 'schema', n.nspname, a.privilege_type
  from pg_namespace n, aclexplode(coalesce(n.nspacl, acldefault('n', n.nspowner))) a
 where a.grantee = 0
 order by 1, 2, 3;

-- V4 tables/views/sequences granted to PUBLIC, in schemas PUBLIC can use ----------------------
select c.oid::regclass as relation, c.relkind, a.privilege_type
  from pg_class c join pg_namespace n on n.oid = c.relnamespace
  cross join lateral aclexplode(coalesce(c.relacl,
        acldefault((case when c.relkind = 'S' then 's' else 'r' end)::"char", c.relowner))) a
 where a.grantee = 0 and c.relkind in ('r', 'p', 'v', 'm', 'f', 'S')
   and n.nspname not in ('pg_catalog', 'information_schema')
   and has_schema_privilege('public', n.oid, 'USAGE')
 order by 1, 3;

-- V5 column-level grants to PUBLIC -------------------------------------------------------------
select c.oid::regclass as relation, att.attname, a.privilege_type
  from pg_attribute att join pg_class c on c.oid = att.attrelid
  join pg_namespace n on n.oid = c.relnamespace
  cross join lateral aclexplode(att.attacl) a
 where a.grantee = 0 and n.nspname not in ('pg_catalog', 'information_schema');

-- V6 SECURITY DEFINER functions PUBLIC can execute, in schemas PUBLIC can use -----------------
select p.oid::regprocedure as function, pg_get_userbyid(p.proowner) as runs_as
  from pg_proc p join pg_namespace n on n.oid = p.pronamespace
 where p.prosecdef and n.nspname not in ('pg_catalog', 'information_schema')
   and has_schema_privilege('public', n.oid, 'USAGE')
   and has_function_privilege('public', p.oid, 'EXECUTE')
 order by 1;

-- V7 default privileges for future objects ---------------------------------------------------
-- No 'f' row for a creator = PostgreSQL's built-in default applies: EXECUTE to PUBLIC.
select pg_get_userbyid(d.defaclrole) as for_objects_created_by,
       coalesce(d.defaclnamespace::regnamespace::text, '(all schemas)') as in_schema,
       d.defaclobjtype as obj, coalesce(nullif(a.grantee, 0)::regrole::text, 'PUBLIC') as grantee,
       a.privilege_type
  from pg_default_acl d, aclexplode(d.defaclacl) a
 order by 1, 2, 3, 4, 5;

-- V8 effective access matrix -------------------------------------------------------------------
select r.role,
       has_schema_privilege(r.role, 'public', 'USAGE')                                    as schema_usage,
       has_schema_privilege(r.role, 'public', 'CREATE')                                   as schema_create,
       has_database_privilege(r.role, current_database(), 'CREATE')                       as db_create,
       has_database_privilege(r.role, current_database(), 'TEMP')                         as db_temp,
       has_table_privilege(r.role, 'public.ipo_public', 'SELECT')                         as view_select,
       has_table_privilege(r.role, 'public.ipo_public', 'INSERT,UPDATE,DELETE,TRUNCATE')  as view_write,
       has_table_privilege(r.role, 'public.ipos', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') as ipos_any,
       has_any_column_privilege(r.role, 'public.ipos', 'SELECT,INSERT,UPDATE')            as ipos_columns,
       has_table_privilege(r.role, 'public.ipo_sources', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') as sources_any,
       has_any_column_privilege(r.role, 'public.ipo_sources', 'SELECT,INSERT,UPDATE')     as sources_columns,
       has_function_privilege(r.role, 'public.ipos_guard_review()', 'EXECUTE')            as guard_execute
  from (values ('public'), ('anon'), ('authenticated'), ('service_role')) as r(role);
-- (ipo_api aur ipo_app ki jaanch V13 me.)

-- V9 ipo_public contract and protection (26 columns; 27 after 20261208000100) ------------------
select string_agg(format('%s %s', attname, format_type(atttypid, atttypmod)), ', ' order by attnum) as columns,
       count(*) as column_count
  from pg_attribute where attrelid = 'public.ipo_public'::regclass and attnum > 0 and not attisdropped;
select c.reloptions, pg_get_userbyid(c.relowner) as view_owner,
       pg_get_userbyid((select relowner from pg_class where oid = 'public.ipos'::regclass)) as ipos_owner,
       (select relrowsecurity from pg_class where oid = 'public.ipos'::regclass) as ipos_rls,
       (select relforcerowsecurity from pg_class where oid = 'public.ipos'::regclass) as ipos_force_rls,
       position('needs_review' in pg_get_viewdef(c.oid)) > 0 as filters_needs_review
  from pg_class c where c.oid = 'public.ipo_public'::regclass;

-- V10 flagged backlog --------------------------------------------------------------------------
select count(*) filter (where needs_review) as flagged,
       count(*) filter (where needs_review and status in ('upcoming', 'open')) as flagged_live,
       count(*) as total
  from public.ipos;

-- V12 live schema matches migration 20261202000000 (expected values in comments) --------------
select (select count(*) from information_schema.columns
         where table_schema = 'public' and table_name = 'ipos')                     as ipos_columns,      -- 32
       (select count(*) from information_schema.columns
         where table_schema = 'public' and table_name = 'ipo_sources')              as sources_columns,   -- 15
       (select count(*) from pg_indexes where schemaname = 'public' and indexname in
         ('ipos_status_idx', 'ipos_open_date_idx', 'ipos_symbol_idx', 'ipos_name_open_idx',
          'ipos_isin_idx', 'ipos_needs_review_idx', 'ipo_sources_ipo_id_idx'))       as named_indexes,     -- 7
       exists (select 1 from pg_constraint where conname = 'ipo_sources_key_unique'
                 and conrelid = 'public.ipo_sources'::regclass)                      as source_key_unique, -- t
       exists (select 1 from pg_trigger where tgname = 'ipos_guard_review'
                 and tgrelid = 'public.ipos'::regclass and not tgisinternal)         as guard_trigger,     -- t
       to_regprocedure('public.ipos_guard_review()') is not null                     as guard_function,    -- t
       (select relrowsecurity from pg_class where oid = 'public.ipo_sources'::regclass) as sources_rls,    -- t
       (select count(*) from pg_policies
         where schemaname = 'public' and tablename in ('ipos', 'ipo_sources'))       as policies;          -- 0

-- H1 migration history table: exists? which columns? (0 rows = no history table) -------------
select column_name, data_type
  from information_schema.columns
 where table_schema = 'supabase_migrations' and table_name = 'schema_migrations'
 order by ordinal_position;

-- H2 is 20261202000000 recorded? (only if H1 returned rows; expect 1 row) ---------------------
select version from supabase_migrations.schema_migrations where version = '20261202000000';

-- H3 full recorded history (only if H1 returned rows) -----------------------------------------
select version from supabase_migrations.schema_migrations order by version;

-- D1 data fingerprint: identical before and after every migration / rollback ------------------
-- Run outside sync windows (02:37, 05:37, 11:37, 14:37 UTC; up to 15 minutes each).
select 'ipos' as table_name, count(*) as row_count,
       md5(coalesce(string_agg(t::text, E'\n' order by t.id), '')) as fingerprint
  from public.ipos t
union all
select 'ipo_sources', count(*), md5(coalesce(string_agg(s::text, E'\n' order by s.id), ''))
  from public.ipo_sources s;

-- P1 ipo_api attributes, settings and memberships in BOTH directions --------------------------
select rolname, rolcanlogin, rolsuper, rolinherit, rolcreaterole, rolcreatedb, rolreplication,
       rolbypassrls, rolconnlimit, rolvaliduntil
  from pg_roles where rolname = 'ipo_api';
select array_to_string(setconfig, ' | ') as settings
  from pg_db_role_setting where setrole = (select oid from pg_roles where rolname = 'ipo_api');
-- roles ipo_api is a member of (expect 0 rows)
select r.rolname as ipo_api_is_member_of
  from pg_auth_members am join pg_roles r on r.oid = am.roleid
 where am.member = (select oid from pg_roles where rolname = 'ipo_api');
-- roles that are members of ipo_api (expect only the creator: admin true, inherit false, set false)
select m.rolname as member_of_ipo_api, am.admin_option,
       to_jsonb(am) ->> 'inherit_option' as inherit_option,
       to_jsonb(am) ->> 'set_option' as set_option
  from pg_auth_members am join pg_roles m on m.oid = am.member
 where am.roleid = (select oid from pg_roles where rolname = 'ipo_api');

-- P2 every relation ipo_api can touch anywhere it has schema USAGE (expect only ipo_public) ----
select c.oid::regclass as relation, c.relkind
  from pg_class c join pg_namespace n on n.oid = c.relnamespace
 where n.nspname not in ('pg_catalog', 'information_schema')
   and has_schema_privilege('ipo_api', n.oid, 'USAGE')
   and c.relkind in ('r', 'p', 'v', 'm', 'f', 'S')
   and (has_table_privilege('ipo_api', c.oid, 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
        or (c.relkind <> 'S' and has_any_column_privilege('ipo_api', c.oid, 'SELECT,INSERT,UPDATE,REFERENCES')))
 order by 1;

-- P3 SECURITY DEFINER functions ipo_api can execute anywhere it has schema USAGE (expect 0) ---
select p.oid::regprocedure as function, pg_get_userbyid(p.proowner) as runs_as
  from pg_proc p join pg_namespace n on n.oid = p.pronamespace
 where p.prosecdef and n.nspname not in ('pg_catalog', 'information_schema')
   and has_schema_privilege('ipo_api', n.oid, 'USAGE')
   and has_function_privilege('ipo_api', p.oid, 'EXECUTE');

-- R0 before rolling back 20261204000000: only 'a' rows on ipo_public / schema public ----------
select d.classid::regclass as catalog,
       case d.classid when 'pg_class'::regclass then d.objid::regclass::text
                      when 'pg_namespace'::regclass then d.objid::regnamespace::text
                      else d.objid::text end as object,
       d.deptype,
       (select datname from pg_database where oid = d.dbid) as database
  from pg_shdepend d
 where d.refobjid = (select oid from pg_roles where rolname = 'ipo_api');

-- F1 function policy audit: functions in public and who can execute them ----------------------
-- Expected: every SECURITY DEFINER function has public_exec = false and anon/authenticated
-- false unless deliberately granted; see docs/database.md, function policy.
select p.oid::regprocedure as function, p.prosecdef as security_definer,
       pg_get_userbyid(p.proowner) as owner,
       has_function_privilege('public', p.oid, 'EXECUTE') as public_exec,
       has_function_privilege('anon', p.oid, 'EXECUTE') as anon_exec,
       has_function_privilege('authenticated', p.oid, 'EXECUTE') as authenticated_exec,
       p.proconfig as settings
  from pg_proc p
 where p.pronamespace = 'public'::regnamespace
 order by 1;

-- M1 flagged backlog summary (alert when flagged_live > 0 or oldest_age > 24h) -----------------
select count(*) filter (where needs_review)                                     as flagged_total,
       count(*) filter (where needs_review and status in ('upcoming', 'open')) as flagged_live,
       max(now() - (review_history -> -1 ->> 'at')::timestamptz) filter (where needs_review) as oldest_age
  from public.ipos;

-- M2 review queue, live issues first -----------------------------------------------------------
select i.id, i.symbol, i.board, i.status, i.open_date, i.close_date,
       i.review_history -> -1 ->> 'event' as last_event,
       i.review_history -> -1 ->> 'note'  as last_note,
       (i.review_history -> -1 ->> 'at')::timestamptz as last_event_at,
       (select jsonb_agg(jsonb_build_object('source', s.source, 'symbol', s.source_symbol,
                                            'match', s.match_method, 'note', s.review_note))
          from public.ipo_sources s where s.ipo_id = i.id) as sources
  from public.ipos i
 where i.needs_review
 order by (i.status in ('upcoming', 'open')) desc, i.open_date;

-- DRIFT after 20261204000100: completes silently when hardened, raises otherwise -------------
do $$
declare
    found text;
begin
    if not (select reloptions @> array['security_invoker=false', 'security_barrier=true']
              from pg_catalog.pg_class where oid = 'public.ipo_public'::regclass) then
        raise exception 'ipo_public options not applied';
    end if;
    if position('needs_review' in pg_catalog.pg_get_viewdef('public.ipo_public'::regclass)) = 0 then
        raise exception 'ipo_public lost its needs_review filter';
    end if;
    if has_table_privilege('public', 'public.ipo_public', 'SELECT')
       or has_table_privilege('anon', 'public.ipo_public', 'SELECT')
       or has_table_privilege('authenticated', 'public.ipo_public', 'SELECT') then
        raise exception 'PUBLIC/anon/authenticated can still read ipo_public';
    end if;
    if not has_table_privilege('ipo_api', 'public.ipo_public', 'SELECT') then
        raise exception 'ipo_api lost SELECT on ipo_public';
    end if;
    select string_agg(format('%s:%s', coalesce(r.rolname, 'PUBLIC'), a.privilege_type), ', ') into found
      from pg_catalog.pg_class c
      cross join lateral aclexplode(c.relacl) a
      left join pg_catalog.pg_roles r on r.oid = a.grantee
     where c.oid = 'public.ipo_public'::regclass
       and a.grantee <> c.relowner
       and (a.privilege_type <> 'SELECT' or coalesce(r.rolname, 'PUBLIC') not in ('ipo_api', 'ipo_app', 'service_role'));  -- ipo_app: 20261209000100
    if found is not null then
        raise exception 'unexpected privileges on ipo_public: %', found;
    end if;
end $$;

-- V13 applications (20261209000000 / 20261209000100): kaun kya kar sakta hai --------------------
-- Ummeed: public/anon/authenticated/ipo_api sab false; ipo_app: select/insert/update true,
-- delete false, events_update false, ipos false; RLS true; policies sirf ipo_app ki.
select r.role,
       has_table_privilege(r.role, 'public.applications', 'SELECT')                       as app_select,
       has_table_privilege(r.role, 'public.applications', 'INSERT')                       as app_insert,
       has_table_privilege(r.role, 'public.applications', 'UPDATE')                       as app_update,
       has_table_privilege(r.role, 'public.applications', 'DELETE,TRUNCATE')              as app_delete,
       has_table_privilege(r.role, 'public.application_events', 'UPDATE,DELETE,TRUNCATE') as events_update,
       has_table_privilege(r.role, 'public.ipos', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') as ipos_any
  from (values ('public'), ('anon'), ('authenticated'), ('ipo_api'), ('ipo_app')) as r(role)
 where r.role = 'public' or exists (select 1 from pg_roles where rolname = r.role);
select c.relname, c.relrowsecurity as rls, c.relforcerowsecurity as force_rls,
       (select string_agg(format('%s:%s:%s', p.polname, p.polcmd,
               (select string_agg(coalesce(pr.rolname, 'PUBLIC'), '+') from unnest(p.polroles) u(o)
                  left join pg_roles pr on pr.oid = u.o)), ', ' order by p.polname)
          from pg_policy p where p.polrelid = c.oid) as policies
  from pg_class c
 where c.oid in (select to_regclass(n) from unnest(array['public.applications', 'public.application_bids',
                 'public.application_events', 'public.eipo_job_state']) n where to_regclass(n) is not null);

-- V14 registrars (20261210000000) ---------------------------------------------------------------
-- Ummeed: public/anon/authenticated/ipo_api/ipo_app sab false; RLS true; ipo_public ka aakhri
-- column registrar_name. unmapped = ipo_public me dikhne wale codes jinki mapping nahi (jodo).
select r.role,
       has_table_privilege(r.role, 'public.registrars', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') as registrars_any
  from (values ('public'), ('anon'), ('authenticated'), ('ipo_api'), ('ipo_app')) as r(role)
 where to_regclass('public.registrars') is not null
   and (r.role = 'public' or exists (select 1 from pg_roles where rolname = r.role));
select (select relrowsecurity from pg_class where oid = to_regclass('public.registrars')) as registrars_rls,
       (select attname from pg_attribute where attrelid = 'public.ipo_public'::regclass and attnum > 0
          and not attisdropped order by attnum desc limit 1) as ipo_public_last_column;
select upper(btrim(registrar)) as unmapped_code, count(*) as ipos
  from public.ipos i
 where to_regclass('public.registrars') is not null and not needs_review
   and nullif(btrim(registrar), '') is not null
   and upper(btrim(registrar)) not in (select code from public.registrars)
 group by 1 order by 1;

-- V15 nse_holidays + anumaanit tareekhein (20261210000100) ------------------------------------
-- Ummeed: sab roles false (ipo_app: 20261213000000 ke baad true, sirf SELECT; V18); last_fetched aaj/kal (IST); ipo_holidays > 0. without_estimate = band
-- hue IPOs jinka anumaan nahi (chhuttiyan khaali hon to sab).
select r.role,
       has_table_privilege(r.role, 'public.nse_holidays', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') as holidays_any
  from (values ('public'), ('anon'), ('authenticated'), ('ipo_api'), ('ipo_app')) as r(role)
 where to_regclass('public.nse_holidays') is not null
   and (r.role = 'public' or exists (select 1 from pg_roles where rolname = r.role));
select (select max(fetched_at) at time zone 'Asia/Kolkata' from public.nse_holidays) as last_fetched_ist,
       (select count(*) from public.nse_holidays where 'IPO' = any(segments)) as ipo_holidays,
       (select count(*) from public.ipos where close_date >= current_date - 20 and est_listing_date is null) as without_estimate
 where to_regclass('public.nse_holidays') is not null;

-- V16 Custom Access Token hook (20261211000000) -------------------------------------------------
-- Ummeed: supabase_auth_admin true, baaki sab false. Dashboard me hook on hai ya nahi, ye SQL se
-- nahi dikhta: Authentication > Hooks me dekho. confirmed_users = jinko email_verified true milega.
select r.role,
       has_function_privilege(r.role, 'public.access_token_email_verified(jsonb)', 'EXECUTE') as can_execute
  from (values ('supabase_auth_admin'), ('public'), ('anon'), ('authenticated'), ('ipo_api'), ('ipo_app')) as r(role)
 where to_regprocedure('public.access_token_email_verified(jsonb)') is not null
   and (r.role = 'public' or exists (select 1 from pg_roles where rolname = r.role));
select count(*) filter (where email_confirmed_at is not null) as confirmed_users, count(*) as users
  from auth.users
 where to_regprocedure('public.access_token_email_verified(jsonb)') is not null;

-- V17 admin ipo_settings + admin_audit_log (20261212000000) -------------------------------------
-- Ummeed: public/anon/authenticated/ipo_api sab false; ipo_app: settings_write true, audit_insert
-- true, audit_change false; service_role audit_change false; dono RLS true; har table ke 2 triggers.
select r.role,
       has_table_privilege(r.role, 'public.ipo_settings', 'SELECT')                    as settings_select,
       has_table_privilege(r.role, 'public.ipo_settings', 'INSERT,UPDATE')             as settings_write,
       has_table_privilege(r.role, 'public.admin_audit_log', 'INSERT')                 as audit_insert,
       has_table_privilege(r.role, 'public.admin_audit_log', 'UPDATE,DELETE,TRUNCATE') as audit_change
  from (values ('public'), ('anon'), ('authenticated'), ('ipo_api'), ('ipo_app'), ('service_role')) as r(role)
 where to_regclass('public.ipo_settings') is not null
   and (r.role = 'public' or exists (select 1 from pg_roles where rolname = r.role));
select c.relname, c.relrowsecurity as rls,
       (select count(*) from pg_trigger t where t.tgrelid = c.oid and not t.tgisinternal) as triggers
  from pg_class c
 where c.oid in (select to_regclass(n) from unnest(array['public.ipo_settings', 'public.admin_audit_log']) n
                 where to_regclass(n) is not null);

-- V18 pre-apply queue (20261213000000) ------------------------------------------------------------
-- Ummeed: ipo_app holidays_select true, holidays_write false; baaki sab false. status check me
-- queued/submitting. queued = abhi queue me kitni (asli), stuck_submitting = 5 min se purani (0 ho).
select r.role,
       has_table_privilege(r.role, 'public.nse_holidays', 'SELECT')                           as holidays_select,
       has_table_privilege(r.role, 'public.nse_holidays', 'INSERT,UPDATE,DELETE,TRUNCATE')    as holidays_write
  from (values ('public'), ('anon'), ('authenticated'), ('ipo_api'), ('ipo_app')) as r(role)
 where r.role = 'public' or exists (select 1 from pg_roles where rolname = r.role);
select pg_get_constraintdef(oid) as status_check from pg_constraint
 where conrelid = 'public.applications'::regclass and conname = 'applications_status_check';
select count(*) filter (where status = 'queued' and not dry_run) as queued,
       count(*) filter (where status = 'submitting' and sent_at < now() - interval '5 minutes') as stuck_submitting
  from public.applications
 where exists (select 1 from information_schema.columns
                where table_name = 'applications' and column_name = 'queued_for');
