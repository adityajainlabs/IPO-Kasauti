package apply

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Migration files ki static jaanch (DB ke bina). Asli jaanch migration ke DO blocks karte hain;
// local Postgres par apply/rollback/re-apply alag se.

func sqlText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ToLower(regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(string(b), ""))
	return regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
}

const (
	migApps = "../../../supabase/migrations/20261209000000_create_applications.sql"
	migRole = "../../../supabase/migrations/20261209000100_create_ipo_app_role.sql"
	rbApps  = "../../../supabase/scripts/rollback_20261209000000_create_applications.sql"
	rbRole  = "../../../supabase/scripts/rollback_20261209000100_create_ipo_app_role.sql"
)

var tables = []string{"applications", "application_bids", "application_events", "eipo_job_state"}

func TestApplicationsMigrationText(t *testing.T) {
	sql := sqlText(t, migApps)
	want := []string{
		"ipo_id uuid not null references public.ipos (id)",
		"application_number text not null unique check (application_number ~ '^[a-z0-9]{1,16}$')",
		"status in ('pending', 'submitted', 'failed', 'cancelled')",
		"category text not null default 'ind' check (category = 'ind')",
		"upi_flag text not null default 'y' check (upi_flag = 'y')",
		"investor_enc bytea not null",
		"pan_last4 text not null check (pan_last4 ~ '^[0-9]{3}[a-z]$')",
		"pan_hmac bytea not null check (octet_length(pan_hmac) = 32)",
		"unique (user_id, idempotency_key)",
		"on public.applications (user_id, ipo_id) where status in ('pending', 'submitted')",
		"on public.applications (pan_hmac, ipo_id) where status in ('pending', 'submitted')",
		"unique (application_id, bid_reference_number)",
		"check (at_cut_off or price is not null)",
		"create sequence public.application_number_seq",
		"from public, anon, authenticated, ipo_api;",
		"values ('20261209000000', 'create_applications') on conflict do nothing",
		"raise exception 'is migration me koi policy nahi honi chahiye'",
	}
	for _, tb := range tables {
		want = append(want, "alter table public."+tb+" enable row level security;")
	}
	for _, w := range want {
		if !strings.Contains(sql, w) {
			t.Fatalf("migration me nahi: %s", w)
		}
	}
	// Saaf PAN/UPI/BO ke columns kabhi nahi; policy, force RLS, delete/drop bhi nahi.
	for _, bad := range []string{
		" pan text", " upi text", "client_ben_id", "dp_id", "client_name", "create policy",
		"force row level security", "to anon", "to authenticated", "drop ", "delete from", "update public.",
		"grant all on public.applications, public.application_bids, public.application_events, public.eipo_job_state to ipo_api",
	} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}
	if regexp.MustCompile(`grant [^;]* to [^;]*\b(ipo_api|anon|authenticated|public)\b`).MatchString(sql) {
		t.Fatal("anon/authenticated/ipo_api/public ko grant")
	}
}

func TestIPOAppRoleMigrationText(t *testing.T) {
	sql := sqlText(t, migRole)
	for _, w := range []string{
		"raise exception 'role ipo_app already exists; refusing to adopt it.",
		"create role ipo_app with login nosuperuser nocreatedb nocreaterole noinherit noreplication nobypassrls",
		"grant select on public.ipo_public to ipo_app;",
		"grant select, insert, update on public.applications, public.application_bids, public.eipo_job_state to ipo_app;",
		"grant select, insert on public.application_events to ipo_app;",
		"grant usage on sequence public.application_number_seq, public.application_bids_id_seq, public.application_events_id_seq to ipo_app;",
		"pol.polroles <> array['ipo_app'::regrole::oid]",
		"'application_events must be append-only'",
		"raise exception 'ipo_app isolation check failed: %'",
		"values ('20261209000100', 'create_ipo_app_role') on conflict do nothing",
	} {
		if !strings.Contains(sql, w) {
			t.Fatalf("migration me nahi: %s", w)
		}
	}
	// Har policy sirf ipo_app ke liye; events par update/delete/all policy nahi.
	policies := regexp.MustCompile(`create policy [^;]*;`).FindAllString(sql, -1)
	if len(policies) != 11 {
		t.Fatalf("policies %d, want 11", len(policies))
	}
	for _, p := range policies {
		if !strings.Contains(p, " to ipo_app ") {
			t.Fatalf("policy not limited to ipo_app: %s", p)
		}
		if strings.Contains(p, "application_events") && !strings.Contains(p, "for select") && !strings.Contains(p, "for insert") {
			t.Fatalf("events policy must be select/insert only: %s", p)
		}
	}
	for _, bad := range []string{
		" bypassrls", "password", "on public.ipos ", "on public.ipos,", "ipo_sources", "delete on",
		"grant all", "grant delete", "for all", "superuser connection", "in role", "grant ipo_app",
	} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}
	if regexp.MustCompile(`grant [^;]*\b(update|delete|truncate)\b[^;]* on public\.application_events`).MatchString(sql) {
		t.Fatal("events par update/delete grant")
	}
}

func TestRollbackScripts(t *testing.T) {
	role := sqlText(t, rbRole)
	at := 0
	for _, w := range []string{
		"alter role ipo_app nologin;",
		"drop policy ipo_app_select on public.applications;",
		"drop policy ipo_app_insert on public.application_events;",
		"revoke all on public.applications, public.application_bids, public.application_events, public.eipo_job_state, public.ipo_public from ipo_app;",
		"pg_terminate_backend(pid)",
		"drop role ipo_app;",
		"where version = '20261209000100';",
		"commit;",
	} {
		i := strings.Index(role[at:], w)
		if i < 0 {
			t.Fatalf("role rollback me (is kram me) nahi: %s", w)
		}
		at += i + len(w)
	}
	if strings.Count(role, "drop policy ") != 11 || strings.Contains(role, "drop owned") || strings.Contains(role, "cascade") {
		t.Fatal("role rollback: 11 policies, bina drop owned/cascade")
	}

	apps := sqlText(t, rbApps)
	at = 0
	for _, w := range []string{
		"raise exception 'pehle rollback_20261209000100_create_ipo_app_role.sql chalao'",
		"if exists (select 1 from public.applications) and coalesce(current_setting('ipo_kasauti.drop_applications', true), '') <> 'yes'",
		"drop table public.application_events;",
		"drop table public.application_bids;",
		"drop table public.applications;",
		"drop table public.eipo_job_state;",
		"drop sequence public.application_number_seq;",
		"where version = '20261209000000';",
		"commit;",
	} {
		i := strings.Index(apps[at:], w)
		if i < 0 {
			t.Fatalf("applications rollback me (is kram me) nahi: %s", w)
		}
		at += i + len(w)
	}
	if strings.Contains(apps, "cascade") || strings.Contains(apps, "public.ipos") {
		t.Fatal("applications rollback cascade na kare, ipos na chhuye")
	}
}

// min_bid rollback ipo_public dobara banata hai: ipo_app ho to pehle ruk jaaye.
func TestMinBidRollbackGuardsIPOApp(t *testing.T) {
	sql := sqlText(t, "../../../supabase/scripts/rollback_20261208000100_add_min_bid_quantity.sql")
	guard := strings.Index(sql, "where rolname = 'ipo_app'")
	drop := strings.Index(sql, "drop view public.ipo_public;")
	if guard < 0 || drop < 0 || guard > drop {
		t.Fatal("ipo_app guard missing or after drop view")
	}
}

func TestDryRunMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261209000200_applications_dry_run.sql")
	for _, w := range []string{
		"add column dry_run boolean not null default false",
		"where status in ('pending', 'submitted') and not dry_run;",
		"values ('20261209000200', 'applications_dry_run') on conflict do nothing",
	} {
		if !strings.Contains(sql, w) {
			t.Fatalf("migration me nahi: %s", w)
		}
	}
	if strings.Count(sql, "and not dry_run") != 2 || strings.Contains(sql, "grant ") || strings.Contains(sql, "policy") {
		t.Fatal("dono index, koi grant/policy nahi")
	}
	rb := sqlText(t, "../../../supabase/scripts/rollback_20261209000200_applications_dry_run.sql")
	if !strings.Contains(rb, "delete from public.applications where dry_run;") || strings.Contains(rb, "cascade") {
		t.Fatal("rollback sirf dry run rows mitaye")
	}
	role := sqlText(t, rbRole)
	if g, d := strings.Index(role, "pehle rollback_20261209000200"), strings.Index(role, "drop role ipo_app;"); g < 0 || g > d {
		t.Fatal("role rollback dry_run guard")
	}
}
