-- IPO Kasauti: IPO applications (NSE eIPO transactions/add) ki tables.
--
-- applications          ek user ki ek IPO application (UPI). Investor ki values (PAN, depository,
--                       DP id, BO id, UPI, naam) sirf investor_enc me: app-level AES-256-GCM, key
--                       APP_ENCRYPTION_KEY database me kabhi nahi. Saaf me sirf pan_last4, pan_hmac
--                       (ek PAN = ek active application) aur upi_masked.
-- application_bids      har application ki 1-3 bids, NSE ke bid reference number ke saath.
-- application_events    append-only audit (NSE request/response, callbacks), sirf masked payload.
-- eipo_job_state        cmd/allotment ka checkpoint (allotment window).
-- application_number_seq  application number ka sequence (prefix app config me).
--
-- RLS on, is migration me koi policy nahi: anon/authenticated/ipo_api ke liye sab band.
-- Writer role ipo_app aur uski policies: 20261209000100_create_ipo_app_role.sql.
--
-- Requires 20261204000000 (ipo_api) aur 20261208000100 (min_bid_quantity).
-- Re-runnable nahi: tables pehle se hon to fail. Koi maujooda data nahi badalta.
-- Rollback: supabase/scripts/rollback_20261209000000_create_applications.sql
begin;

do $$
begin
    if not exists (select 1 from pg_catalog.pg_roles where rolname = 'ipo_api') then
        raise exception 'apply 20261204000000_create_ipo_api_role.sql first';
    end if;
    if not exists (select 1 from pg_catalog.pg_attribute
                    where attrelid = 'public.ipos'::regclass and attname = 'min_bid_quantity' and not attisdropped) then
        raise exception 'apply 20261208000100_add_min_bid_quantity.sql first';
    end if;
end $$;

-- 1. applications -----------------------------------------------------------------------------
create table public.applications (
    id                    uuid primary key default gen_random_uuid(),
    user_id               uuid not null,                                  -- Supabase auth user id (sub)
    ipo_id                uuid not null references public.ipos (id),
    symbol                text not null check (symbol ~ '^[A-Z0-9&_-]{1,12}$'),
    application_number    text not null unique check (application_number ~ '^[A-Z0-9]{1,16}$'),
    category              text not null default 'IND' check (category = 'IND'),
    ca_code               text not null check (ca_code in ('RETAIL', 'INDIV', 'NIB')),
    upi_flag              text not null default 'Y' check (upi_flag = 'Y'),
    status                text not null default 'pending'
                          check (status in ('pending', 'submitted', 'failed', 'cancelled')),
    amount                numeric(14, 2) not null check (amount > 0),     -- sabse badi bid
    nse_status            text check (nse_status in ('success', 'failed')),
    nse_reason_code       integer,
    nse_reason            text check (char_length(nse_reason) <= 200),
    dp_ver_status         text check (dp_ver_status in ('P', 'S', 'F')),
    dp_ver_fail_code      text check (char_length(dp_ver_fail_code) <= 20),
    dp_ver_reason         text check (char_length(dp_ver_reason) <= 200),
    upi_payment_status    integer,
    upi_pay_reason        text check (char_length(upi_pay_reason) <= 200),
    upi_amt_blocked       numeric(14, 2) check (upi_amt_blocked >= 0),
    allotted_quantity     bigint check (allotted_quantity >= 0),
    allotment_price       numeric(12, 2) check (allotment_price >= 0),
    allotment_checked_at  timestamptz,
    nse_timestamp         text check (char_length(nse_timestamp) <= 32),  -- modify/cancel ke liye
    nse_checked_at        timestamptz,                                    -- aakhri transactions/fetch
    cancel_requested_at   timestamptz,
    idempotency_key       text not null check (idempotency_key ~ '^[A-Za-z0-9_-]{8,64}$'),
    request_hash          bytea not null check (octet_length(request_hash) = 32),
    investor_enc          bytea not null check (octet_length(investor_enc) between 29 and 4096),
    enc_key_version       smallint not null default 1 check (enc_key_version > 0),
    pan_last4             text not null check (pan_last4 ~ '^[0-9]{3}[A-Z]$'),
    pan_hmac              bytea not null check (octet_length(pan_hmac) = 32),
    upi_masked            text not null check (char_length(upi_masked) between 1 and 64),
    created_at            timestamptz not null default now(),
    updated_at            timestamptz not null default now(),
    unique (user_id, idempotency_key)
);

-- Ek user, ek IPO: ek hi chalti (pending/submitted) application. Ek PAN, ek IPO: bhi ek hi.
create unique index applications_one_active_per_user_ipo
    on public.applications (user_id, ipo_id) where status in ('pending', 'submitted');
create unique index applications_one_active_per_pan_ipo
    on public.applications (pan_hmac, ipo_id) where status in ('pending', 'submitted');
create index applications_user_created_idx on public.applications (user_id, created_at desc, id);
create index applications_pending_idx on public.applications (created_at) where status = 'pending';
create index applications_ipo_idx on public.applications (ipo_id);

-- 2. application_bids -------------------------------------------------------------------------
create table public.application_bids (
    id                    bigserial primary key,
    application_id        uuid not null references public.applications (id),
    bid_no                smallint not null check (bid_no between 1 and 3),
    activity_type         text not null default 'new' check (activity_type in ('new', 'modify', 'cancel')),
    bid_reference_number  bigint check (bid_reference_number > 0),
    quantity              bigint not null check (quantity > 0),
    at_cut_off            boolean not null,
    price                 numeric(12, 2) check (price > 0),               -- cut-off par null
    amount                numeric(14, 2) not null check (amount > 0),
    status                text check (status in ('success', 'failed')),   -- NSE ka jawab aane tak null
    reason_code           integer,
    reason                text check (char_length(reason) <= 200),
    remark                text check (char_length(remark) <= 30),
    created_at            timestamptz not null default now(),
    updated_at            timestamptz not null default now(),
    unique (application_id, bid_no),
    unique (application_id, bid_reference_number),
    check (at_cut_off or price is not null)
);

-- 3. application_events (append-only) -----------------------------------------------------------
create table public.application_events (
    id              bigserial primary key,
    application_id  uuid references public.applications (id),          -- anjaan callback par null
    kind            text not null check (kind ~ '^[a-z][a-z0-9_.]{2,39}$'),
    http_status     smallint,
    payload         jsonb not null default '{}'::jsonb check (octet_length(payload::text) <= 16384),
    created_at      timestamptz not null default now()
);

create index application_events_application_idx on public.application_events (application_id, id);

-- 4. eipo_job_state -----------------------------------------------------------------------------
create table public.eipo_job_state (
    name         text primary key check (name ~ '^[a-z][a-z0-9_]{2,39}$'),
    last_to      timestamptz,             -- pichhli kamyaab window ka "to"
    last_run_at  timestamptz,             -- pichhli window call (NSE: 15 min me ek)
    updated_at   timestamptz not null default now()
);

-- 5. Application number ---------------------------------------------------------------------------
create sequence public.application_number_seq as bigint start with 1 minvalue 1 no cycle;

-- 6. RLS + grants ---------------------------------------------------------------------------------
alter table public.applications enable row level security;
alter table public.application_bids enable row level security;
alter table public.application_events enable row level security;
alter table public.eipo_job_state enable row level security;

-- Supabase naye objects par anon/authenticated ko apne aap haq deta hai: pehle sab wapas.
revoke all on public.applications, public.application_bids, public.application_events,
    public.eipo_job_state from public, anon, authenticated, ipo_api;
revoke all on sequence public.application_number_seq, public.application_bids_id_seq,
    public.application_events_id_seq from public, anon, authenticated, ipo_api;
grant all on public.applications, public.application_bids, public.application_events,
    public.eipo_job_state to service_role;
grant usage, select on sequence public.application_number_seq, public.application_bids_id_seq,
    public.application_events_id_seq to service_role;

-- 7. Jaanch (effective haq: PUBLIC samet, column-level bhi) ---------------------------------------
do $$
declare
    r text;
    t text;
    s text;
begin
    foreach r in array array['public', 'anon', 'authenticated', 'ipo_api'] loop
        if r <> 'public' and not exists (select 1 from pg_catalog.pg_roles where rolname = r) then
            continue;
        end if;
        foreach t in array array['public.applications', 'public.application_bids',
                                 'public.application_events', 'public.eipo_job_state'] loop
            if has_table_privilege(r, t, 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
               or has_any_column_privilege(r, t, 'SELECT,INSERT,UPDATE,REFERENCES') then
                raise exception '% ko % par haq mila', r, t;
            end if;
        end loop;
        foreach s in array array['public.application_number_seq', 'public.application_bids_id_seq',
                                 'public.application_events_id_seq'] loop
            if has_sequence_privilege(r, s, 'USAGE,SELECT,UPDATE') then
                raise exception '% ko % par haq mila', r, s;
            end if;
        end loop;
    end loop;
    if exists (select 1 from pg_catalog.pg_class
                where oid in ('public.applications'::regclass, 'public.application_bids'::regclass,
                              'public.application_events'::regclass, 'public.eipo_job_state'::regclass)
                  and not relrowsecurity) then
        raise exception 'RLS on nahi hua';
    end if;
    if exists (select 1 from pg_catalog.pg_policy
                where polrelid in ('public.applications'::regclass, 'public.application_bids'::regclass,
                                   'public.application_events'::regclass, 'public.eipo_job_state'::regclass)) then
        raise exception 'is migration me koi policy nahi honi chahiye';
    end if;
end $$;

-- 8. Migration history (Supabase CLI ki table ho tabhi) -------------------------------------------
do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        insert into supabase_migrations.schema_migrations (version, name)
        values ('20261209000000', 'create_applications')
        on conflict do nothing;
    else
        raise notice 'supabase_migrations.schema_migrations nahi mili: version darj nahi kiya';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
