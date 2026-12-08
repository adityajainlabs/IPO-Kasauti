-- IPO Kasauti: production canary (nse:SWARA:2026-12-02) ki rows hatana.
-- Sirf tab chalao jab canary ki jaanch fail ho. Poora ek transaction: koi bhi jaanch fail ho to
-- kuch nahi hat-ta. Ye script canary ke alawa kisi row ko nahi chhoo sakti.
begin;

lock table public.ipo_sources, public.ipos in share row exclusive mode;

do $$
declare
    canary_id   constant uuid := '3e9abe5f-1b45-5317-a8c8-63705adafb45';
    removed     integer;
begin
    -- 1. tables me canary ke alawa kuch nahi hona chahiye
    if (select count(*) from public.ipos) <> 1 or (select count(*) from public.ipo_sources) > 1 then
        raise exception 'ruk jao: tables me canary ke alawa bhi rows hain (ipos=%, ipo_sources=%)',
            (select count(*) from public.ipos), (select count(*) from public.ipo_sources);
    end if;
    -- 2. jo ek row hai woh wahi canary honi chahiye
    if not exists (select 1 from public.ipos
                   where id = canary_id and symbol = 'SWARA' and open_date = date '2026-12-02'
                     and primary_source = 'nse') then
        raise exception 'ruk jao: ipos me jo row hai woh canary nahi hai';
    end if;

    -- 3. pehle source record (foreign key), phir canonical IPO; dono poori key se
    delete from public.ipo_sources
     where source = 'nse' and source_symbol = 'SWARA' and open_date = date '2026-12-02'
       and ipo_id = canary_id;
    get diagnostics removed = row_count;
    if removed > 1 then
        raise exception 'ruk jao: ipo_sources se % rows hat rahi thi (0 ya 1 honi chahiye)', removed;
    end if;

    delete from public.ipos where id = canary_id and symbol = 'SWARA';
    get diagnostics removed = row_count;
    if removed <> 1 then
        raise exception 'ruk jao: ipos se % rows hati (theek 1 honi chahiye)', removed;
    end if;

    -- 4. ant me dono tables khaali honi chahiye, warna sab wapas
    if (select count(*) from public.ipos) <> 0 or (select count(*) from public.ipo_sources) <> 0 then
        raise exception 'ruk jao: safai ke baad bhi rows bachi hain (ipos=%, ipo_sources=%)',
            (select count(*) from public.ipos), (select count(*) from public.ipo_sources);
    end if;
end $$;

select (select count(*) from public.ipos) as ipos_left,
       (select count(*) from public.ipo_sources) as sources_left;

commit;
