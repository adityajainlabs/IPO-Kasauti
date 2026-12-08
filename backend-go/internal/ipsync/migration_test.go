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
