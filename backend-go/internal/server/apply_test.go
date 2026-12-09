package server

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestApplyDryRunWiringAndDevLogin(t *testing.T) {
	f := filepath.Join(t.TempDir(), "ipomaster.json")
	if err := os.WriteFile(f, []byte(`{"data":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tok := strings.Repeat("d", 40)
	a := newApp(t, map[string]string{
		"APP_ENV": "development", "AUTH_DEV_TOKEN": tok, "AUTH_DEV_EMAIL": "Dev@Example.com",
		"APPLY_ENABLED": "true", "APPLY_ALLOWED_EMAILS": "dev@example.com", "APPLY_MAX_AMOUNT": "200000",
		"APPLICATION_NUMBER_PREFIX": "KAS", "APPLY_IPOMASTER_FILE": f,
		"APP_ENCRYPTION_KEY":     base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":       "postgresql://ipo_app:not-a-real-password@127.0.0.1:1/postgres",
		"EIPO_CALLBACK_PASSWORD": "Callback#Pass1",
	})
	if a.Apply == nil || !a.Apply.DryRun || a.nse != nil {
		t.Fatal("dry run must not build an eIPO client")
	}
	rec := a.do(t, "GET", "/api/v1/me", map[string]string{"Authorization": "Bearer " + tok})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"can_apply":true`) ||
		!strings.Contains(rec.Body.String(), `"email_masked":"d***@example.com"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := a.get(t, "/api/v1/me"); rec.Code != 503 {
		t.Fatal("no token, no AUTH_*:", rec.Code)
	}
	for _, s := range []string{tok, "not-a-real-password", "dev@example.com"} {
		if strings.Contains(a.logs.String(), s) {
			t.Fatalf("log leaks %q", s)
		}
	}
	// Callback route: galat header 401 (NSE format), DB tak nahi.
	if rec := a.do(t, "POST", "/eipo/callback/v1/appdpstatus", map[string]string{"Authorization": "galat"}); rec.Code != 401 || !strings.Contains(rec.Body.String(), `"status":"failed"`) {
		t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(a.logs.String(), "AUTH_DEV_TOKEN is set") || !strings.Contains(a.logs.String(), "APPLY_DRY_RUN=true") {
		t.Fatal(a.logs.String())
	}
}

func TestApplyDisabledIs403(t *testing.T) {
	tok := strings.Repeat("d", 40)
	a := newApp(t, map[string]string{"APP_ENV": "development", "AUTH_DEV_TOKEN": tok})
	rec := a.do(t, "GET", "/api/v1/applications", map[string]string{"Authorization": "Bearer " + tok})
	if rec.Code != 403 || decodeError(t, rec).Error.Code != "apply_disabled" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// AUTH_DEV_EMAIL nahi: email_masked "***" (khaali nahi), can_apply false.
	if rec := a.do(t, "GET", "/api/v1/me", map[string]string{"Authorization": "Bearer " + tok}); !strings.Contains(rec.Body.String(), `"can_apply":false`) ||
		!strings.Contains(rec.Body.String(), `"email_masked":"***"`) {
		t.Fatal(rec.Body.String())
	}
	if rec := a.do(t, "POST", "/eipo/callback/v1/appdpstatus", nil); rec.Code != 404 {
		t.Fatal("callbacks without password:", rec.Code)
	}
}

// Apply + admin: ipo_app ka ek hi pool; admin ko default prefix apply se.
func TestApplyAndAdminShareAppDB(t *testing.T) {
	f := filepath.Join(t.TempDir(), "ipomaster.json")
	if err := os.WriteFile(f, []byte(`{"data":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newApp(t, map[string]string{
		"APP_ENV": "development", "APPLY_ENABLED": "true", "APPLY_ALLOWED_EMAILS": "dev@example.com",
		"APPLY_MAX_AMOUNT": "200000", "APPLICATION_NUMBER_PREFIX": "KAS", "APPLY_IPOMASTER_FILE": f,
		"APP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":   "postgresql://ipo_app:not-a-real-password@127.0.0.1:1/postgres",
		"ADMIN_EMAILS":       "dev@example.com",
	})
	if a.Apply == nil || a.Admin == nil || a.appDB == nil || a.Admin.DefaultPrefix != "KAS" {
		t.Fatal("wiring")
	}
	if strings.Contains(a.logs.String(), "not-a-real-password") {
		t.Fatal("log leaks password")
	}
}

// APPLY_ALLOW_ALL: allowlist me na hone par bhi can_apply true, aur startup par WARNING.
func TestApplyAllowAllWiring(t *testing.T) {
	f := filepath.Join(t.TempDir(), "ipomaster.json")
	if err := os.WriteFile(f, []byte(`{"data":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tok := strings.Repeat("d", 40)
	a := newApp(t, map[string]string{
		"APP_ENV": "development", "AUTH_DEV_TOKEN": tok, "AUTH_DEV_EMAIL": "koi@example.com",
		"APPLY_ENABLED": "true", "APPLY_ALLOW_ALL": "true", "APPLY_ALLOWED_EMAILS": "team@example.com",
		"APPLY_MAX_AMOUNT": "200000", "APPLICATION_NUMBER_PREFIX": "KAS", "APPLY_IPOMASTER_FILE": f,
		"APP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":   "postgresql://ipo_app:not-a-real-password@127.0.0.1:1/postgres",
	})
	rec := a.do(t, "GET", "/api/v1/me", map[string]string{"Authorization": "Bearer " + tok})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"can_apply":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(a.logs.String(), "apply sabke liye khula hai") {
		t.Fatal(a.logs.String())
	}
	for _, s := range []string{tok, "not-a-real-password", "koi@example.com"} {
		if strings.Contains(a.logs.String(), s) {
			t.Fatalf("log leaks %q", s)
		}
	}
}

// QUEUE_ENABLED: sender dry run me bhi chalta hai; Close use rokta hai.
func TestQueueSenderWiring(t *testing.T) {
	f := filepath.Join(t.TempDir(), "ipomaster.json")
	if err := os.WriteFile(f, []byte(`{"data":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newApp(t, map[string]string{
		"APP_ENV": "development", "APPLY_ENABLED": "true", "APPLY_ALLOWED_EMAILS": "dev@example.com",
		"APPLY_MAX_AMOUNT": "200000", "APPLICATION_NUMBER_PREFIX": "KAS", "APPLY_IPOMASTER_FILE": f,
		"APP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":   "postgresql://ipo_app:not-a-real-password@127.0.0.1:1/postgres",
		"QUEUE_ENABLED":      "true", "QUEUE_BATCH": "50",
	})
	if a.stopQueue == nil || !a.Apply.QueueEnabled || a.Apply.QueueBatch != 50 || a.stopReconcile != nil {
		t.Fatal("wiring")
	}
	if !strings.Contains(a.logs.String(), "QUEUE_ENABLED=true") {
		t.Fatal(a.logs.String())
	}
}

// JOBS_ENABLED: runner API ke hi eIPO client par; start par NSE ko koi call nahi (agla slot tak).
func TestJobsWiringSharesClientNoNSEAtStart(t *testing.T) {
	var hits atomic.Int32
	nse := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTeapot)
	}))
	defer nse.Close()
	env := map[string]string{
		"APP_ENV": "development", "APPLY_ENABLED": "true", "APPLY_DRY_RUN": "false",
		"APPLY_ALLOWED_EMAILS": "dev@example.com", "APPLY_MAX_AMOUNT": "200000", "APPLICATION_NUMBER_PREFIX": "KAS",
		"APP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		"DATABASE_APP_URL":   "postgresql://ipo_app:not-a-real-password@127.0.0.1:1/postgres",
		"NSE_MEMBER":         "M0001", "NSE_LOGIN_ID": "U0001", "NSE_PASSWORD": "Fake#Pass1", "EIPO_BASE_URL": nse.URL,
		"JOBS_ENABLED":      "true",
		"SYNC_DATABASE_URL": "postgresql://postgres:sync-fake-password@127.0.0.1:1/postgres",
	}
	a := newApp(t, env)
	if a.stopJobs == nil || a.nse == nil {
		t.Fatal("jobs not wired to the API's eIPO client")
	}
	time.Sleep(100 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("start par NSE call: %d", hits.Load())
	}
	out := a.logs.String()
	if !strings.Contains(out, "JOBS_ENABLED=true") || !strings.Contains(out, "job scheduled") {
		t.Fatal(out)
	}
	for _, s := range []string{"Fake#Pass1", "sync-fake-password", "not-a-real-password"} {
		if strings.Contains(out, s) {
			t.Fatalf("log leaks %q", s)
		}
	}

	// Jobs band: runner nahi.
	env["JOBS_ENABLED"] = "false"
	if b := newApp(t, env); b.stopJobs != nil {
		t.Fatal("runner without JOBS_ENABLED")
	}
}
