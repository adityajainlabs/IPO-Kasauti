package main

// Ye tests kabhi NSE se nahi judte: nakli httptest server ka config milta hai, aur config.LoadEIPO /
// LoadSync (jo .env padhte hain) kabhi nahi bulaye jaate. Asli DB wale tests sirf TEST_DATABASE_URL
// par, ek bahar ke transaction me jo aakhir me ROLLBACK hota hai.

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipsync"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

const (
	nsePassword = "Sync-Secret-771"
	dbPassword  = "db-secret-552"
)

var testNow = time.Date(2026, 12, 8, 10, 0, 0, 0, eipo.IST)

type fakeNSE struct {
	mu       sync.Mutex
	loginOK  bool
	requests int
	logins   int
	master   []byte
}

func (f *fakeNSE) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests++
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch p := r.URL.Path; {
	case strings.HasSuffix(p, "/v1/login"):
		f.mu.Lock()
		f.logins++
		f.mu.Unlock()
		if f.loginOK {
			_, _ = w.Write([]byte(`{"status":"success","token":"tok"}`))
		} else {
			_, _ = w.Write([]byte(`{"status":"failed","reason":"Invalid Login Id/Password"}`))
		}
	case strings.Contains(p, "/v1/holidaymaster/"):
		_, _ = w.Write([]byte(`{"status":"success","data":[{"date":"25-12-2026","desc":"CHRISTMAS","segmentEligibility":["IPO"]}]}`))
	case strings.HasSuffix(p, "/v1/ipomaster"):
		_, _ = w.Write(f.master)
	case strings.Contains(p, "/mktdata/v1/catwise/ALPHAIND"):
		_, _ = w.Write([]byte(`{"symbol":"ALPHAIND","status":"success","demand":[{"category":"RETAIL","subCategory":"IND","quantity":500,"bidCount":5}]}`))
	case strings.Contains(p, "/mktdata/v1/catwise/"):
		w.WriteHeader(502)
	case strings.HasSuffix(p, "/v1/logout"):
		_, _ = w.Write([]byte(`{"status":"success"}`))
	default:
		w.WriteHeader(404)
	}
}

type harness struct {
	nse            *fakeNSE
	d              deps
	stdout, stderr *bytes.Buffer
	connects       int
}

func newHarness(t *testing.T, loginOK bool) *harness {
	t.Helper()
	master, err := os.ReadFile("../../internal/ipsync/testdata/ipomaster_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	nse := &fakeNSE{loginOK: loginOK, master: master}
	srv := httptest.NewServer(nse)
	t.Cleanup(srv.Close)
	h := &harness{nse: nse, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	h.d = deps{
		stdin: strings.NewReader(""), stdout: h.stdout, stderr: h.stderr,
		now: func() time.Time { return testNow }, failuresPath: filepath.Join(t.TempDir(), nseguard.FailuresFile),
		loadEIPO: func() (*config.EIPOSettings, error) {
			s, err := config.EIPOFromLookup(func(n string) (string, bool) {
				v, ok := map[string]string{"EIPO_ENV": "production", "NSE_MEMBER": "90009",
					"NSE_LOGIN_ID": "SYNCUSER", "NSE_PASSWORD": nsePassword}[n]
				return v, ok
			})
			if err == nil {
				s.BaseURL = srv.URL + "/eipo" // nakli server
			}
			return s, err
		},
		loadSync: func() (*config.SyncSettings, error) {
			return config.SyncFromLookup(func(n string) (string, bool) {
				return "postgresql://postgres.ref:" + dbPassword + "@db.example.invalid:5432/postgres", n == "SYNC_DATABASE_URL"
			})
		},
		connect: func(context.Context, string) (dbConn, error) {
			h.connects++
			return nil, errors.New("dial tcp db.example.invalid:5432 postgres.ref:" + dbPassword)
		},
		clientOpts: []eipo.Option{eipo.WithMinInterval(0)},
	}
	return h
}

func (h *harness) run(args ...string) int { return run(args, h.d) }

func (h *harness) out() string { return h.stdout.String() + h.stderr.String() }

func noSecrets(t *testing.T, s string) {
	t.Helper()
	for _, bad := range []string{nsePassword, dbPassword, "db.example.invalid", "postgres.ref", "SYNCUSER", "tok"} {
		if strings.Contains(s, bad) {
			t.Fatalf("output me %q:\n%s", bad, s)
		}
	}
}

func TestConfigErrorsExit2BeforeAnything(t *testing.T) {
	h := newHarness(t, true)
	h.d.loadSync = func() (*config.SyncSettings, error) { return nil, errors.New("SYNC_DATABASE_URL set karo") }
	if code := h.run("--yes"); code != 2 || h.connects != 0 || h.nse.requests != 0 {
		t.Fatalf("exit=%d connects=%d nse=%d", code, h.connects, h.nse.requests)
	}
	h = newHarness(t, true)
	h.d.loadEIPO = func() (*config.EIPOSettings, error) { return nil, nil }
	if code := h.run("--yes"); code != 2 || h.connects != 0 || h.nse.requests != 0 {
		t.Fatal("bina NSE config ke 2")
	}
	if code := h.run("--yes", "extra"); code != 2 {
		t.Fatal("anjaane argument par 2")
	}
}

func TestGuardsStopBeforeDBAndNSE(t *testing.T) {
	h := newHarness(t, true)
	if code := h.run(); code != 2 || h.connects != 0 || h.nse.requests != 0 || !strings.Contains(h.out(), "--yes") {
		t.Fatalf("bina --yes: exit=%d\n%s", code, h.out())
	}
	h = newHarness(t, true)
	_ = os.WriteFile(h.d.failuresPath, []byte(testNow.Format(time.RFC3339)+"\n"+testNow.Format(time.RFC3339)+"\n"), 0o600)
	if code := h.run("--yes"); code != 2 || h.connects != 0 || h.nse.requests != 0 {
		t.Fatalf("counter: exit=%d", code)
	}
	h = newHarness(t, true)
	h.d.interactive, h.d.stdin = true, strings.NewReader("no\n")
	if code := h.run("--dry-run"); code != 2 || h.connects != 0 || !strings.Contains(h.out(), "dry-run (database me kuch save nahi hoga)") {
		t.Fatalf("no: exit=%d\n%s", code, h.out())
	}
	if !strings.Contains(h.out(), "PRODUCTION") || !strings.Contains(h.out(), "S****R") {
		t.Fatal(h.out())
	}
	noSecrets(t, h.out())
}

func TestDBFailureMeansNoNSELogin(t *testing.T) {
	h := newHarness(t, true)
	if code := h.run("--yes"); code != 1 || h.connects != 1 || h.nse.requests != 0 {
		t.Fatalf("exit=%d connects=%d nse=%d", code, h.connects, h.nse.requests)
	}
	if !strings.Contains(h.stderr.String(), "connect nahi hua") {
		t.Fatal(h.stderr.String())
	}
	noSecrets(t, h.out())
}

func TestConnectErrorIsDescribedWithoutSecrets(t *testing.T) {
	cases := map[string]error{
		"DNS: host nahi mila":     &net.DNSError{Name: "db.example.invalid", Err: "no such host", IsNotFound: true},
		"SQLSTATE 28P01":          &pgconn.PgError{Code: "28P01", Message: "password authentication failed for user postgres.ref"},
		"SYNC_DATABASE_URL parse": ipsync.ErrBadURL,
		"connection refused":      &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED},
	}
	for want, cerr := range cases {
		h := newHarness(t, true)
		h.d.connect = func(context.Context, string) (dbConn, error) { return nil, cerr }
		if code := h.run("--yes"); code != 1 || h.nse.requests != 0 || !strings.Contains(h.stderr.String(), want) {
			t.Fatalf("%s: exit=%d nse=%d\n%s", want, code, h.nse.requests, h.out())
		}
		noSecrets(t, h.out())
	}
}

// Asli connect fail (pgConnect, local band port): ConnectError ka secret-free hissa.
func TestRealConnectFailure(t *testing.T) {
	h := newHarness(t, true)
	h.d.connect = pgConnect
	h.d.loadSync = func() (*config.SyncSettings, error) {
		return config.SyncFromLookup(func(n string) (string, bool) {
			return "postgresql://postgres.ref:" + dbPassword + "@127.0.0.1:1/postgres", n == "SYNC_DATABASE_URL"
		})
	}
	if code := h.run("--yes"); code != 1 || h.nse.requests != 0 {
		t.Fatalf("exit=%d\n%s", code, h.out())
	}
	if !strings.Contains(h.stderr.String(), "connection refused") && !strings.Contains(h.stderr.String(), "timeout") {
		t.Fatal(h.stderr.String())
	}
	if strings.Contains(h.stderr.String(), "127.0.0.1") { // stdout me nakli NSE server ka URL hai
		t.Fatal("DB host chhapa")
	}
	noSecrets(t, h.out())
}

func TestResetFailures(t *testing.T) {
	h := newHarness(t, true)
	_ = os.WriteFile(h.d.failuresPath, []byte("x\n"), 0o600)
	if code := h.run("--reset-failures"); code != 0 || h.connects != 0 || h.nse.requests != 0 {
		t.Fatal("reset")
	}
	if b, _ := os.ReadFile(h.d.failuresPath); len(b) != 0 {
		t.Fatal("counter khaali nahi")
	}
}

// --- asli DB (TEST_DATABASE_URL) ---------------------------------------------------

// txConn: har Begin bahar ke test transaction me savepoint deta hai; test ke aakhir me sab ROLLBACK.
type txConn struct{ outer pgx.Tx }

func (c txConn) Begin(ctx context.Context) (pgx.Tx, error) { return c.outer.Begin(ctx) }
func (txConn) Close(context.Context) error                 { return nil }

func withTestDB(t *testing.T, h *harness) pgx.Tx {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	cfg, err := ipsync.ConnConfig(url, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %T", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	outer, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = outer.Rollback(ctx) })
	var ok bool
	if err := outer.QueryRow(ctx, "select to_regclass('public.ipo_subscription_snapshots') is not null").Scan(&ok); err != nil || !ok {
		t.Skip("schema nahi laga")
	}
	h.d.connect = func(context.Context, string) (dbConn, error) { h.connects++; return txConn{outer}, nil }
	return outer
}

func count(t *testing.T, tx pgx.Tx, sql string) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIntegrationDryRunThenRealRun(t *testing.T) {
	h := newHarness(t, true)
	outer := withTestDB(t, h)
	const q = "select count(*)::int from public.ipos where symbol in ('ALPHAIND','BETASME','GAMMATECH')"

	if code := h.run("--dry-run", "--yes"); code != 0 {
		t.Fatalf("dry-run exit %d\n%s", code, h.out())
	}
	if n := count(t, outer, q); n != 0 {
		t.Fatal("dry-run ne likha")
	}
	if !strings.Contains(h.stdout.String(), "kya badlega:") || !strings.Contains(h.stdout.String(), "naya   ALPHAIND") ||
		!strings.Contains(h.stdout.String(), "sync (dry-run, kuch save nahi hua): naye 3") {
		t.Fatal(h.stdout.String())
	}

	h.stdout.Reset()
	if code := h.run("--yes"); code != 0 {
		t.Fatalf("exit %d\n%s", code, h.out())
	}
	if n := count(t, outer, q); n != 3 {
		t.Fatalf("ipos = %d", n)
	}
	if n := count(t, outer, "select count(*)::int from public.ipo_subscription_snapshots s join public.ipos i on i.id = s.ipo_id where i.symbol = 'ALPHAIND'"); n != 1 {
		t.Fatalf("snapshots = %d", n)
	}
	// GAMMATECH ka catwise 502: warning, run phir bhi safal
	if !strings.Contains(h.stdout.String(), "catwise 1/2, snapshots 1") || !strings.Contains(h.stderr.String(), "catwise fail") {
		t.Fatal(h.out())
	}
	if h.nse.logins != 2 { // har run ek login
		t.Fatalf("logins = %d", h.nse.logins)
	}
	noSecrets(t, h.out())
}

func TestIntegrationAuthFailureExit2AndCounted(t *testing.T) {
	h := newHarness(t, false)
	outer := withTestDB(t, h)
	if code := h.run("--yes"); code != 2 {
		t.Fatalf("exit %d\n%s", code, h.out())
	}
	if n, _ := nseguard.RecentFailures(h.d.failuresPath, testNow); n != 1 || h.nse.logins != 1 {
		t.Fatalf("counter=%d logins=%d", n, h.nse.logins)
	}
	if n := count(t, outer, "select count(*)::int from public.ipos where symbol = 'ALPHAIND'"); n != 0 {
		t.Fatal("auth fail par likha gaya")
	}
	noSecrets(t, h.out())
}
