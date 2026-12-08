package ipsync

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Migration file ki static jaanch (DB ke bina). Asli jaanch migration ke andar ke DO blocks karte hain.
func TestSubscriptionMigrationText(t *testing.T) {
	b, err := os.ReadFile("../../../supabase/migrations/20261208000000_create_ipo_subscriptions.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.ToLower(regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(string(b), ""))
	for _, want := range []string{
		"alter table public.ipo_subscription_snapshots enable row level security",
		"revoke all on public.ipo_subscription_snapshots from public, anon, authenticated",
		"revoke all on sequence public.ipo_subscription_snapshots_id_seq from public, anon, authenticated",
		"grant all on public.ipo_subscription_snapshots to service_role",
		"with (security_invoker = false, security_barrier = true)",
		"where s.ipo_id in (select p.id from public.ipo_public p)",
		"revoke all on public.ipo_subscription_latest from public, anon, authenticated, service_role",
		"grant select on public.ipo_subscription_latest to ipo_api, service_role",
		"unique (ipo_id, captured_at, category, sub_category)",
		"to_regclass('supabase_migrations.schema_migrations')",
		"on conflict do nothing",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration me nahi: %s", want)
		}
	}
	for _, bad := range []string{"create policy", "to anon", "to authenticated", "force row level security", "ipo_api;"} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %s", bad)
		}
	}
	// ipo_api ko table par koi grant nahi
	if regexp.MustCompile(`grant [^;]*on public\.ipo_subscription_snapshots to [^;]*ipo_api`).MatchString(sql) {
		t.Fatal("ipo_api ko table par grant")
	}
	if _, err := os.Stat("../../../supabase/scripts/rollback_20261208000000_create_ipo_subscriptions.sql"); err != nil {
		t.Fatal("rollback script nahi")
	}
}

func sqlText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ToLower(regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(string(b), ""))
	return regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
}

// 26 purane columns usi kram me; naya sirf aakhir me.
const contract26 = "id, company_name, symbol, isin, board, issue_type, status, price_min, price_max, issue_price, " +
	"face_value, lot_size, issue_size_shares, fresh_issue_shares, ofs_shares, fresh_issue_amount, ofs_amount, " +
	"pricing_method, open_date, close_date, allotment_date, listing_date, registrar, lead_managers, rhp_url, updated_at"

func TestMinBidQuantityMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261208000100_add_min_bid_quantity.sql")
	for _, want := range []string{
		"alter table public.ipos add column min_bid_quantity integer check (min_bid_quantity > 0);",
		"create or replace view public.ipo_public with (security_invoker = false, security_barrier = true) as select " +
			contract26 + ", min_bid_quantity from public.ipos where not needs_review;",
		"'rhp_url', 'updated_at', 'min_bid_quantity'];",
		"raise exception 'ipo_api lost select on ipo_public'",
		"raise exception 'ipo_api can touch public.ipos'",
		"values ('20261208000100', 'add_min_bid_quantity') on conflict do nothing",
		"apply 20261204000100_harden_ipo_public.sql first",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration me nahi: %s", want)
		}
	}
	// Sirf column + view: koi grant, data likhna ya drop nahi (grants view par bache rehte hain).
	for _, bad := range []string{"grant ", "revoke ", "update public.", "delete from", "drop ", "integer not null", "set not null", "default "} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}
}

func TestMinBidQuantityRollbackText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/scripts/rollback_20261208000100_add_min_bid_quantity.sql")
	order := []string{
		"drop view public.ipo_subscription_latest;",
		"drop view public.ipo_public;",
		"create view public.ipo_public with (security_invoker = false, security_barrier = true) as select " +
			contract26 + " from public.ipos where not needs_review;",
		"revoke all on public.ipo_public from public, anon, authenticated, service_role;",
		"grant select on public.ipo_public to ipo_api, service_role;",
		"create view public.ipo_subscription_latest with (security_invoker = false, security_barrier = true)",
		"where s.ipo_id in (select p.id from public.ipo_public p)",
		"revoke all on public.ipo_subscription_latest from public, anon, authenticated, service_role;",
		"grant select on public.ipo_subscription_latest to ipo_api, service_role;",
		"alter table public.ipos drop column min_bid_quantity;",
		"delete from supabase_migrations.schema_migrations where version = '20261208000100';",
		"commit;",
	}
	at := 0
	for _, want := range order {
		i := strings.Index(sql[at:], want)
		if i < 0 {
			t.Fatalf("rollback me (is kram me) nahi: %s", want)
		}
		at += i + len(want)
	}
	if strings.Contains(sql, "cascade") || strings.Contains(sql, "drop table") {
		t.Fatal("rollback cascade/drop table na kare")
	}
}

// contract27: 20261208000100 ke baad ka ipo_public (i. prefix ke bina).
const contract27 = contract26 + ", min_bid_quantity"

func prefixed(cols string) string {
	parts := strings.Split(cols, ", ")
	for i, p := range parts {
		parts[i] = "i." + p
	}
	return strings.Join(parts, ", ")
}

func TestRegistrarsMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261210000000_create_registrars.sql")
	for _, want := range []string{
		"create table public.registrars (",
		"alter table public.registrars enable row level security;",
		"revoke all on public.registrars from public, anon, authenticated;",
		"revoke all on public.registrars from ipo_api;",
		"grant all on public.registrars to service_role;",
		"('karvy', 'kfin technologies')",
		"('link', 'mufg intime india (link intime)')",
		"create or replace view public.ipo_public with (security_invoker = false, security_barrier = true) as select " +
			prefixed(contract27) + ", coalesce(r.full_name, i.registrar) as registrar_name from public.ipos i " +
			"left join public.registrars r on r.code = upper(btrim(i.registrar)) where not i.needs_review;",
		"'min_bid_quantity', 'registrar_name'];",
		"raise exception 'ipo_api lost select on ipo_public'",
		"values ('20261210000000', 'create_registrars') on conflict do nothing",
		"apply 20261208000100_add_min_bid_quantity.sql first",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration me nahi: %s", want)
		}
	}
	// ipo_api/ipo_app ko registrars par kabhi grant nahi; view grants chhue nahi jaate.
	for _, bad := range []string{"grant select on public.registrars", "to ipo_api", "to ipo_app", "on public.ipo_public to", "drop "} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}
	// Anumaan wale codes comment me pakke nahi likhe gaye.
	raw, _ := os.ReadFile("../../../supabase/migrations/20261210000000_create_registrars.sql")
	for _, code := range []string{"'MSPL'", "'SKYLINE'", "'CAMEO'", "'PURVA'"} {
		if !regexp.MustCompile(code + `[^\n]*-- ANUMAAN`).Match(raw) {
			t.Fatalf("%s ke saath ANUMAAN comment nahi", code)
		}
	}
}

func TestRegistrarsRollbackText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/scripts/rollback_20261210000000_create_registrars.sql")
	order := []string{
		"20261210000100 lagi hai",
		"drop view public.ipo_subscription_latest;",
		"drop view public.ipo_public;",
		"create view public.ipo_public with (security_invoker = false, security_barrier = true) as select " +
			contract27 + " from public.ipos where not needs_review;",
		"revoke all on public.ipo_public from public, anon, authenticated, service_role;",
		"grant select on public.ipo_public to ipo_api, service_role;",
		"grant select on public.ipo_public to ipo_app",
		"create view public.ipo_subscription_latest",
		"grant select on public.ipo_subscription_latest to ipo_api, service_role;",
		"drop table public.registrars;",
		"delete from supabase_migrations.schema_migrations where version = '20261210000000';",
		"commit;",
	}
	at := 0
	for _, want := range order {
		i := strings.Index(sql[at:], want)
		if i < 0 {
			t.Fatalf("rollback me (is kram me) nahi: %s", want)
		}
		at += i + len(want)
	}
	if strings.Contains(sql, "cascade") {
		t.Fatal("rollback cascade na kare")
	}
}

func TestHolidaysMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261210000100_nse_holidays_expected_dates.sql")
	for _, want := range []string{
		"create table public.nse_holidays (",
		"alter table public.nse_holidays enable row level security;",
		"revoke all on public.nse_holidays from public, anon, authenticated;",
		"revoke all on public.nse_holidays from ipo_api;",
		"grant all on public.nse_holidays to service_role;",
		"alter table public.ipos add column est_allotment_date date, add column est_listing_date date;",
		"create or replace view public.ipo_public with (security_invoker = false, security_barrier = true) as select " +
			prefixed(contract27) + ", coalesce(r.full_name, i.registrar) as registrar_name, " +
			"coalesce(i.allotment_date, i.est_allotment_date) as expected_allotment_date, " +
			"coalesce(i.listing_date, i.est_listing_date) as expected_listing_date from public.ipos i " +
			"left join public.registrars r on r.code = upper(btrim(i.registrar)) where not i.needs_review;",
		"'registrar_name', 'expected_allotment_date', 'expected_listing_date'];",
		"raise exception 'ipo_api can touch public.ipos'",
		"values ('20261210000100', 'nse_holidays_expected_dates') on conflict do nothing",
		"apply 20261210000000_create_registrars.sql first",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration me nahi: %s", want)
		}
	}
	for _, bad := range []string{"grant select on public.nse_holidays", "to ipo_api", "to ipo_app", "on public.ipo_public to", "drop ", "update public."} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}
}

func TestHolidaysRollbackText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/scripts/rollback_20261210000100_nse_holidays_expected_dates.sql")
	order := []string{
		"drop view public.ipo_subscription_latest;",
		"drop view public.ipo_public;",
		"create view public.ipo_public with (security_invoker = false, security_barrier = true) as select " +
			prefixed(contract27) + ", coalesce(r.full_name, i.registrar) as registrar_name from public.ipos i " +
			"left join public.registrars r on r.code = upper(btrim(i.registrar)) where not i.needs_review;",
		"grant select on public.ipo_public to ipo_api, service_role;",
		"grant select on public.ipo_public to ipo_app",
		"grant select on public.ipo_subscription_latest to ipo_api, service_role;",
		"alter table public.ipos drop column est_allotment_date, drop column est_listing_date;",
		"drop table public.nse_holidays;",
		"'min_bid_quantity', 'registrar_name'];",
		"delete from supabase_migrations.schema_migrations where version = '20261210000100';",
		"commit;",
	}
	at := 0
	for _, want := range order {
		i := strings.Index(sql[at:], want)
		if i < 0 {
			t.Fatalf("rollback me (is kram me) nahi: %s", want)
		}
		at += i + len(want)
	}
	if strings.Contains(sql, "cascade") || strings.Contains(sql, "drop table public.registrars") {
		t.Fatal("rollback cascade / registrars drop na kare")
	}
}

func TestAccessTokenHookMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261211000000_access_token_email_verified.sql")
	for _, want := range []string{
		"create function public.access_token_email_verified(event jsonb) returns jsonb language plpgsql stable security invoker set search_path = ''",
		"select u.email_confirmed_at is not null into confirmed from auth.users u where u.id = (event ->> 'user_id')::uuid;",
		"jsonb_set(claims, '{email_verified}', to_jsonb(coalesce(confirmed, false)))",
		"return jsonb_set(event, '{claims}', claims);",
		"revoke all on function public.access_token_email_verified(jsonb) from public, anon, authenticated;",
		"grant execute on function public.access_token_email_verified(jsonb) to supabase_auth_admin;",
		"raise exception '% can execute public.access_token_email_verified', r;",
		"values ('20261211000000', 'access_token_email_verified') on conflict do nothing",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration me nahi: %s", want)
		}
	}
	for _, bad := range []string{"security definer", "create or replace", "user_metadata", "to authenticated", "to anon", "drop "} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %s", bad)
		}
	}
	rb := sqlText(t, "../../../supabase/scripts/rollback_20261211000000_access_token_email_verified.sql")
	for _, want := range []string{
		"current_setting('ipo_kasauti.hook_disabled', true)",
		"drop function public.access_token_email_verified(jsonb);",
		"delete from supabase_migrations.schema_migrations where version = '20261211000000';",
	} {
		if !strings.Contains(rb, want) {
			t.Fatalf("rollback me nahi: %s", want)
		}
	}
}
