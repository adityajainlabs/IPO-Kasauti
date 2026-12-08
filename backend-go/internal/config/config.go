// Package config loads and validates the environment-based settings.
//
// Values come from process environment variables first, then from a .env file in the working
// directory if one exists. Nothing here has a secret default, and validation errors never echo
// input values, so a malformed DATABASE_URL cannot leak its password into logs.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Environment is the deployment environment named by APP_ENV.
type Environment string

const (
	Development Environment = "development"
	Test        Environment = "test"
	Staging     Environment = "staging"
	Production  Environment = "production"
)

// PrivilegedDBRoles must never be the API's database identity in a deployed environment.
// Supabase's pooler uses "<role>.<project-ref>" as the user name; the suffix is stripped first.
var PrivilegedDBRoles = map[string]bool{
	"postgres": true, "supabase_admin": true, "service_role": true, "authenticator": true,
	"supabase_auth_admin": true, "supabase_storage_admin": true, "dashboard_user": true,
}

var (
	acceptedSchemes = map[string]bool{"postgres": true, "postgresql": true, "postgresql+psycopg": true}
	secureSSLModes  = map[string]bool{"require": true, "verify-ca": true, "verify-full": true}
	logLevels       = map[string]bool{"DEBUG": true, "INFO": true, "WARNING": true, "ERROR": true}
)

// Names lists every environment variable this package reads.
var Names = []string{
	"APP_ENV", "LOG_LEVEL", "LOG_FORMAT", "DOCS_ENABLED", "CORS_ALLOW_ORIGINS", "DATABASE_URL",
	"DB_POOL_SIZE", "DB_MAX_OVERFLOW", "DB_POOL_TIMEOUT_SECONDS", "DB_CONNECT_TIMEOUT_SECONDS",
	"DB_QUERY_TIMEOUT_SECONDS",
	"HOST", "PORT",
	"APPLY_ENABLED", "APPLY_DRY_RUN", "APPLY_ALLOWED_PHONES", "APPLY_MAX_AMOUNT", "APPLICATION_NUMBER_PREFIX",
	"APP_ENCRYPTION_KEY", "DATABASE_APP_URL", "CANCEL_ENABLED", "APPLY_IPOMASTER_FILE", "AUTH_DEV_TOKEN", "AUTH_DEV_PHONE",
	"EIPO_CALLBACK_PASSWORD",
	"AUTH_JWKS_URL", "AUTH_ISSUER", "AUTH_AUDIENCE",
	"SUPABASE_SMS_HOOK_SECRET", "MSG91_AUTH_KEY", "MSG91_TEMPLATE_ID", "SMS_HOOK_MAX_PER_HOUR",
}

// Secret holds a value that must never be printed. Use Reveal to read it.
type Secret struct{ value string }

func (s Secret) Reveal() string             { return s.value }
func (Secret) String() string               { return "**********" }
func (Secret) GoString() string             { return "**********" }
func (Secret) MarshalText() ([]byte, error) { return []byte("**********"), nil }

// Settings is the validated configuration.
type Settings struct {
	AppEnv    Environment
	LogLevel  string // DEBUG | INFO | WARNING | ERROR
	LogFormat string // text | json
	// DocsEnabled nil = enabled everywhere except production.
	DocsEnabled *bool

	// Exact origins for browser clients only. Empty = no CORS handling at all.
	CORSAllowOrigins []string

	// Restricted API role only, never the Supabase service-role/secret key. Nil = not configured.
	// When set, it is a postgresql:// URL (postgres:// and postgresql+psycopg:// are rewritten).
	DatabaseURL      *Secret
	DBPoolSize       int
	DBMaxOverflow    int
	DBPoolTimeout    time.Duration
	DBConnectTimeout time.Duration
	// DBQueryTimeout: ek API DB call ka poora budget (connection lena bhi shaamil).
	DBQueryTimeout time.Duration
	Host           string
	Port           int

	// End-user login: Supabase Auth access token (RS256/ES256). Teeno saath set, ya koi nahi
	// (tab /me aur /applications 503 auth_not_configured).
	AuthJWKSURL  string
	AuthIssuer   string
	AuthAudience string

	// Supabase "Send SMS" hook -> MSG91. Teeno saath set, ya koi nahi (tab hook route 404).
	// SMSHookSecrets: "v1,whsec_<base64>", rotation ke liye "|" se kai.
	SMSHookSecrets  []Secret
	MSG91AuthKey    *Secret
	MSG91TemplateID *Secret
	// SMSHookMaxPerHour: saare numbers mila kar ek ghante me kitne OTP SMS (kharcha/spam ki chhat).
	SMSHookMaxPerHour int

	// Apply: IPO apply (Phase 4). DevAuth: sirf development ka nakli login.
	Apply   ApplySettings
	DevAuth *DevAuth
}

// SMSHookConfigured: hook ke teeno values set hain.
func (s *Settings) SMSHookConfigured() bool { return s.MSG91AuthKey != nil }

// AuthConfigured: JWT verification ke teeno values set hain.
func (s *Settings) AuthConfigured() bool { return s.AuthJWKSURL != "" }

// Lookup reads one variable; ok is false when it is not set.
type Lookup func(name string) (value string, ok bool)

// Load reads the process environment, then ./.env for anything not set there.
// It never reads the NSE_* / EIPO_* variables: those are LoadEIPO's, for the NSE commands only.
func Load() (*Settings, error) {
	lookup, err := envLookup()
	if err != nil {
		return nil, err
	}
	return FromLookup(lookup)
}

// envLookup: pehle process environment, phir ./.env.
func envLookup() (Lookup, error) {
	file, err := godotenv.Read(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("could not read .env")
	}
	return func(name string) (string, bool) {
		if v, ok := os.LookupEnv(name); ok {
			return v, true
		}
		v, ok := file[name]
		return v, ok
	}, nil
}

// FromLookup builds and validates Settings from any variable source.
func FromLookup(lookup Lookup) (*Settings, error) {
	get := func(name string) string {
		v, _ := lookup(name)
		return strings.TrimSpace(v)
	}
	s := &Settings{
		AppEnv:           Development,
		LogLevel:         "INFO",
		LogFormat:        "text",
		DBPoolSize:       5,
		DBMaxOverflow:    5,
		DBPoolTimeout:    10 * time.Second,
		DBConnectTimeout: 5 * time.Second,
		DBQueryTimeout:   5 * time.Second,
		Host:             "127.0.0.1",
		Port:             8000,
	}

	if v := get("APP_ENV"); v != "" {
		switch env := Environment(strings.ToLower(v)); env {
		case Development, Test, Staging, Production:
			s.AppEnv = env
		default:
			return nil, errors.New("APP_ENV must be development, test, staging or production")
		}
	}
	if v := get("LOG_LEVEL"); v != "" {
		if !logLevels[strings.ToUpper(v)] {
			return nil, errors.New("LOG_LEVEL must be DEBUG, INFO, WARNING or ERROR")
		}
		s.LogLevel = strings.ToUpper(v)
	}
	if v := get("LOG_FORMAT"); v != "" {
		if v != "text" && v != "json" {
			return nil, errors.New("LOG_FORMAT must be text or json")
		}
		s.LogFormat = v
	}
	if v := get("DOCS_ENABLED"); v != "" {
		b, err := parseBool(v)
		if err != nil {
			return nil, errors.New("DOCS_ENABLED must be true or false")
		}
		s.DocsEnabled = &b
	}

	origins, err := parseOrigins(get("CORS_ALLOW_ORIGINS"))
	if err != nil {
		return nil, err
	}
	s.CORSAllowOrigins = origins

	if v := get("DATABASE_URL"); v != "" {
		normalised, err := NormaliseDatabaseURL(v)
		if err != nil {
			return nil, err
		}
		s.DatabaseURL = &Secret{normalised}
	}

	if s.DBPoolSize, err = intIn(get("DB_POOL_SIZE"), s.DBPoolSize, 1, 50, "DB_POOL_SIZE"); err != nil {
		return nil, err
	}
	if s.DBMaxOverflow, err = intIn(get("DB_MAX_OVERFLOW"), s.DBMaxOverflow, 0, 50, "DB_MAX_OVERFLOW"); err != nil {
		return nil, err
	}
	if v := get("DB_POOL_TIMEOUT_SECONDS"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 || f > 60 {
			return nil, errors.New("DB_POOL_TIMEOUT_SECONDS must be a number > 0 and <= 60")
		}
		s.DBPoolTimeout = time.Duration(f * float64(time.Second))
	}
	connect, err := intIn(get("DB_CONNECT_TIMEOUT_SECONDS"), 5, 1, 60, "DB_CONNECT_TIMEOUT_SECONDS")
	if err != nil {
		return nil, err
	}
	s.DBConnectTimeout = time.Duration(connect) * time.Second
	query, err := intIn(get("DB_QUERY_TIMEOUT_SECONDS"), 5, 1, 60, "DB_QUERY_TIMEOUT_SECONDS")
	if err != nil {
		return nil, err
	}
	s.DBQueryTimeout = time.Duration(query) * time.Second

	if v := get("HOST"); v != "" {
		s.Host = v
	}
	if s.Port, err = intIn(get("PORT"), s.Port, 1, 65535, "PORT"); err != nil {
		return nil, err
	}

	if err := s.loadAuth(get); err != nil {
		return nil, err
	}
	if err := s.loadSMSHook(get); err != nil {
		return nil, err
	}
	if err := s.loadApply(get, lookup); err != nil {
		return nil, err
	}

	if err := s.deployedEnvironmentRules(); err != nil {
		return nil, err
	}
	return s, nil
}

// HookSecretKeys: "v1,whsec_<base64>" (Standard Webhooks) se HMAC key bytes. Galti me value nahi.
func HookSecretKeys(raw string) ([][]byte, error) {
	var keys [][]byte
	for _, part := range strings.Split(raw, "|") {
		part = strings.TrimSpace(part)
		b64, ok := strings.CutPrefix(part, "v1,whsec_")
		if !ok {
			return nil, errors.New("SUPABASE_SMS_HOOK_SECRET must look like v1,whsec_<base64>")
		}
		key, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			key, err = base64.RawStdEncoding.DecodeString(b64)
		}
		if err != nil || len(key) < 24 || len(key) > 64 {
			return nil, errors.New("SUPABASE_SMS_HOOK_SECRET must hold a base64 key of 24 to 64 bytes")
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func (s *Settings) loadSMSHook(get func(string) string) error {
	secret, key, tmpl := get("SUPABASE_SMS_HOOK_SECRET"), get("MSG91_AUTH_KEY"), get("MSG91_TEMPLATE_ID")
	if secret == "" && key == "" && tmpl == "" {
		return nil
	}
	if secret == "" || key == "" || tmpl == "" {
		return errors.New("SUPABASE_SMS_HOOK_SECRET, MSG91_AUTH_KEY and MSG91_TEMPLATE_ID must be set together")
	}
	if strings.ContainsAny(secret+key+tmpl, "<> ") {
		return errors.New("SMS hook settings still hold a placeholder")
	}
	if _, err := HookSecretKeys(secret); err != nil {
		return err
	}
	for _, part := range strings.Split(secret, "|") {
		s.SMSHookSecrets = append(s.SMSHookSecrets, Secret{strings.TrimSpace(part)})
	}
	s.MSG91AuthKey, s.MSG91TemplateID = &Secret{key}, &Secret{tmpl}
	var err error
	s.SMSHookMaxPerHour, err = intIn(get("SMS_HOOK_MAX_PER_HOUR"), 300, 1, 100000, "SMS_HOOK_MAX_PER_HOUR")
	return err
}

func (s *Settings) loadAuth(get func(string) string) error {
	jwks, iss, aud := get("AUTH_JWKS_URL"), get("AUTH_ISSUER"), get("AUTH_AUDIENCE")
	if jwks == "" && iss == "" && aud == "" {
		return nil
	}
	if jwks == "" || iss == "" || aud == "" {
		return errors.New("AUTH_JWKS_URL, AUTH_ISSUER and AUTH_AUDIENCE must be set together")
	}
	if strings.ContainsAny(jwks+iss+aud, "<>") {
		return errors.New("AUTH_JWKS_URL / AUTH_ISSUER / AUTH_AUDIENCE still hold a placeholder (<ref>)")
	}
	u, err := url.Parse(jwks)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return errors.New("AUTH_JWKS_URL must be an https URL")
	}
	// http sirf local/test me aur sirf localhost par.
	local := !s.IsDeployed() && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return errors.New("AUTH_JWKS_URL must be an https URL")
	}
	if len(iss) > 256 || len(aud) > 256 {
		return errors.New("AUTH_ISSUER and AUTH_AUDIENCE must be at most 256 characters")
	}
	s.AuthJWKSURL, s.AuthIssuer, s.AuthAudience = u.String(), iss, aud
	return nil
}

// NormaliseDatabaseURL checks a PostgreSQL URL and rewrites its scheme to postgresql://.
// Errors never contain the input.
func NormaliseDatabaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errors.New("DATABASE_URL is not a valid database URL")
	}
	if !acceptedSchemes[strings.ToLower(u.Scheme)] {
		return "", errors.New("DATABASE_URL must use postgresql:// or postgresql+psycopg://")
	}
	if u.Hostname() == "" || strings.Trim(u.Path, "/") == "" || u.User == nil || u.User.Username() == "" {
		return "", errors.New("DATABASE_URL must include user, host and database name")
	}
	if strings.ContainsAny(u.Hostname(), "<>{} ") {
		return "", errors.New("DATABASE_URL host is still a placeholder (like <pooler_host>): use the real host")
	}
	u.Scheme = "postgresql"
	return u.String(), nil
}

// DBRoleName is the role part of the URL's user name, lower-cased, without a ".<project-ref>" suffix.
func DBRoleName(databaseURL string) string {
	u, err := url.Parse(databaseURL)
	if err != nil || u.User == nil {
		return ""
	}
	role, _, _ := strings.Cut(u.User.Username(), ".")
	return strings.ToLower(role)
}

func (s *Settings) deployedEnvironmentRules() error {
	if !s.IsDeployed() {
		return nil
	}
	for _, o := range s.CORSAllowOrigins {
		if o == "*" {
			return errors.New("CORS_ALLOW_ORIGINS='*' is not allowed in staging/production")
		}
	}
	if s.DatabaseURL == nil {
		return errors.New("DATABASE_URL is required in staging/production")
	}
	if PrivilegedDBRoles[DBRoleName(s.DatabaseURL.Reveal())] {
		return errors.New("DATABASE_URL must use the restricted API role, not a privileged role")
	}
	u, _ := url.Parse(s.DatabaseURL.Reveal())
	if !secureSSLModes[u.Query().Get("sslmode")] {
		return errors.New("DATABASE_URL must set sslmode=require (or verify-ca/verify-full)")
	}
	return nil
}

// IsDeployed is true in staging and production.
func (s *Settings) IsDeployed() bool {
	return s.AppEnv == Staging || s.AppEnv == Production
}

// DocsAreEnabled reports whether /docs and /openapi.json are served.
func (s *Settings) DocsAreEnabled() bool {
	if s.DocsEnabled == nil {
		return s.AppEnv != Production
	}
	return *s.DocsEnabled
}

// Addr is the listen address.
func (s *Settings) Addr() string {
	return fmt.Sprintf("%s:%d", s.Host, s.Port)
}

func parseOrigins(raw string) ([]string, error) {
	origins := []string{}
	for _, part := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		if origin != "*" {
			u, err := url.Parse(origin)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
				u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
				return nil, errors.New("each CORS origin must look like https://host[:port] with no path")
			}
		}
		origins = append(origins, origin)
	}
	return origins, nil
}

func intIn(raw string, def, lo, hi int, name string) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be an integer from %d to %d", name, lo, hi)
	}
	return n, nil
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(v) {
	case "1", "true", "t", "yes", "y", "on":
		return true, nil
	case "0", "false", "f", "no", "n", "off":
		return false, nil
	}
	return false, errors.New("not a boolean")
}
