package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
)

// Nothing listens on port 1: connections are refused quickly. Fake credentials.
const unreachableDBURL = "postgresql://api_reader:not-a-real-password@127.0.0.1:1/postgres"

type testApp struct {
	*App
	logs *bytes.Buffer
}

func newApp(t *testing.T, env map[string]string) testApp {
	t.Helper()
	vars := map[string]string{"APP_ENV": "test"}
	for k, v := range env {
		vars[k] = v
	}
	s, err := config.FromLookup(func(n string) (string, bool) { v, ok := vars[n]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	app, err := New(s, logs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return testApp{app, logs}
}

func (a testApp) do(t *testing.T, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, req)
	return rec
}

func (a testApp) get(t *testing.T, target string) *httptest.ResponseRecorder {
	return a.do(t, http.MethodGet, target, nil)
}

type errorJSON struct {
	Error struct {
		Code      string          `json:"code"`
		Message   string          `json:"message"`
		Details   json.RawMessage `json:"details"`
		RequestID *string         `json:"request_id"`
	} `json:"error"`
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorJSON {
	t.Helper()
	var e errorJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("not an error envelope: %s", rec.Body)
	}
	if e.Error.RequestID == nil || *e.Error.RequestID != rec.Header().Get(RequestIDHeader) {
		t.Fatalf("request_id %v does not match header %q", e.Error.RequestID, rec.Header().Get(RequestIDHeader))
	}
	return e
}

func jsonEqual(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("invalid JSON %s", got)
	}
	_ = json.Unmarshal([]byte(want), &w)
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

// ---- app ----

func TestNewWithoutDatabase(t *testing.T) {
	a := newApp(t, nil)
	if a.DB != nil || a.Ready != nil {
		t.Fatal("expected no database")
	}
	paths := a.API.OpenAPI().Paths
	for _, p := range []string{"/health", "/health/ready"} {
		if _, ok := paths[p]; !ok {
			t.Fatalf("OpenAPI lacks %s", p)
		}
	}
	if !strings.Contains(a.logs.String(), "DATABASE_URL is not set") {
		t.Fatal("expected a warning about the missing database")
	}
}

func TestNewBuildsPoolWithoutConnecting(t *testing.T) {
	// Port 1 is closed: if New connected eagerly, this would fail.
	a := newApp(t, map[string]string{"DATABASE_URL": "postgresql://api_reader:x@127.0.0.1:1/postgres"})
	if a.DB == nil || a.Ready == nil {
		t.Fatal("expected a pool")
	}
}

func TestPrivilegedRoleWarnsLocally(t *testing.T) {
	a := newApp(t, map[string]string{"DATABASE_URL": "postgresql://postgres:x@127.0.0.1:1/postgres"})
	if !strings.Contains(a.logs.String(), "privileged role") || strings.Contains(a.logs.String(), "127.0.0.1") {
		t.Fatalf("logs: %s", a.logs)
	}
}

func TestAPIV1UnknownRouteUsesErrorEnvelope(t *testing.T) {
	rec := newApp(t, nil).get(t, APIV1Prefix+"/does-not-exist")
	if rec.Code != 404 || decodeError(t, rec).Error.Code != "not_found" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestDocsDisabledInProduction(t *testing.T) {
	a := newApp(t, map[string]string{
		"APP_ENV":      "production",
		"DATABASE_URL": "postgresql://ipo_api:x@h.example.com:6543/postgres?sslmode=require",
	})
	for _, p := range []string{"/docs", "/openapi.json", "/openapi.yaml", "/schemas/LivenessData.json"} {
		if rec := a.get(t, p); rec.Code != 404 {
			t.Fatalf("%s -> %d", p, rec.Code)
		}
	}
}

func TestDocsEnabledOutsideProduction(t *testing.T) {
	a := newApp(t, nil)
	for _, p := range []string{"/docs", "/openapi.json"} {
		if rec := a.get(t, p); rec.Code != 200 {
			t.Fatalf("%s -> %d", p, rec.Code)
		}
	}
}

func TestRequestIDIsGeneratedAndReturned(t *testing.T) {
	rec := newApp(t, nil).get(t, "/health")
	if len(rec.Header().Get(RequestIDHeader)) != 32 {
		t.Fatalf("request id %q", rec.Header().Get(RequestIDHeader))
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
}

func TestValidIncomingRequestIDIsKept(t *testing.T) {
	rec := newApp(t, nil).do(t, "GET", "/health", map[string]string{RequestIDHeader: "abc-123.DEF_4"})
	if got := rec.Header().Get(RequestIDHeader); got != "abc-123.DEF_4" {
		t.Fatalf("got %q", got)
	}
}

func TestInvalidIncomingRequestIDIsReplaced(t *testing.T) {
	a := newApp(t, nil)
	for _, bad := range []string{"bad id" + strings.Repeat("x", 80), strings.Repeat("a", 65), "a/b"} {
		rec := a.do(t, "GET", "/health", map[string]string{RequestIDHeader: bad})
		if got := rec.Header().Get(RequestIDHeader); got == bad || len(got) != 32 {
			t.Fatalf("got %q", got)
		}
	}
}

func TestAccessLogHasPathButNeverQueryString(t *testing.T) {
	a := newApp(t, nil)
	a.get(t, "/health?pan=ABCDE1234F")
	logs := a.logs.String()
	if !strings.Contains(logs, "GET /health 200") || !strings.Contains(logs, "logger=app.access") {
		t.Fatalf("access log missing: %s", logs)
	}
	if strings.Contains(logs, "ABCDE1234F") {
		t.Fatalf("query string leaked: %s", logs)
	}
}

func TestJSONLogFormat(t *testing.T) {
	a := newApp(t, map[string]string{"LOG_FORMAT": "json"})
	a.logs.Reset()
	rec := a.get(t, "/health")
	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(a.logs.Bytes()), &entry); err != nil {
		t.Fatalf("not one JSON line: %s", a.logs)
	}
	for _, k := range []string{"ts", "level", "logger", "message", "request_id"} {
		if _, ok := entry[k]; !ok {
			t.Fatalf("missing %q in %v", k, entry)
		}
	}
	if entry["request_id"] != rec.Header().Get(RequestIDHeader) || entry["logger"] != "app.access" {
		t.Fatalf("entry %v", entry)
	}
}

func TestNoCORSHeadersWhenOriginsNotConfigured(t *testing.T) {
	rec := newApp(t, nil).do(t, "GET", "/health", map[string]string{"Origin": "https://evil.example.com"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unexpected CORS header")
	}
}

func TestCORSAllowsOnlyConfiguredOrigins(t *testing.T) {
	a := newApp(t, map[string]string{"CORS_ALLOW_ORIGINS": "https://app.example.com"})

	allowed := a.do(t, "OPTIONS", "/health", map[string]string{
		"Origin": "https://app.example.com", "Access-Control-Request-Method": "GET",
	})
	if allowed.Code != 200 || allowed.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
		t.Fatalf("allowed preflight: %d %v", allowed.Code, allowed.Header())
	}
	if allowed.Header().Get("Access-Control-Allow-Methods") != "GET, PUT, POST" || allowed.Header().Get("Access-Control-Max-Age") != "600" {
		t.Fatalf("preflight headers %v", allowed.Header())
	}

	denied := a.do(t, "OPTIONS", "/health", map[string]string{
		"Origin": "https://evil.example.com", "Access-Control-Request-Method": "GET",
	})
	if denied.Code != 400 || denied.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("denied preflight: %d %v", denied.Code, denied.Header())
	}

	badMethod := a.do(t, "OPTIONS", "/health", map[string]string{
		"Origin": "https://app.example.com", "Access-Control-Request-Method": "DELETE",
	})
	if badMethod.Code != 400 {
		t.Fatalf("DELETE preflight: %d", badMethod.Code)
	}

	// Admin dashboard: Bearer token ke saath PUT.
	put := a.do(t, "OPTIONS", "/health", map[string]string{
		"Origin": "https://app.example.com", "Access-Control-Request-Method": "PUT",
		"Access-Control-Request-Headers": "authorization, content-type",
	})
	if put.Code != 200 {
		t.Fatalf("PUT + authorization preflight: %d", put.Code)
	}

	badHeader := a.do(t, "OPTIONS", "/health", map[string]string{
		"Origin": "https://app.example.com", "Access-Control-Request-Method": "GET",
		"Access-Control-Request-Headers": "x-request-id, cookie",
	})
	if badHeader.Code != 400 {
		t.Fatalf("cookie header preflight: %d", badHeader.Code)
	}

	simple := a.do(t, "GET", "/health", map[string]string{"Origin": "https://app.example.com"})
	if simple.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" ||
		!strings.Contains(simple.Header().Get("Access-Control-Expose-Headers"), RequestIDHeader) {
		t.Fatalf("simple request headers %v", simple.Header())
	}
}

// ---- errors ----

type limitInput struct {
	Limit int `query:"limit" minimum:"1" maximum:"100" required:"true"`
}

type valueOutput struct {
	Body map[string]int
}

func errorApp(t *testing.T, env map[string]string) testApp {
	t.Helper()
	a := newApp(t, env)
	op := func(id, path string) huma.Operation {
		return huma.Operation{OperationID: id, Method: http.MethodGet, Path: path}
	}
	huma.Register(a.API, op("t-not-found", "/_test/not-found"), func(ctx context.Context, _ *struct{}) (*valueOutput, error) {
		return nil, apierr.NotFound("IPO not found.")
	})
	huma.Register(a.API, op("t-custom", "/_test/custom"), func(ctx context.Context, _ *struct{}) (*valueOutput, error) {
		return nil, apierr.New(418, "teapot", "I am a teapot.", map[string]string{"hint": "short and stout"})
	})
	huma.Register(a.API, op("t-plain", "/_test/plain-error"), func(ctx context.Context, _ *struct{}) (*valueOutput, error) {
		return nil, errors.New("internal detail: secret-token-xyz")
	})
	huma.Register(a.API, op("t-boom", "/_test/boom"), func(ctx context.Context, _ *struct{}) (*valueOutput, error) {
		panic("internal detail: secret-token-xyz")
	})
	huma.Register(a.API, op("t-validate", "/_test/validate"), func(ctx context.Context, in *limitInput) (*valueOutput, error) {
		return &valueOutput{Body: map[string]int{"limit": in.Limit}}, nil
	})
	huma.Register(a.API, op("t-db", "/_test/db"), func(ctx context.Context, _ *struct{}) (*valueOutput, error) {
		pool, err := a.DB.Pool()
		if err != nil {
			return nil, err
		}
		var one int
		err = pool.QueryRow(ctx, "SELECT 1").Scan(&one)
		return &valueOutput{Body: map[string]int{"value": one}}, err
	})
	return a
}

func TestAppErrorUsesEnvelope(t *testing.T) {
	rec := errorApp(t, nil).get(t, "/_test/not-found")
	e := decodeError(t, rec)
	if rec.Code != 404 || e.Error.Code != "not_found" || e.Error.Message != "IPO not found." {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}
}

func TestCustomAppErrorWithDetails(t *testing.T) {
	rec := errorApp(t, nil).get(t, "/_test/custom")
	if rec.Code != 418 {
		t.Fatalf("status %d", rec.Code)
	}
	jsonEqual(t, rec.Body.Bytes(), `{"error":{"code":"teapot","message":"I am a teapot.",`+
		`"details":{"hint":"short and stout"},"request_id":"`+rec.Header().Get(RequestIDHeader)+`"}}`)
}

func TestUnknownRoute(t *testing.T) {
	rec := errorApp(t, nil).get(t, "/nope")
	if rec.Code != 404 || decodeError(t, rec).Error.Code != "not_found" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	rec := errorApp(t, nil).do(t, "POST", "/health", nil)
	if rec.Code != 405 || decodeError(t, rec).Error.Code != "method_not_allowed" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestValidationErrorDoesNotEchoInput(t *testing.T) {
	a := errorApp(t, nil)
	for _, target := range []string{"/_test/validate?limit=ABCDE1234F", "/_test/validate?limit=1000", "/_test/validate"} {
		rec := a.get(t, target)
		if rec.Code != 422 {
			t.Fatalf("%s -> %d %s", target, rec.Code, rec.Body)
		}
		e := decodeError(t, rec)
		var details []map[string]any
		if err := json.Unmarshal(e.Error.Details, &details); err != nil || len(details) == 0 {
			t.Fatalf("details %s", e.Error.Details)
		}
		if e.Error.Code != "validation_error" || !reflect.DeepEqual(details[0]["loc"], []any{"query", "limit"}) {
			t.Fatalf("%s", rec.Body)
		}
		if len(details[0]) != 3 {
			t.Fatalf("details must have loc/message/type only: %v", details[0])
		}
		if strings.Contains(rec.Body.String(), "ABCDE1234F") || strings.Contains(rec.Body.String(), "1000") {
			t.Fatalf("input echoed: %s", rec.Body)
		}
	}
	if rec := a.get(t, "/_test/validate?limit=7"); rec.Code != 200 {
		t.Fatalf("valid request -> %d", rec.Code)
	}
}

func TestPlainErrorReturnsGeneric500(t *testing.T) {
	a := errorApp(t, nil)
	rec := a.get(t, "/_test/plain-error")
	if rec.Code != 500 || decodeError(t, rec).Error.Code != "internal_error" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String()+a.logs.String(), "secret-token-xyz") {
		t.Fatal("error message leaked")
	}
	if !strings.Contains(a.logs.String(), "logger=app.error") {
		t.Fatalf("expected an app.error log: %s", a.logs)
	}
}

func TestPanicReturnsGeneric500(t *testing.T) {
	a := errorApp(t, nil)
	rec := a.get(t, "/_test/boom")
	if rec.Code != 500 || decodeError(t, rec).Error.Code != "internal_error" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String()+a.logs.String(), "secret-token-xyz") {
		t.Fatal("panic value leaked")
	}
	if !strings.Contains(a.logs.String(), "logger=app.error") || !strings.Contains(a.logs.String(), "GET /_test/boom 500") {
		t.Fatalf("logs: %s", a.logs)
	}
}

func TestPanicStillHasCORSHeaders(t *testing.T) {
	a := errorApp(t, map[string]string{"CORS_ALLOW_ORIGINS": "https://app.example.com"})
	rec := a.do(t, "GET", "/_test/boom", map[string]string{"Origin": "https://app.example.com"})
	if rec.Code != 500 || rec.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

func TestDBReturns503WhenNotConfigured(t *testing.T) {
	rec := errorApp(t, nil).get(t, "/_test/db")
	if rec.Code != 503 || decodeError(t, rec).Error.Code != "database_not_configured" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestResponsesHaveNoSchemaLinks(t *testing.T) {
	rec := newApp(t, nil).get(t, "/health")
	if strings.Contains(rec.Body.String(), "$schema") || rec.Header().Get("Link") != "" {
		t.Fatalf("schema links present: %s %v", rec.Body, rec.Header())
	}
}

// ---- health ----

func TestLiveness(t *testing.T) {
	rec := newApp(t, nil).get(t, "/health")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	jsonEqual(t, rec.Body.Bytes(), `{"data":{"status":"ok"}}`)
}

func TestLivenessDoesNotTouchDatabase(t *testing.T) {
	if rec := newApp(t, map[string]string{"DATABASE_URL": unreachableDBURL}).get(t, "/health"); rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestReadinessWhenDatabaseNotConfigured(t *testing.T) {
	rec := newApp(t, nil).get(t, "/health/ready")
	e := decodeError(t, rec)
	if rec.Code != 503 || e.Error.Code != "service_unavailable" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	jsonEqual(t, e.Error.Details, `{"checks":{"database":"database_not_configured","ipo_public":"not_checked"}}`)
}

func TestReadinessWhenDatabaseUnreachable(t *testing.T) {
	a := newApp(t, map[string]string{"DATABASE_URL": unreachableDBURL, "DB_CONNECT_TIMEOUT_SECONDS": "2"})
	rec := a.get(t, "/health/ready")
	if rec.Code != 503 {
		t.Fatalf("status %d", rec.Code)
	}
	jsonEqual(t, decodeError(t, rec).Error.Details, `{"checks":{"database":"database_unavailable","ipo_public":"not_checked"}}`)
	for _, text := range []string{rec.Body.String(), a.logs.String()} {
		for _, leak := range []string{"not-a-real-password", "api_reader", "127.0.0.1"} {
			if strings.Contains(text, leak) {
				t.Fatalf("leaks %q: %s", leak, text)
			}
		}
	}
}

// fakeChecker stands in for the database. Not a real PostgreSQL check.
type fakeChecker struct {
	calls, viewCalls int
	viewErr          error
}

func (f *fakeChecker) Check(context.Context) error { f.calls++; return nil }

func (f *fakeChecker) CheckIPOPublic(context.Context) error { f.viewCalls++; return f.viewErr }

func TestReadinessOKWithFakeHealthyDatabase(t *testing.T) {
	a := newApp(t, nil)
	fake := &fakeChecker{}
	a.Ready = fake
	rec := a.get(t, "/health/ready")
	if rec.Code != 200 || fake.calls != 1 || fake.viewCalls != 1 {
		t.Fatalf("%d calls=%d view=%d", rec.Code, fake.calls, fake.viewCalls)
	}
	jsonEqual(t, rec.Body.Bytes(), `{"data":{"status":"ready","checks":{"database":"ok","ipo_public":"ok"}}}`)
}

func TestReadinessFailsWhenIPOPublicUnreadable(t *testing.T) {
	a := newApp(t, nil)
	a.Ready = &fakeChecker{viewErr: apierr.New(503, db.IPOPublicUnreadable, "x", nil)}
	rec := a.get(t, "/health/ready")
	if rec.Code != 503 {
		t.Fatalf("status %d", rec.Code)
	}
	jsonEqual(t, decodeError(t, rec).Error.Details, `{"checks":{"database":"ok","ipo_public":"ipo_public_unreadable"}}`)

	a.Ready = &fakeChecker{viewErr: errors.New("boom")}
	rec = a.get(t, "/health/ready")
	jsonEqual(t, decodeError(t, rec).Error.Details, `{"checks":{"database":"ok","ipo_public":"database_unavailable"}}`)
}

// Real PostgreSQL. Skipped unless TEST_DATABASE_URL is set; never point it at production.
func TestIntegrationReadiness(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	rec := newApp(t, map[string]string{"DATABASE_URL": url}).get(t, "/health/ready")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	jsonEqual(t, rec.Body.Bytes(), `{"data":{"status":"ready","checks":{"database":"ok","ipo_public":"ok"}}}`)
}
