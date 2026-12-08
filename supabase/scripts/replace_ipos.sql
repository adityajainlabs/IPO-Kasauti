-- !!! OBSOLETE: DO NOT RUN. Kept only as a historical record of how production was first moved
-- !!! to the canonical schema (2026-12-02).
-- !!! The copy of 20261202000000_create_ipos.sql embedded below predates
-- !!! 20261204000000 / 20261204000100 and does not include their role or view hardening.
-- !!! On today's database its own guard aborts ("public.ipos khaali nahi hai"), but do not rely
-- !!! on that. See docs/database.md, "Migration history and the re-run hazard".
--
-- IPO Kasauti: purani khaali `ipos` table hata kar canonical schema lagana.
-- Poora ek transaction: kahin bhi error aaye to sab wapas, purani table jaisi thi waisi.
begin;

lock table public.ipos in access exclusive mode;

do $$
begin
    if (select count(*) from public.ipos) > 0 then
        raise exception 'ruk jao: public.ipos khaali nahi hai';
    end if;
    if exists (select 1 from information_schema.columns
               where table_schema = 'public' and table_name = 'ipos' and column_name = 'id') then
        raise exception 'ruk jao: public.ipos pehle se nayi schema par hai';
    end if;
end $$;

-- CASCADE jaan-boojh kar NAHI: koi view / foreign key is par tika ho to Postgres yahin mana kar dega.
drop table public.ipos;

-- ===== yahan se: supabase/migrations/20261202000000_create_ipos.sql, bina badlaav =====
-- IPO Kasauti: pehli migration.
--
-- ipos         ek issue ki ek canonical row. Andar ki table: app ko seedhe nahi dikhti.
-- ipo_sources  har exchange (nse/bse) ka apna record, ipo_id se juda. App ko nahi dikhta.
-- ipo_public   view: ipos ke sirf woh columns jo app ko chahiye. App sirf yahi padhta hai.
--
-- status: upcoming -> open -> closed (allotment/listing baaki) -> listed.
--         archived = band hue 30+ din ho gaye aur listing date nahi mili.
--
-- Ye file dobara chalane par surakshit hai: koi data delete nahi karti.
-- Postgres 15+ chahiye (view ka security_invoker option, create or replace trigger).

-- 1. Canonical IPO ---------------------------------------------------------
create table if not exists public.ipos (
    -- scraper source key se UUIDv5 banata hai; default sirf haath se insert ke liye
    id                  uuid primary key default gen_random_uuid(),

    company_name        text not null,
    name_key            text not null,          -- normalised naam, matching ke liye. Unique NAHI.
    symbol              text not null,          -- dikhane ke liye. Unique NAHI.
    isin                text,                   -- Unique NAHI: IPO aur FPO ka ISIN ek hota hai
    board               text not null check (board in ('mainboard', 'sme')),
    issue_type          text not null default 'unknown'
                            check (issue_type in ('ipo', 'fpo', 'unknown')),
    status              text not null
                            check (status in ('upcoming', 'open', 'closed', 'listed', 'archived')),
    primary_source      text not null check (primary_source in ('nse', 'bse')),

    price_min           numeric,
    price_max           numeric,
    issue_price         numeric,                -- final price, allotment ke baad
    face_value          numeric,
    lot_size            integer,
    issue_size_shares   bigint,
    fresh_issue_shares  bigint,
    ofs_shares          bigint,
    fresh_issue_amount  numeric,                -- rupaye me; NSE kabhi shares deta hai, kabhi amount
    ofs_amount          numeric,
    pricing_method      text,                   -- 'Book Building' / 'Fixed Price'

    open_date           date not null,
    close_date          date,
    allotment_date      date,
    listing_date        date,

    registrar           text,
    lead_managers       text,
    rhp_url             text,

    -- har field kis exchange se aaya: {"lot_size": "nse", "status": "derived", ...}
    field_sources       jsonb not null default '{}'::jsonb,
    -- resolver ko match pakka nahi laga: insaan dekhe. Sync ise kabhi false nahi karti.
    needs_review        boolean not null default false,
    -- review ki poori kahani, sirf aage judti hai:
    -- [{"at": ..., "event": "flagged" | "reevaluated" | "orphan_blocked_match" | "cleared",
    --   "note": "wajah; candidates=...", "source": ..., "source_symbol": ..., "open_date": ...}]
    -- ipos pehle likhi jaati hai, isliye adhuri write ke baad bhi wajah yahan bachi rehti hai.
    review_history      jsonb not null default '[]'::jsonb
                            check (jsonb_typeof(review_history) = 'array'),

    created_at          timestamptz not null default now(),
    updated_at          timestamptz not null default now()
);

-- table is file ki purani version se bani ho to naya column jod do
alter table public.ipos
    add column if not exists review_history jsonb not null default '[]'::jsonb
        check (jsonb_typeof(review_history) = 'array');

create index if not exists ipos_status_idx        on public.ipos (status);
create index if not exists ipos_open_date_idx     on public.ipos (open_date desc);
create index if not exists ipos_symbol_idx        on public.ipos (symbol);
create index if not exists ipos_name_open_idx     on public.ipos (name_key, open_date);
create index if not exists ipos_isin_idx          on public.ipos (isin) where isin is not null;
create index if not exists ipos_needs_review_idx  on public.ipos (needs_review) where needs_review;

-- 2. Exchange ka apna record ----------------------------------------------
create table if not exists public.ipo_sources (
    id              uuid primary key default gen_random_uuid(),
    ipo_id          uuid not null references public.ipos (id) on delete restrict,

    source          text not null check (source in ('nse', 'bse')),
    source_symbol   text not null,              -- NSE symbol / BSE scrip id
    open_date       date not null,
    bse_scrip_code  text,
    source_isin     text,
    source_name     text not null,              -- us exchange par likha company naam

    match_method    text not null default 'created'
                        check (match_method in ('created', 'isin', 'name_date', 'ambiguous', 'manual')),
    review_note     text,                       -- sabse taaza wajah aur ummeedvaar ids (itihaas: ipos.review_history)

    parsed          jsonb not null default '{}'::jsonb,   -- is exchange ne jo fields diye
    payload         jsonb,                                -- list ki raw row(s)
    detail_payload  jsonb,                                -- detail page ke raw fields

    first_seen_at   timestamptz not null default now(),
    last_seen_at    timestamptz not null default now(),

    -- ek exchange ka ek record sirf ek baar
    constraint ipo_sources_key_unique unique (source, source_symbol, open_date)
    -- (ipo_id, source) par unique jaan-boojh kar NAHI hai: ek exchange ke kai records
    -- (tranches, badli hui tareekh) ek hi issue ke ho sakte hain.
);

create index if not exists ipo_sources_ipo_id_idx on public.ipo_sources (ipo_id, source);

-- 3. Review ki hifazat ------------------------------------------------------
-- needs_review chupchaap nahi hat-ta: jo bhi hataye (dashboard, SQL, koi bug), history me
-- 'cleared' entry ban jaati hai. review_history me sirf aage joda ja sakta hai: purani
-- entries na hat sakti hain, na badal sakti hain, na unka kram. Purani read par tiki write
-- (do sync ek saath) isiliye history ko kaat nahi sakti: woh write fail hoti hai.
create or replace function public.ipos_guard_review()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
    kept integer := jsonb_array_length(old.review_history);
begin
    if jsonb_typeof(new.review_history) = 'array' and (
        jsonb_array_length(new.review_history) < kept
        or exists (
            select 1 from generate_series(0, kept - 1) as i
            where new.review_history -> i is distinct from old.review_history -> i
        )
    ) then
        raise exception 'ipos.review_history sirf aage jud sakti hai (ipo %)', old.id;
    end if;
    if old.needs_review and not new.needs_review then
        new.review_history := new.review_history || jsonb_build_array(jsonb_build_object(
            'at', now(), 'event', 'cleared', 'by', current_user::text));
    end if;
    return new;
end;
$$;

revoke all on function public.ipos_guard_review() from public, anon, authenticated;

create or replace trigger ipos_guard_review
    before update on public.ipos
    for each row execute function public.ipos_guard_review();

-- 4. App ke liye view --------------------------------------------------------
-- Sirf woh columns jo app dikhata hai. name_key, field_sources, needs_review, review_history,
-- primary_source aur created_at andar ke hain aur yahan jaan-boojh kar NAHI hain.
-- Naya column app ko dena ho to list ke AAKHIR me jodo (create or replace beech me nahi jodne deta).
--
-- security_invoker = false jaan-boojh kar: view apne owner ke haq se ipos padhta hai, isliye
-- anon/authenticated ko ipos par koi haq nahi chahiye aur woh andar ke columns tak pahunch hi
-- nahi sakte. Supabase ka linter ise "security definer view" kah kar tokega: yahan yahi iraada hai.
create or replace view public.ipo_public
with (security_invoker = false) as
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

-- 5. RLS aur haq -------------------------------------------------------------
-- Dono tables par RLS chalu aur koi policy nahi: anon/authenticated ke liye sab band.
-- (FORCE row level security mat lagana: tab view ka owner bhi kuch nahi padh paayega.)
alter table public.ipos        enable row level security;
alter table public.ipo_sources enable row level security;

-- is file ki purani version ki policy: ab app ipos seedhe nahi padhta
drop policy if exists "ipos public read" on public.ipos;

-- Supabase naye tables/views par anon aur authenticated ko apne aap saare haq de deta hai,
-- isliye pehle sab wapas lo. View par ye sabse zaroori hai: ye view likhne layak hai aur owner
-- ke haq se chalta hai, to insert/update ka haq reh jaaye to anon RLS ko paar karke ipos me likh dega.
revoke all on public.ipos        from public, anon, authenticated;
revoke all on public.ipo_sources from public, anon, authenticated;
revoke all on public.ipo_public  from public, anon, authenticated, service_role;

-- App (anon / logged-in) sirf view padh sakta hai.
grant select on public.ipo_public to anon, authenticated;

-- Likhna sirf scraper (service role), aur sirf tables me. Service role RLS ko bypass karta hai.
grant all on public.ipos, public.ipo_sources to service_role;
grant select on public.ipo_public to service_role;
-- ===== migration file khatm =====

notify pgrst, 'reload schema';

commit;
