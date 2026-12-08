-- Rollback for supabase/migrations/20261204000100_harden_ipo_public.sql. Run by hand.
-- Restores the view and grants exactly as in 20261202000000. ipo_api keeps SELECT if it exists.
-- Writes no table data. Roll back B before A.
begin;

create or replace view public.ipo_public
with (security_invoker = false, security_barrier = false) as
select
    id,
    company_name,
    symbol,
    isin,
    board,
    issue_type,
    status,
    price_min,
    price_max,
    issue_price,
    face_value,
    lot_size,
    issue_size_shares,
    fresh_issue_shares,
    ofs_shares,
    fresh_issue_amount,
    ofs_amount,
    pricing_method,
    open_date,
    close_date,
    allotment_date,
    listing_date,
    registrar,
    lead_managers,
    rhp_url,
    updated_at
from public.ipos;

grant select on public.ipo_public to anon, authenticated;

do $$
declare
    expected text[] := array['id', 'company_name', 'symbol', 'isin', 'board', 'issue_type', 'status',
        'price_min', 'price_max', 'issue_price', 'face_value', 'lot_size', 'issue_size_shares',
        'fresh_issue_shares', 'ofs_shares', 'fresh_issue_amount', 'ofs_amount', 'pricing_method',
        'open_date', 'close_date', 'allotment_date', 'listing_date', 'registrar', 'lead_managers',
        'rhp_url', 'updated_at'];
    actual text[];
    mismatched text;
begin
    select array_agg(attname::text order by attnum) into actual
      from pg_catalog.pg_attribute
     where attrelid = 'public.ipo_public'::regclass and attnum > 0 and not attisdropped;
    if actual is distinct from expected then
        raise exception 'ipo_public column contract changed: %', actual;
    end if;
    select string_agg(v.attname, ', ') into mismatched
      from pg_catalog.pg_attribute v
      join pg_catalog.pg_attribute t on t.attrelid = 'public.ipos'::regclass and t.attname = v.attname
     where v.attrelid = 'public.ipo_public'::regclass and v.attnum > 0
       and format_type(v.atttypid, v.atttypmod) <> format_type(t.atttypid, t.atttypmod);
    if mismatched is not null then
        raise exception 'ipo_public column types differ from ipos: %', mismatched;
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
