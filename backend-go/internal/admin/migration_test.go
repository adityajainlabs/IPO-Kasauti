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

func TestLogoMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261216000000_ipo_logo.sql")
	for _, w := range []string{
		"add column logo_url text check (logo_url ~ '^https://[^[:space:]]+$' and char_length(logo_url) <= 200)",
		"add column company_website text check (company_website ~ '^https://[^[:space:]]+$' and char_length(company_website) <= 200)",
		"'ipo.prefix.' || lower(tg_op)", "'ipo.series.' || lower(tg_op)",
		"'ipo.logo.' || lower(tg_op), v_ipo, v_old_logo, v_new_logo",
		"'ipo.website.' || lower(tg_op), v_ipo, v_old_site, v_new_site",
		"security invoker set search_path = ''",
		// View: purane 30 column, logo_url aakhir me, wahi filter.
		"create or replace view public.ipo_public with (security_invoker = false, security_barrier = true) as select i.id, i.company_name,",
		"coalesce(i.listing_date, i.est_listing_date) as expected_listing_date, st.logo_url from public.ipos i " +
			"left join public.registrars r on r.code = upper(btrim(i.registrar)) " +
			"left join public.ipo_settings st on st.ipo_id = i.id where not i.needs_review;",
		"'expected_allotment_date', 'expected_listing_date', 'logo_url'];",
		"values ('ipo-logos', 'ipo-logos', true, 512000, array['image/png', 'image/jpeg', 'image/webp', 'image/svg+xml'])",
		"raise exception 'ipo_api can touch public.ipos'",
		"has_table_privilege('ipo_api', 'public.ipo_settings', 'select,insert,update,delete')",
		"storage.objects par ipo-logos ki policy hai",
		"values ('20261216000000', 'ipo_logo') on conflict do nothing",
		"commit;",
	} {
		if !strings.Contains(sql, w) {
			t.Fatalf("migration me nahi: %s", w)
		}
	}
	// Na koi naya grant, na policy (bucket me likhna sirf S3 key se), na company_website view me.
	for _, bad := range []string{"grant ", "create policy", "security definer", "drop ", "delete from", "st.company_website"} {
		if strings.Contains(sql, bad) {
			t.Fatalf("migration me nahi hona chahiye: %q", bad)
		}
	}

	rb := sqlText(t, "../../../supabase/scripts/rollback_20261216000000_ipo_logo.sql")
	at := 0
	for _, w := range []string{
		"current_setting('ipo_kasauti.drop_ipo_logo', true)",
		"drop view public.ipo_subscription_latest;",
		"drop view public.ipo_public;",
		"as expected_listing_date from public.ipos i left join public.registrars r on r.code = upper(btrim(i.registrar)) where not i.needs_review;",
		"revoke all on public.ipo_public from public, anon, authenticated, service_role;",
		"grant select on public.ipo_public to ipo_api, service_role;",
		"grant select on public.ipo_public to ipo_app;",
		"grant select on public.ipo_subscription_latest to ipo_api, service_role;",
		"drop column logo_url, drop column company_website;",
		"delete from supabase_migrations.schema_migrations where version = '20261216000000';",
		"commit;",
	} {
		i := strings.Index(rb[at:], w)
		if i < 0 {
			t.Fatalf("rollback me (is kram me) nahi: %s", w)
		}
		at += i + len(w)
	}
	for _, bad := range []string{"cascade", "ipo.logo.", "storage.", "to anon", "to authenticated"} {
		if strings.Contains(rb, bad) {
			t.Fatalf("rollback me nahi hona chahiye: %q", bad)
		}
	}
}

func TestLogoKindAndWebsite(t *testing.T) {
	if mt, ext, ok := LogoKind("image/PNG; x=1", []byte("\x89PNG\r\n\x1a\nxx")); !ok || mt != "image/png" || ext != "png" {
		t.Fatal(mt, ext, ok)
	}
	if _, _, ok := LogoKind("image/png", []byte("GIF89a")); ok {
		t.Fatal("gif png maana gaya")
	}
	// Aam SVG ke attribute (font-family, version) galti se na rukein.
	ok := []byte(`<svg version="1.1" xmlns="http://www.w3.org/2000/svg"><text font-family="a" conversion="x">Button = on</text></svg>`)
	if _, _, good := LogoKind("image/svg+xml", ok); !good {
		t.Fatal("saaf SVG ruk gaya")
	}
	if s, good := NormaliseWebsite("https://Example.co.in"); !good || s != "https://example.co.in" {
		t.Fatal(s, good)
	}
	for _, bad := range []string{"", "ftp://example.com", "https://", "https://.com", "//example.com", "https://example.com/a b"} {
		if _, good := NormaliseWebsite(bad); good {
			t.Fatalf("%q maana gaya", bad)
		}
	}
}
