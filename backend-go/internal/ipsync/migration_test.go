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
