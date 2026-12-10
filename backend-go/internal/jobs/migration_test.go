package jobs

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Migration file ki static jaanch (DB ke bina). Asli jaanch migration ka DO block karta hai.
func sqlText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ToLower(regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(string(b), ""))
	return regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
}

func TestJobRunsMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261217000000_job_runs.sql")
	for _, w := range []string{
		"begin;", "commit;",
		"job text not null check (job in ('sync', 'holidays', 'allotment'))",
		"trigger text not null check (trigger in ('schedule', 'manual'))",
		"status text not null default 'running' check (status in ('running', 'success', 'failed', 'skipped'))",
		"summary jsonb", "error text check (char_length(error) <= 500)",
		"create index job_runs_job_started_idx on public.job_runs (job, started_at desc);",
		"create unique index job_runs_one_running_per_job on public.job_runs (job) where status = 'running';",
		"kind text not null check (kind in ('login_ok', 'login_failed'))",
		"alter table public.job_runs enable row level security;",
		"alter table public.nse_session_log enable row level security;",
		"from public, anon, authenticated, ipo_api, ipo_app, service_role;",
		"grant select, insert, update, delete on public.job_runs to ipo_app;",
		"grant select, insert, delete on public.nse_session_log to ipo_app;",
		"values ('20261217000000', 'job_runs')",
	} {
		if !strings.Contains(sql, w) {
			t.Errorf("migration me nahi: %s", w)
		}
	}
	// Sirf ipo_app ko haq; koi drop / purani table me badlaav nahi.
	for _, bad := range []string{"to anon", "to authenticated", "to ipo_api", "to service_role", "to public", "drop ", "truncate", "alter table public.applications"} {
		if strings.Contains(sql, bad) {
			t.Errorf("migration me nahi hona chahiye: %s", bad)
		}
	}
	// Session log me sirf id, at, kind: pehchan wala koi column nahi.
	if !strings.Contains(sql, "create table public.nse_session_log ( id bigserial primary key, at timestamptz not null default now(), "+
		"kind text not null check (kind in ('login_ok', 'login_failed')) );") {
		t.Error("nse_session_log ke columns badle: sirf id, at, kind hone chahiye")
	}

	rb := sqlText(t, "../../../supabase/scripts/rollback_20261217000000_job_runs.sql")
	for _, w := range []string{"ipo_kasauti.drop_job_runs", "drop table public.job_runs;", "drop table public.nse_session_log;",
		"delete from supabase_migrations.schema_migrations where version = '20261217000000';"} {
		if !strings.Contains(rb, w) {
			t.Errorf("rollback me nahi: %s", w)
		}
	}
}
