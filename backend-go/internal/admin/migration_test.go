package admin

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Migration file ki static jaanch (DB ke bina). Asli jaanch migration ka DO block karta hai.

const (
	migAdmin = "../../../supabase/migrations/20261212000000_admin_ipo_settings.sql"
	rbAdmin  = "../../../supabase/scripts/rollback_20261212000000_admin_ipo_settings.sql"
)

func sqlText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ToLower(regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(string(b), ""))
	return regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
}

func TestAdminMigrationText(t *testing.T) {
	sql := sqlText(t, migAdmin)
	for _, w := range []string{
		"ipo_id uuid primary key references public.ipos (id)",
		"application_number_prefix text check (application_number_prefix ~ '^[a-z]{1,4}$')",
		"updated_by text not null",
		"id bigserial primary key",
		"alter table public.ipo_settings enable row level security;",
		"alter table public.admin_audit_log enable row level security;",
		"from public, anon, authenticated, ipo_api, ipo_app, service_role;",
		"grant select, insert, update on public.ipo_settings to ipo_app;",
		"grant select, insert on public.admin_audit_log to ipo_app;",
		"grant select, insert on public.admin_audit_log to service_role;",
		// Audit trigger se: old = new par row nahi; Table Editor = 'db:' || current_user.
		"after insert or update or delete on public.ipo_settings",
		"if v_old is not distinct from v_new then return null;",
		"new.updated_by := 'db:' || current_user;",
		"if current_user <> 'ipo_app' then",
		"before update or delete on public.admin_audit_log",
		"before truncate on public.admin_audit_log",
		"security invoker set search_path = ''",
		"raise exception 'admin_ipo_settings check failed: %'",
		"values ('20261212000000', 'admin_ipo_settings') on conflict do nothing",
		"commit;",
	} {
		if !strings.Contains(sql, w) {
			t.Fatalf("migration me nahi: %s", w)
		}
	}
	policies := regexp.MustCompile(`create policy [^;]*;`).FindAllString(sql, -1)
	if len(policies) != 5 {
		t.Fatalf("policies %d, want 5", len(policies))
	}
	for _, p := range policies {
		if !strings.Contains(p, " to ipo_app ") {
			t.Fatalf("policy not limited to ipo_app: %s", p)
		}
		if strings.Contains(p, "for all") || strings.Contains(p, "for delete") ||
			(strings.Contains(p, "admin_audit_log") && strings.Contains(p, "for update")) {
			t.Fatalf("galat policy: %s", p)
		}
	}
	for _, bad := range []string{"security definer", "grant all", "drop ", "delete from", "for all"} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}
	if regexp.MustCompile(`grant [^;]* to [^;]*\b(ipo_api|anon|authenticated|public)\b`).MatchString(sql) {
		t.Fatal("anon/authenticated/ipo_api/public ko grant")
	}
	if regexp.MustCompile(`grant [^;]*\b(update|delete|truncate)\b[^;]* on public\.admin_audit_log`).MatchString(sql) {
		t.Fatal("audit log par update/delete grant")
	}
}

func TestAdminRollbackText(t *testing.T) {
	sql := sqlText(t, rbAdmin)
	at := 0
	for _, w := range []string{
		"current_setting('ipo_kasauti.drop_admin_settings', true)",
		"drop policy ipo_app_select on public.ipo_settings;",
		"drop table public.ipo_settings;",
		"drop table public.admin_audit_log;",
		"drop function public.admin_audit_log_append_only();",
		"where version = '20261212000000';",
		"commit;",
	} {
		i := strings.Index(sql[at:], w)
		if i < 0 {
			t.Fatalf("rollback me (is kram me) nahi: %s", w)
		}
		at += i + len(w)
	}
	if strings.Count(sql, "drop policy ") != 5 || strings.Contains(sql, "cascade") || strings.Contains(sql, "public.applications") {
		t.Fatal("rollback: 5 policies, cascade nahi, applications nahi chhuta")
	}
}

func TestSeriesMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261214000000_ipo_number_series.sql")
	for _, w := range []string{
		"add column series_next bigint",
		"series_next between series_start and series_end + 1",
		"char_length(series_prefix) + series_width <= 16",
		"'ipo.series.' || lower(tg_op)",
		"new.updated_at := old.updated_at;",
		"values ('20261214000000', 'ipo_number_series') on conflict do nothing",
		"commit;",
	} {
		if !strings.Contains(sql, w) {
			t.Fatalf("migration me nahi: %s", w)
		}
	}
	rb := sqlText(t, "../../../supabase/scripts/rollback_20261214000000_ipo_number_series.sql")
	for _, w := range []string{"drop column series_next", "ipo_kasauti.drop_number_series", "delete from supabase_migrations.schema_migrations where version = '20261214000000'"} {
		if !strings.Contains(rb, w) {
			t.Fatalf("rollback me nahi: %s", w)
		}
	}
}

func TestParseSeries(t *testing.T) {
	s, ok := ParseSeries("JBL121690001", "JBL121691001")
	if !ok || s.Prefix != "JBL" || s.Width != 9 || s.Start != 121690001 || s.End != 121691001 || s.Next != s.Start ||
		s.Number(s.End) != "JBL121691001" {
		t.Fatalf("%+v", s)
	}
	// Aage ke zero bane rahein; sirf ank bhi chale.
	if s, ok := ParseSeries("000123", "000999"); !ok || s.Number(s.Start) != "000123" {
		t.Fatalf("%+v", s)
	}
	for _, bad := range [][2]string{{"JBL1", "JBL22"}, {"JBL2", "JBL1"}, {"JBL1", "JBM2"}, {"jbl1", "jbl2"}, {"", ""},
		{"JBL", "JBL"}, {"ABCDEFGH123456789", "ABCDEFGH123456790"}} {
		if _, ok := ParseSeries(bad[0], bad[1]); ok {
			t.Fatalf("%v maana gaya", bad)
		}
	}
}
