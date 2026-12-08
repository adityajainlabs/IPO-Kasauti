package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func applyEnv(t *testing.T) map[string]string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "ipomaster.json")
	if err := os.WriteFile(f, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"APPLY_ENABLED": "true", "APPLY_ALLOWED_EMAILS": " Asha@Gmail.com , ravi@example.in",
		"APPLY_MAX_AMOUNT": "200000", "APPLICATION_NUMBER_PREFIX": "KAS",
		"APP_ENCRYPTION_KEY":   base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":     "postgresql://ipo_app:" + secret + "@localhost:5432/postgres",
		"APPLY_IPOMASTER_FILE": f,
	}
}

func TestApplyOffByDefault(t *testing.T) {
	s := mustLoad(t, map[string]string{"NSE_PASSWORD": "x"}) // NSE_* apply band par padhe hi nahi jaate
	if s.Apply.Enabled || !s.Apply.DryRun || s.Apply.EIPO != nil || s.DevAuth != nil || s.Apply.EmailAllowed("asha@gmail.com") {
		t.Fatalf("%+v", s.Apply)
	}
}

func TestApplyDryRunDefault(t *testing.T) {
	s := mustLoad(t, applyEnv(t))
	a := s.Apply
	if !a.Enabled || !a.DryRun || a.EIPO != nil || a.MaxAmountPaise != 200000*100 || a.NumberPrefix != "KAS" {
		t.Fatalf("%+v", a)
	}
	if !a.EmailAllowed("asha@gmail.com") || !a.EmailAllowed("ravi@example.in") || a.EmailAllowed("other@gmail.com") || a.EmailAllowed("") {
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
		"emails":   {"APPLY_ALLOWED_EMAILS", "asha@gmail.com, not-an-email", "APPLY_ALLOWED_EMAILS"},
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
	env["APPLY_ALLOWED_EMAILS"], env["APPLY_DRY_RUN"] = "*", "false"
	env["NSE_MEMBER"], env["NSE_LOGIN_ID"], env["NSE_PASSWORD"], env["EIPO_ENV"] = "90009", "user", secret, "production"
	mustFail(t, env, "APPLY_ALLOWED_EMAILS=*")
}

func TestDevTokenOnlyInDevelopment(t *testing.T) {
	tok := strings.Repeat("t", 40)
	s := mustLoad(t, map[string]string{"AUTH_DEV_TOKEN": tok, "AUTH_DEV_EMAIL": " Dev@Example.com "})
	if s.DevAuth == nil || s.DevAuth.Token.Reveal() != tok || s.DevAuth.Email != "dev@example.com" {
		t.Fatal("dev auth")
	}
	for _, env := range []string{"test", "staging", "production"} {
		mustFail(t, map[string]string{"APP_ENV": env, "AUTH_DEV_TOKEN": tok}, "APP_ENV=development")
	}
	mustFail(t, map[string]string{"AUTH_DEV_TOKEN": "short"}, "32")
	mustFail(t, map[string]string{"AUTH_DEV_TOKEN": tok, "AUTH_DEV_EMAIL": "dev"}, "AUTH_DEV_EMAIL")
}

func TestNormaliseEmail(t *testing.T) {
	for in, want := range map[string]string{" A.B@Gmail.COM ": "a.b@gmail.com", "x@y.in": "x@y.in"} {
		if got, ok := NormaliseEmail(in); !ok || got != want {
			t.Fatalf("%q: %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "a", "a@b", "a b@c.com", "@c.com", "a@@c.com", "a@c.com@d.com"} {
		if _, ok := NormaliseEmail(bad); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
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

func TestQueueSettings(t *testing.T) {
	s := mustLoad(t, applyEnv(t))
	if s.Apply.QueueEnabled || s.Apply.QueueBatch != 100 || s.Apply.QueueTickMax != 10*time.Minute {
		t.Fatalf("defaults %+v", s.Apply)
	}
	env := applyEnv(t)
	env["QUEUE_ENABLED"], env["QUEUE_BATCH"], env["QUEUE_TICK_MAX"] = "true", "250", "90"
	s = mustLoad(t, env)
	if !s.Apply.QueueEnabled || s.Apply.QueueBatch != 250 || s.Apply.QueueTickMax != 90*time.Second {
		t.Fatalf("%+v", s.Apply)
	}
	env["QUEUE_TICK_MAX"] = "15m"
	if s := mustLoad(t, env); s.Apply.QueueTickMax != 15*time.Minute {
		t.Fatal(s.Apply.QueueTickMax)
	}
	for k, v := range map[string]string{"QUEUE_ENABLED": "maybe", "QUEUE_BATCH": "0", "QUEUE_TICK_MAX": "30s"} {
		env := applyEnv(t)
		env[k] = v
		mustFail(t, env, k)
	}
	env = applyEnv(t)
	env["QUEUE_TICK_MAX"] = "2h"
	mustFail(t, env, "QUEUE_TICK_MAX")
}
