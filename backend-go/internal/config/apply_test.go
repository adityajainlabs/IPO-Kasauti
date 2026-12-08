package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func applyEnv(t *testing.T) map[string]string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "ipomaster.json")
	if err := os.WriteFile(f, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"APPLY_ENABLED": "true", "APPLY_ALLOWED_PHONES": "+919876543210, 919812345678",
		"APPLY_MAX_AMOUNT": "200000", "APPLICATION_NUMBER_PREFIX": "KAS",
		"APP_ENCRYPTION_KEY":   base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":     "postgresql://ipo_app:" + secret + "@localhost:5432/postgres",
		"APPLY_IPOMASTER_FILE": f,
	}
}

func TestApplyOffByDefault(t *testing.T) {
	s := mustLoad(t, map[string]string{"NSE_PASSWORD": "x"}) // NSE_* apply band par padhe hi nahi jaate
	if s.Apply.Enabled || !s.Apply.DryRun || s.Apply.EIPO != nil || s.DevAuth != nil || s.Apply.PhoneAllowed("+919876543210") {
		t.Fatalf("%+v", s.Apply)
	}
}

func TestApplyDryRunDefault(t *testing.T) {
	s := mustLoad(t, applyEnv(t))
	a := s.Apply
	if !a.Enabled || !a.DryRun || a.EIPO != nil || a.MaxAmountPaise != 200000*100 || a.NumberPrefix != "KAS" {
		t.Fatalf("%+v", a)
	}
	if !a.PhoneAllowed("+919876543210") || !a.PhoneAllowed("+919812345678") || a.PhoneAllowed("+919999999999") || a.PhoneAllowed("") {
		t.Fatal("allowlist")
	}
	if a.AppDBURL.String() == a.AppDBURL.Reveal() || a.EncryptionKey.String() != "**********" {
		t.Fatal("secrets printable")
	}
}

func TestApplyRequirements(t *testing.T) {
	for name, c := range map[string]struct{ key, value, want string }{
		"max":      {"APPLY_MAX_AMOUNT", "600000", "APPLY_MAX_AMOUNT"},
		"max zero": {"APPLY_MAX_AMOUNT", "", "APPLY_MAX_AMOUNT"},
		"prefix":   {"APPLICATION_NUMBER_PREFIX", "kas1", "APPLICATION_NUMBER_PREFIX"},
		"key":      {"APP_ENCRYPTION_KEY", "c2hvcnQ=", "APP_ENCRYPTION_KEY"},
		"db":       {"DATABASE_APP_URL", "", "DATABASE_APP_URL"},
		"phones":   {"APPLY_ALLOWED_PHONES", "9876543210", "APPLY_ALLOWED_PHONES"},
		"file":     {"APPLY_IPOMASTER_FILE", "", "APPLY_IPOMASTER_FILE"},
		"missing":  {"APPLY_IPOMASTER_FILE", "/nahi/hai.json", "APPLY_IPOMASTER_FILE"},
		"dry bool": {"APPLY_DRY_RUN", "maybe", "APPLY_DRY_RUN"},
	} {
		t.Run(name, func(t *testing.T) {
			env := applyEnv(t)
			env[c.key] = c.value
			mustFail(t, env, c.want)
		})
	}
}

func TestApplyLiveNeedsNSE(t *testing.T) {
	env := applyEnv(t)
	env["APPLY_DRY_RUN"] = "false"
	mustFail(t, env, "NSE_MEMBER")
	env["NSE_MEMBER"], env["NSE_LOGIN_ID"], env["NSE_PASSWORD"], env["EIPO_ENV"] = "90009", "user", secret, "uat"
	s := mustLoad(t, env)
	if s.Apply.DryRun || s.Apply.EIPO == nil || s.Apply.EIPO.Env != "uat" {
		t.Fatalf("%+v", s.Apply)
	}
}

func TestApplyDeployedRules(t *testing.T) {
	env := applyEnv(t)
	env["APP_ENV"] = "production"
	env["DATABASE_URL"] = "postgresql://ipo_api:" + secret + "@db.example.com:5432/postgres?sslmode=require"
	env["DATABASE_APP_URL"] = "postgresql://ipo_app:" + secret + "@db.example.com:5432/postgres"
	mustFail(t, env, "sslmode")
	env["DATABASE_APP_URL"] = "postgresql://postgres:" + secret + "@db.example.com:5432/postgres?sslmode=require"
	mustFail(t, env, "privileged")
	env["DATABASE_APP_URL"] = "postgresql://ipo_app:" + secret + "@db.example.com:5432/postgres?sslmode=require"
	mustLoad(t, env)
	env["APPLY_ALLOWED_PHONES"], env["APPLY_DRY_RUN"] = "*", "false"
	env["NSE_MEMBER"], env["NSE_LOGIN_ID"], env["NSE_PASSWORD"], env["EIPO_ENV"] = "90009", "user", secret, "production"
	mustFail(t, env, "APPLY_ALLOWED_PHONES=*")
}

func TestDevTokenOnlyInDevelopment(t *testing.T) {
	tok := strings.Repeat("t", 40)
	s := mustLoad(t, map[string]string{"AUTH_DEV_TOKEN": tok, "AUTH_DEV_PHONE": "+919876543210"})
	if s.DevAuth == nil || s.DevAuth.Token.Reveal() != tok || s.DevAuth.Phone != "+919876543210" {
		t.Fatal("dev auth")
	}
	for _, env := range []string{"test", "staging", "production"} {
		mustFail(t, map[string]string{"APP_ENV": env, "AUTH_DEV_TOKEN": tok}, "APP_ENV=development")
	}
	mustFail(t, map[string]string{"AUTH_DEV_TOKEN": "short"}, "32")
	mustFail(t, map[string]string{"AUTH_DEV_TOKEN": tok, "AUTH_DEV_PHONE": "98765"}, "E.164")
}

func TestCallbackPassword(t *testing.T) {
	env := applyEnv(t)
	env["EIPO_CALLBACK_PASSWORD"] = "Callback#Pass1"
	s := mustLoad(t, env)
	if s.Apply.CallbackPassword == nil || s.Apply.CallbackPassword.Reveal() != "Callback#Pass1" || s.Apply.CallbackPassword.String() == "Callback#Pass1" {
		t.Fatal("callback password")
	}
	env["EIPO_CALLBACK_PASSWORD"] = "short"
	mustFail(t, env, "EIPO_CALLBACK_PASSWORD")
	mustFail(t, map[string]string{"EIPO_CALLBACK_PASSWORD": "Callback#Pass1"}, "EIPO_CALLBACK_PASSWORD")
	if s := mustLoad(t, applyEnv(t)); s.Apply.CallbackPassword != nil {
		t.Fatal("unset must be nil")
	}
}
