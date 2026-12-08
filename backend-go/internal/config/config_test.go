package config

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

const secret = "pw-should-never-leak"

func fromMap(t *testing.T, env map[string]string) (*Settings, error) {
	t.Helper()
	return FromLookup(func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	})
}

func mustLoad(t *testing.T, env map[string]string) *Settings {
	t.Helper()
	s, err := fromMap(t, env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return s
}

func mustFail(t *testing.T, env map[string]string, contains string) error {
	t.Helper()
	_, err := fromMap(t, env)
	if err == nil {
		t.Fatalf("expected an error for %v", env)
	}
	if contains != "" && !strings.Contains(err.Error(), contains) {
		t.Fatalf("error %q does not contain %q", err, contains)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaks the secret: %q", err)
	}
	return err
}

func TestDefaultsWithoutAnyEnvironment(t *testing.T) {
	s := mustLoad(t, nil)
	if s.AppEnv != Development || s.DatabaseURL != nil || len(s.CORSAllowOrigins) != 0 ||
		s.LogFormat != "text" || !s.DocsAreEnabled() {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	if s.DBPoolSize != 5 || s.DBMaxOverflow != 5 || s.DBPoolTimeout != 10*time.Second ||
		s.DBConnectTimeout != 5*time.Second || s.DBQueryTimeout != 5*time.Second || s.Addr() != "127.0.0.1:8000" {
		t.Fatalf("unexpected pool/listen defaults: %+v", s)
	}
}

func TestReadsEnvironment(t *testing.T) {
	s := mustLoad(t, map[string]string{
		"APP_ENV":                  "test",
		"LOG_LEVEL":                "DEBUG",
		"CORS_ALLOW_ORIGINS":       "https://a.example.com, http://localhost:3000",
		"DB_POOL_SIZE":             "7",
		"DB_QUERY_TIMEOUT_SECONDS": "3",
	})
	if s.AppEnv != Test || s.LogLevel != "DEBUG" || s.DBPoolSize != 7 || s.DBQueryTimeout != 3*time.Second {
		t.Fatalf("unexpected settings: %+v", s)
	}
	if got := strings.Join(s.CORSAllowOrigins, "|"); got != "https://a.example.com|http://localhost:3000" {
		t.Fatalf("origins = %q", got)
	}
}

func TestEmptyValuesMeanUnset(t *testing.T) {
	s := mustLoad(t, map[string]string{"DATABASE_URL": "", "CORS_ALLOW_ORIGINS": "", "DOCS_ENABLED": ""})
	if s.DatabaseURL != nil || len(s.CORSAllowOrigins) != 0 || s.DocsEnabled != nil {
		t.Fatalf("empty values should be unset: %+v", s)
	}
}

func TestRejectsMalformedCORSOrigin(t *testing.T) {
	for _, origin := range []string{"example.com", "https://example.com/path", "ftp://example.com"} {
		mustFail(t, map[string]string{"CORS_ALLOW_ORIGINS": origin}, "CORS origin")
	}
}

func TestRejectsOutOfRangeNumbersAndBadEnums(t *testing.T) {
	for _, env := range []map[string]string{
		{"DB_POOL_SIZE": "0"}, {"DB_POOL_SIZE": "51"}, {"DB_MAX_OVERFLOW": "-1"},
		{"DB_POOL_TIMEOUT_SECONDS": "0"}, {"DB_POOL_TIMEOUT_SECONDS": "61"},
		{"DB_CONNECT_TIMEOUT_SECONDS": "0"}, {"DB_QUERY_TIMEOUT_SECONDS": "0"}, {"DB_QUERY_TIMEOUT_SECONDS": "61"}, {"APP_ENV": "prod"}, {"LOG_LEVEL": "TRACE"},
		{"LOG_FORMAT": "xml"}, {"DOCS_ENABLED": "maybe"}, {"PORT": "70000"},
	} {
		mustFail(t, env, "")
	}
}

func TestDatabaseURLIsNormalised(t *testing.T) {
	for _, scheme := range []string{"postgres", "postgresql", "postgresql+psycopg"} {
		s := mustLoad(t, map[string]string{"DATABASE_URL": scheme + "://api_reader:" + secret + "@db.local:5432/postgres"})
		u, err := url.Parse(s.DatabaseURL.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		pw, _ := u.User.Password()
		if u.Scheme != "postgresql" || pw != secret {
			t.Fatalf("scheme=%q", u.Scheme)
		}
		for _, printed := range []string{fmt.Sprint(s), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", s), s.DatabaseURL.String()} {
			if strings.Contains(printed, secret) {
				t.Fatalf("settings print the secret: %s", printed)
			}
		}
	}
}

func TestInvalidDatabaseURLIsRejectedWithoutEchoingIt(t *testing.T) {
	for _, bad := range []string{
		"mysql://u:" + secret + "@h/db",
		"postgresql+psycopg2://u:" + secret + "@h/db",
		"postgresql://u:" + secret + "@/db",
		"postgresql://u:" + secret + "@h",
		"not a url " + secret,
		"postgresql://u:" + secret + "@h:bad port/db",
	} {
		mustFail(t, map[string]string{"DATABASE_URL": bad}, "DATABASE_URL")
	}
}

func TestDatabaseNotRequiredLocally(t *testing.T) {
	if mustLoad(t, map[string]string{"APP_ENV": "development"}).DatabaseURL != nil {
		t.Fatal("expected no database")
	}
}

func deployed(overrides map[string]string) map[string]string {
	env := map[string]string{
		"APP_ENV":      "production",
		"DATABASE_URL": "postgresql://ipo_api.abcdef:" + secret + "@pooler.example.com:6543/postgres?sslmode=require",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return env
}

func TestValidProductionSettings(t *testing.T) {
	s := mustLoad(t, deployed(nil))
	if !s.IsDeployed() || s.DocsAreEnabled() {
		t.Fatalf("unexpected: deployed=%v docs=%v", s.IsDeployed(), s.DocsAreEnabled())
	}
}

func TestDeployedRequiresDatabaseURL(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		mustFail(t, deployed(map[string]string{"APP_ENV": env, "DATABASE_URL": ""}), "DATABASE_URL is required")
	}
}

func TestDeployedRefusesPrivilegedRole(t *testing.T) {
	for _, user := range []string{"postgres", "postgres.abcdef", "service_role", "supabase_admin", "authenticator", "Postgres"} {
		mustFail(t, deployed(map[string]string{
			"DATABASE_URL": "postgresql://" + user + ":" + secret + "@h.example.com:6543/postgres?sslmode=require",
		}), "restricted API role")
	}
}

func TestDeployedRequiresTLS(t *testing.T) {
	for _, query := range []string{"", "?sslmode=disable", "?sslmode=prefer"} {
		mustFail(t, deployed(map[string]string{
			"DATABASE_URL": "postgresql://ipo_api:" + secret + "@h.example.com:6543/postgres" + query,
		}), "sslmode")
	}
}

func TestDeployedRefusesWildcardCORS(t *testing.T) {
	mustFail(t, deployed(map[string]string{"CORS_ALLOW_ORIGINS": "*"}), "CORS")
}

func TestDocsFlagOverridesEnvironmentDefault(t *testing.T) {
	if !mustLoad(t, deployed(map[string]string{"DOCS_ENABLED": "true"})).DocsAreEnabled() {
		t.Fatal("docs should be enabled")
	}
	if mustLoad(t, map[string]string{"APP_ENV": "development", "DOCS_ENABLED": "false"}).DocsAreEnabled() {
		t.Fatal("docs should be disabled")
	}
}

func TestDBRoleName(t *testing.T) {
	cases := map[string]string{
		"postgresql://ipo_api.ref:x@h/db": "ipo_api",
		"postgresql://POSTGRES:x@h/db":    "postgres",
		"postgresql://h/db":               "",
	}
	for in, want := range cases {
		if got := DBRoleName(in); got != want {
			t.Fatalf("DBRoleName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAuthSupabaseSettings(t *testing.T) {
	fb := map[string]string{
		"AUTH_JWKS_URL": "https://abcdefghijklmnopqrst.supabase.co/auth/v1/.well-known/jwks.json",
		"AUTH_ISSUER":   "https://abcdefghijklmnopqrst.supabase.co/auth/v1",
		"AUTH_AUDIENCE": "authenticated",
	}
	s := mustLoad(t, fb)
	if !s.AuthConfigured() || s.AuthIssuer != fb["AUTH_ISSUER"] || s.AuthAudience != "authenticated" {
		t.Fatalf("%+v", s)
	}
	if s := mustLoad(t, nil); s.AuthConfigured() {
		t.Fatal("auth must be off by default")
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range fb {
			m[a] = b
		}
		m[k] = v
		return m
	}
	mustFail(t, with("AUTH_AUDIENCE", ""), "set together")
	mustFail(t, with("AUTH_ISSUER", "https://<ref>.supabase.co/auth/v1"), "placeholder")
	mustFail(t, with("AUTH_JWKS_URL", "http://abc.supabase.co/auth/v1/.well-known/jwks.json"), "https")
	mustFail(t, with("AUTH_JWKS_URL", "not a url"), "https")
	// http sirf local/test me localhost par.
	mustLoad(t, with("AUTH_JWKS_URL", "http://127.0.0.1:9999/jwks"))
	prod := deployed(with("AUTH_JWKS_URL", "http://127.0.0.1:9999/jwks"))
	mustFail(t, prod, "https")
}

func TestSMSHookSettings(t *testing.T) {
	hook := map[string]string{
		"SUPABASE_SMS_HOOK_SECRET": "v1,whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw",
		"MSG91_AUTH_KEY":           "fake-key", "MSG91_TEMPLATE_ID": "tmpl",
	}
	s := mustLoad(t, hook)
	if !s.SMSHookConfigured() || len(s.SMSHookSecrets) != 1 || s.SMSHookMaxPerHour != 300 {
		t.Fatalf("%+v", s)
	}
	if strings.Contains(fmt.Sprintf("%v %+v", s, s), "fake-key") || strings.Contains(fmt.Sprintf("%+v", s), "whsec_") {
		t.Fatal("secret printed")
	}
	if mustLoad(t, nil).SMSHookConfigured() {
		t.Fatal("hook must be off by default")
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range hook {
			m[a] = b
		}
		m[k] = v
		return m
	}
	mustFail(t, with("MSG91_TEMPLATE_ID", ""), "set together")
	mustFail(t, with("SUPABASE_SMS_HOOK_SECRET", "whsec_abc"), "v1,whsec_")
	mustFail(t, with("SUPABASE_SMS_HOOK_SECRET", "v1,whsec_c2hvcnQ="), "24 to 64")
	mustFail(t, with("MSG91_AUTH_KEY", "<MSG91_AUTH_KEY>"), "placeholder")
	mustFail(t, with("SMS_HOOK_MAX_PER_HOUR", "0"), "SMS_HOOK_MAX_PER_HOUR")
	rot := mustLoad(t, with("SUPABASE_SMS_HOOK_SECRET",
		"v1,whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw|v1,whsec_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"))
	if len(rot.SMSHookSecrets) != 2 {
		t.Fatal("rotation")
	}
	if k, err := HookSecretKeys(rot.SMSHookSecrets[0].Reveal()); err != nil || len(k) != 1 || len(k[0]) != 24 {
		t.Fatal(err)
	}
}
