package db

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// supabase/ ki static jaanch (DB ke bina; SQL sirf padha jaata hai). Pehle ye scrapers/tests
// (Python) me thi: 20261202 / 20261204* migrations, unke rollbacks, verify_access.sql, har function
// ka EXECUTE niyam, aur git ignore. Baaki migrations ke tests apply/, ipsync/, admin/ me hain.

const (
	supaDir    = "../../../supabase"
	migDir     = supaDir + "/migrations"
	scriptDir  = supaDir + "/scripts"
	migIPOs    = migDir + "/20261202000000_create_ipos.sql"
	migRoleA   = migDir + "/20261204000000_create_ipo_api_role.sql"
	migHardenB = migDir + "/20261204000100_harden_ipo_public.sql"
	rbRoleA    = scriptDir + "/rollback_20261204000000_create_ipo_api_role.sql"
	rbHardenB  = scriptDir + "/rollback_20261204000100_harden_ipo_public.sql"
	verifySQL  = scriptDir + "/verify_access.sql"
)

// ipo_public ke 26 columns: Flutter/API ka contract.
var ipoPublicContract = []string{
	"id", "company_name", "symbol", "isin", "board", "issue_type", "status",
	"price_min", "price_max", "issue_price", "face_value", "lot_size", "issue_size_shares",
	"fresh_issue_shares", "ofs_shares", "fresh_issue_amount", "ofs_amount", "pricing_method",
	"open_date", "close_date", "allotment_date", "listing_date", "registrar", "lead_managers",
	"rhp_url", "updated_at",
}

var (
	commentRe   = regexp.MustCompile(`(?m)--.*$`)
	spaceRe     = regexp.MustCompile(`\s+`)
	stringLitRe = regexp.MustCompile(`'(?:[^']|'')*'`)
	viewRe      = regexp.MustCompile(`create or replace view public\.ipo_public with \(([^)]*)\) as select (.+?) from public\.ipos( where [^;]+)?;`)
	contractRe  = regexp.MustCompile(`expected text\[\] := array\[(.+?)\];`)
	quotedRe    = regexp.MustCompile(`'([a-z_]+)'`)
)

func rawFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// norm: comments hatao, whitespace ek space, lowercase.
func norm(t *testing.T, path string) string {
	t.Helper()
	s := commentRe.ReplaceAllString(rawFile(t, path), "")
	return strings.TrimSpace(strings.ToLower(spaceRe.ReplaceAllString(s, " ")))
}

func withoutStrings(s string) string { return stringLitRe.ReplaceAllString(s, "''") }

type viewDef struct {
	options string
	cols    []string
	where   string
}

func ipoPublicView(t *testing.T, sql string) viewDef {
	t.Helper()
	m := viewRe.FindStringSubmatch(sql)
	if m == nil {
		t.Fatal("ipo_public view nahi mila")
	}
	var cols []string
	for _, c := range strings.Split(m[2], ",") {
		cols = append(cols, strings.TrimSpace(c))
	}
	return viewDef{options: m[1], cols: cols, where: strings.TrimSpace(m[3])}
}

func contractArrays(sql string) [][]string {
	var out [][]string
	for _, m := range contractRe.FindAllStringSubmatch(sql, -1) {
		var cols []string
		for _, q := range quotedRe.FindAllStringSubmatch(m[1], -1) {
			cols = append(cols, q[1])
		}
		out = append(out, cols)
	}
	return out
}

func mustContain(t *testing.T, name, sql string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(sql, p) {
			t.Errorf("%s: %q nahi", name, p)
		}
	}
}

func mustNotContain(t *testing.T, name, sql string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(sql, p) {
			t.Errorf("%s: %q nahi hona chahiye", name, p)
		}
	}
}

func before(t *testing.T, name, sql, a, b string) {
	t.Helper()
	i, j := strings.Index(sql, a), strings.Index(sql, b)
	if i < 0 || j < 0 || i > j {
		t.Errorf("%s: %q pehle, phir %q", name, a, b)
	}
}

// ---------------------------------------------------------------- 20261202000000_create_ipos

var ipoPrivateCols = []string{"name_key", "field_sources", "needs_review", "review_history", "primary_source", "created_at"}

func TestCreateIPOsMigrationText(t *testing.T) {
	const name = "20261202000000"
	sql := norm(t, migIPOs)

	if !strings.HasPrefix(rawFile(t, migIPOs), "-- !!! NEVER RE-RUN THIS FILE BY HAND") {
		t.Error("NEVER RE-RUN chetavani pehli line par nahi")
	}
	if head, _, _ := strings.Cut(rawFile(t, migIPOs), "\n\n"); !strings.Contains(head, "20261204000100_harden_ipo_public.sql") {
		t.Error("chetavani me 20261204000100 ka zikr nahi")
	}

	// Non-destructive aur dobara chalne par toot-ta nahi (ek baar chal chuka; ab kabhi nahi chalana).
	mustNotContain(t, name, sql, "drop table", "truncate", "delete from", "drop column", "drop schema",
		"alter table public.ipos drop", "create table public", "create view", "create function", "create trigger",
		"create policy", "withdrawn", "unique (name_key, open_date)", "unique (ipo_id, source)", "force row level security")
	if n := strings.Count(sql, "create table if not exists"); n != 2 {
		t.Errorf("create table if not exists %d baar, chahiye 2", n)
	}
	for _, idx := range regexp.MustCompile(`create index (\S+ \S+ \S+)`).FindAllStringSubmatch(sql, -1) {
		if idx[1] != "if not exists" {
			t.Errorf("index bina if not exists: %q", idx[0])
		}
	}
	if regexp.MustCompile(`isin text[^,]*unique`).MatchString(sql) {
		t.Error("isin unique nahi ho sakta (IPO aur FPO ka ISIN ek)")
	}
	if regexp.MustCompile(`needs_review\s*(:=|=)\s*false`).MatchString(sql) || strings.Contains(sql, "update public.") {
		t.Error("migration needs_review false / data update nahi karti")
	}
	if regexp.MustCompile(`for (insert|update|delete|all) to`).MatchString(sql) {
		t.Error("koi write policy nahi")
	}

	if n := strings.Count(sql, "id uuid primary key default gen_random_uuid()"); n != 2 {
		t.Errorf("uuid primary keys %d, chahiye 2", n)
	}
	mustContain(t, name, sql,
		"unique (source, source_symbol, open_date)", "source text not null", "source_symbol text not null",
		"open_date date not null", "ipo_id uuid not null references public.ipos (id) on delete restrict",
		"status in ('upcoming', 'open', 'closed', 'listed', 'archived')", "issue_type in ('ipo', 'fpo', 'unknown')",
		"alter table public.ipos enable row level security", "alter table public.ipo_sources enable row level security",
		"create or replace view public.ipo_public with (security_invoker = false) as",
		"grant select on public.ipo_public to anon, authenticated",
		"revoke all on public.ipos from public, anon, authenticated",
		"revoke all on public.ipo_sources from public, anon, authenticated",
		"revoke all on public.ipo_public from public, anon, authenticated, service_role",
		`drop policy if exists "ipos public read" on public.ipos`,
		"grant all on public.ipos, public.ipo_sources to service_role",
		// provenance
		"field_sources jsonb", "needs_review boolean", "parsed jsonb", "payload jsonb", "detail_payload jsonb",
		"match_method text", "review_note text", "bse_scrip_code text",
		// review_history guard
		"alter table public.ipos add column if not exists review_history jsonb not null default '[]'::jsonb check (jsonb_typeof(review_history) = 'array')",
		"create or replace function public.ipos_guard_review() returns trigger", "set search_path = ''",
		"create or replace trigger ipos_guard_review before update on public.ipos for each row execute function public.ipos_guard_review()",
		"revoke all on function public.ipos_guard_review() from public, anon, authenticated",
		"if old.needs_review and not new.needs_review then", "'event', 'cleared'",
		"kept integer := jsonb_array_length(old.review_history)", "jsonb_array_length(new.review_history) < kept",
		"where new.review_history -> i is distinct from old.review_history -> i", "raise exception")
	before(t, name, sql, "revoke all on public.ipo_public", "grant select on public.ipo_public")

	// View: koi private column nahi, '*' nahi, aur ipos ka har column jaan-boojh kar public ya private.
	v := ipoPublicView(t, sql)
	if !slices.Equal(v.cols, ipoPublicContract) {
		t.Errorf("ipo_public columns contract se alag: %v", v.cols)
	}
	body := regexp.MustCompile(`create table if not exists public\.ipos \((.+?)\); `).FindStringSubmatch(sql)
	if body == nil {
		t.Fatal("ipos table nahi mili")
	}
	var tableCols []string
	colRe := regexp.MustCompile(`(?:^|, )([a-z_]+) (?:uuid|text|numeric|integer|bigint|date|jsonb|boolean|timestamptz)\b`)
	for _, m := range colRe.FindAllStringSubmatch(strings.TrimSpace(body[1]), -1) {
		tableCols = append(tableCols, m[1])
	}
	want := append(slices.Clone(v.cols), ipoPrivateCols...)
	slices.Sort(tableCols)
	slices.Sort(want)
	if !slices.Equal(tableCols, want) {
		t.Errorf("ipos ka har column view me ya private list me: table %v, view+private %v", tableCols, want)
	}

	// anon/authenticated/public ko sirf view par sirf select; view par likhne ka haq kisi ko nahi.
	var viewGrants []string
	for _, g := range regexp.MustCompile(`grant (.+?) on (.+?) to (.+?);`).FindAllStringSubmatch(sql, -1) {
		priv, obj, roles := strings.TrimSpace(g[1]), strings.TrimSpace(g[2]), g[3]
		if strings.Contains(roles, "anon") || strings.Contains(roles, "authenticated") || slices.Contains(strings.Split(roles, ", "), "public") {
			if priv != "select" || obj != "public.ipo_public" {
				t.Errorf("client role ko %q on %q", priv, obj)
			}
		}
		if strings.Contains(obj, "ipo_public") {
			viewGrants = append(viewGrants, priv+"|"+obj+"|"+roles)
		}
	}
	if !slices.Equal(viewGrants, []string{"select|public.ipo_public|anon, authenticated", "select|public.ipo_public|service_role"}) {
		t.Errorf("ipo_public grants: %v", viewGrants)
	}
}

// ---------------------------------------------------------------- 20261204000000 role ipo_api

func TestIPOAPIRoleMigrationText(t *testing.T) {
	const name = "20261204000000"
	a := norm(t, migRoleA)
	before(t, name, a, "raise exception 'role ipo_api already exists; refusing to adopt it.", "create role ipo_api")
	mustNotContain(t, name, a, "alter role ipo_api with", "password", "revoke ", "problems ||")
	mustContain(t, name, a,
		"create role ipo_api with login nosuperuser nocreatedb nocreaterole noinherit noreplication nobypassrls connection limit 20;",
		"alter role ipo_api set default_transaction_read_only = on;", "alter role ipo_api set statement_timeout = '5s';",
		"alter role ipo_api set lock_timeout = '2s';", "alter role ipo_api set idle_in_transaction_session_timeout = '15s';",
		"if has_schema_privilege(current_user, 'public', 'usage with grant option') then grant usage on schema public to ipo_api; end if;")

	var grants []string
	for _, g := range regexp.MustCompile(`\bgrant (.+?) to (.+?);`).FindAllStringSubmatch(withoutStrings(a), -1) {
		grants = append(grants, g[1]+"|"+g[2])
	}
	if !slices.Equal(grants, []string{"usage on schema public|ipo_api", "select on public.ipo_public|ipo_api"}) {
		t.Errorf("ipo_api grants: %v", grants)
	}
	if regexp.MustCompile(`\bgrant [a-z_]+ to ipo_api\b`).MatchString(a) || regexp.MustCompile(`\bgrant ipo_api to\b`).MatchString(a) {
		t.Error("role membership grant nahi")
	}

	start, end := strings.Index(a, "grant select on public.ipo_public to ipo_api;"), strings.LastIndex(a, "commit;")
	if start < 0 || end < start {
		t.Fatal("post-check block nahi mila")
	}
	mustContain(t, name+" post-check", a[start:end],
		"where am.member = 'ipo_api'::regrole", "where am.roleid = 'ipo_api'::regrole",
		"m.rolname = current_user and am.admin_option", "'inherit_option'", "'set_option'",
		"if not has_schema_privilege('ipo_api', 'public', 'usage') then",
		"has_schema_privilege('ipo_api', 'public', 'create')",
		"has_database_privilege('ipo_api', current_database(), 'create')",
		"has_any_column_privilege('ipo_api', c.oid",
		"p.prosecdef and has_function_privilege('ipo_api', p.oid, 'execute')",
		"raise exception 'ipo_api isolation check failed: %'")
	// text[] || 'literal' literal ko array maan kar asli wajah chhupa deta; har problem array_append se.
	if n := strings.Count(a, "problems := array_append(problems, "); n != 9 {
		t.Errorf("array_append %d, chahiye 9", n)
	}
}

// ---------------------------------------------------------------- 20261204000100 harden ipo_public

func TestHardenIPOPublicMigrationText(t *testing.T) {
	const name = "20261204000100"
	b := norm(t, migHardenB)
	v := ipoPublicView(t, b)
	if !slices.Equal(v.cols, ipoPublicContract) {
		t.Errorf("columns: %v", v.cols)
	}
	if ca := contractArrays(b); len(ca) != 1 || !slices.Equal(ca[0], ipoPublicContract) {
		t.Errorf("expected text[] contract: %v", ca)
	}
	if v.options != "security_invoker = false, security_barrier = true" || v.where != "where not needs_review" {
		t.Errorf("view options/where: %q %q", v.options, v.where)
	}
	revokes := regexp.MustCompile(`\brevoke (.+?) on (.+?) from (.+?);`).FindAllStringSubmatch(b, -1)
	if len(revokes) != 1 || revokes[0][1] != "all" || revokes[0][2] != "public.ipo_public" || revokes[0][3] != "public, anon, authenticated" {
		t.Errorf("revokes: %v", revokes)
	}
	if regexp.MustCompile(`\bgrant `).MatchString(withoutStrings(b)) {
		t.Error("grant nahi hona chahiye")
	}
	mustContain(t, name, b, "if not has_table_privilege('ipo_api', 'public.ipo_public', 'select') then",
		"not in ('ipo_api', 'service_role')")
	for _, msg := range []string{"apply 20261204000000_create_ipo_api_role.sql first",
		"ipo_public and ipos must have the same owner", "ipos has force row level security",
		"ipos.needs_review must be not null"} {
		before(t, name, b, msg, "create or replace view")
	}
}

// Baad ki koi migration ipo_public dobara banaye to filter aur barrier rahe.
func TestLatestIPOPublicIsHardened(t *testing.T) {
	files, _ := filepath.Glob(migDir + "/*.sql")
	slices.Sort(files)
	var last string
	for _, f := range files {
		if strings.Contains(norm(t, f), "create or replace view public.ipo_public") {
			last = f
		}
	}
	if last == "" {
		t.Fatal("ipo_public kahin nahi bana")
	}
	// Baad ki views join karti hain (public.ipos i left join ...): header aur WHERE alag se.
	sql := norm(t, last)
	m := regexp.MustCompile(`create or replace view public\.ipo_public with \(([^)]*)\) as select [^;]+? from public\.ipos(?: i)? [^;]*?where not (?:i\.)?needs_review;`).FindStringSubmatch(sql)
	if m == nil || !strings.Contains(m[1], "security_barrier = true") || !strings.Contains(m[1], "security_invoker = false") {
		t.Errorf("%s: ipo_public me security_barrier + where not needs_review chahiye", filepath.Base(last))
	}
}

// ---------------------------------------------------------------- rollbacks

func TestIPOAPIRollbacksText(t *testing.T) {
	b := norm(t, rbHardenB)
	v := ipoPublicView(t, b)
	if !slices.Equal(v.cols, ipoPublicContract) || v.options != "security_invoker = false, security_barrier = false" || v.where != "" {
		t.Errorf("rollback B view: %+v", v)
	}
	if ca := contractArrays(b); len(ca) != 1 || !slices.Equal(ca[0], ipoPublicContract) {
		t.Errorf("rollback B contract: %v", ca)
	}
	mustContain(t, "rollback B", b, "grant select on public.ipo_public to anon, authenticated;")
	mustNotContain(t, "rollback B", b, "revoke ") // ipo_api ka SELECT rehta hai

	a := norm(t, rbRoleA)
	mustNotContain(t, "rollback A", a, "drop owned")
	before(t, "rollback A", a, "alter role ipo_api nologin;", "pg_terminate_backend")
	before(t, "rollback A", a, "pg_terminate_backend", "drop role ipo_api;")
	var revokes []string
	for _, r := range regexp.MustCompile(`\brevoke (.+?) on (.+?) from (.+?);`).FindAllStringSubmatch(a, -1) {
		revokes = append(revokes, r[1]+"|"+r[2]+"|"+r[3])
	}
	if !slices.Equal(revokes, []string{"select|public.ipo_public|ipo_api", "usage|schema public|ipo_api"}) {
		t.Errorf("rollback A revokes: %v", revokes)
	}
}

// ---------------------------------------------------------------- data safety

func TestIPOAPIScriptsNeverWriteTableData(t *testing.T) {
	bad := regexp.MustCompile(`\b(insert into|update public\.|delete from|truncate|copy|alter table|drop table|drop view|drop owned|drop schema)\b`)
	for _, p := range []string{migRoleA, migHardenB, rbRoleA, rbHardenB, verifySQL} {
		if m := bad.FindString(withoutStrings(norm(t, p))); m != "" {
			t.Errorf("%s: %q", filepath.Base(p), m)
		}
	}
}

func TestVerifyAccessIsReadOnly(t *testing.T) {
	sql := withoutStrings(norm(t, verifySQL))
	for _, w := range []string{"create", "alter", "grant", "revoke", "insert", "update", "delete", "drop",
		"truncate", "notify", "reset", "comment", "lock", "vacuum", "set role"} {
		if regexp.MustCompile(`\b` + w + `\b`).MatchString(sql) {
			t.Errorf("verify_access.sql me %q", w)
		}
	}
}

// PostgreSQL har naye function par PUBLIC ko EXECUTE deta hai, Supabase anon/authenticated ko bhi.
// Har migration ka har public function ise wapas le; security definer ho to search_path set ho.
func TestEveryPublicFunctionRevokesDefaultExecute(t *testing.T) {
	revokeFnRe := regexp.MustCompile(`revoke (?:all|execute) on function ((?:public\.[a-z0-9_]+\([^)]*\)(?:, )?)+) from ([^;]+);`)
	fnRe := regexp.MustCompile(`create (?:or replace )?function public\.([a-z_][a-z0-9_]*)\((.*?)\bas \$`)
	files, _ := filepath.Glob(migDir + "/*.sql")
	if len(files) == 0 {
		t.Fatal("koi migration nahi mili")
	}
	for _, f := range files {
		sql := norm(t, f)
		for _, m := range fnRe.FindAllStringSubmatch(sql, -1) {
			fn, header := m[1], m[2]
			// Ek revoke me kai functions ho sakte hain: "revoke all on function public.a(), public.b() from ...;"
			var rv []string
			for _, r := range revokeFnRe.FindAllStringSubmatch(sql, -1) {
				if strings.Contains(r[1], "public."+fn+"(") {
					rv = []string{r[0], r[2]}
					break
				}
			}
			if rv == nil {
				t.Errorf("%s: %s ka revoke nahi", filepath.Base(f), fn)
				continue
			}
			roles := map[string]bool{}
			for _, r := range strings.Split(rv[1], ",") {
				roles[strings.TrimSpace(r)] = true
			}
			if !roles["public"] || !roles["anon"] || !roles["authenticated"] {
				t.Errorf("%s: %s revoke me public/anon/authenticated sab nahi: %s", filepath.Base(f), fn, rv[1])
			}
			if strings.Contains(header, "security definer") && !strings.Contains(header, "set search_path") {
				t.Errorf("%s: %s security definer bina set search_path", filepath.Base(f), fn)
			}
		}
	}
}

// ---------------------------------------------------------------- git ignore

func TestSecretFilesAreGitIgnored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git nahi")
	}
	ignored := func(p string) bool {
		cmd := exec.Command("git", "check-ignore", "-q", p)
		cmd.Dir = "../../.."
		err := cmd.Run()
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return false
		}
		if err != nil {
			t.Skipf("git check-ignore: %v", err)
		}
		return true
	}
	for _, p := range []string{".env", "backend-go/.env", "backend-go/.env.local", "backend-go/.env.production",
		"EIPO-WEB API_Ver1.20.7.pdf", "docs/nse.pdf", "backend-go/eipo_samples/ipomaster.json",
		"backend-go/.eipo_login_failures", ".eipo_login_failures", "dist/ipo-kasauti-x.tar.gz"} {
		if !ignored(p) {
			t.Errorf("%s git ignore me nahi", p)
		}
	}
	for _, p := range []string{"backend-go/.env.example", "deploy/api.env.example"} {
		if ignored(p) {
			t.Errorf("%s ignore nahi hona chahiye", p)
		}
	}
}
