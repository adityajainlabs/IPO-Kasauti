package main

// Ye tests kabhi NSE se nahi judte: nakli httptest server, nakli JobStore. config.LoadEIPO /
// LoadAppDB (jo .env padhte hain) kabhi nahi bulaye jaate.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

const (
	nsePassword = "Allot-Secret-118"
	dbPassword  = "db-secret-913"
)

var testNow = time.Date(2026, 12, 12, 18, 0, 0, 0, eipo.IST)

type fakeNSE struct {
	mu      sync.Mutex
	loginOK bool
	logins  int
	windows []string
}

func (f *fakeNSE) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch p := r.URL.EscapedPath(); {
	case strings.HasSuffix(p, "/v1/login"):
		f.logins++
		if f.loginOK {
			_, _ = w.Write([]byte(`{"status":"success","token":"tok"}`))
		} else {
			_, _ = w.Write([]byte(`{"status":"failed","reason":"Invalid Login Id/Password"}`))
		}
	case strings.Contains(p, "/v1/allotment/"):
		f.windows = append(f.windows, p)
		_, _ = w.Write([]byte(`{"status":"success","transactions":[
		 {"symbol":"GUJVICTORY","applicationNumber":"KAS0000000000001","allotedQuantity":98,"price":152,"panNumber":"ABCPE1234F"},
		 {"symbol":"GUJVICTORY","applicationNumber":"OTHER0000000009","allotedQuantity":98,"price":152,"panNumber":"ZZZPZ9999Z"}]}`))
	case strings.HasSuffix(p, "/v1/logout"):
		_, _ = w.Write([]byte(`{"status":"success"}`))
	default:
		w.WriteHeader(404)
	}
}

type fakeStore struct {
	lastTo, lastRun, oldest *time.Time
	saved                   map[string]int64
	savedTo                 *time.Time
}

func (f *fakeStore) JobState(context.Context) (*time.Time, *time.Time, error) {
	return f.lastTo, f.lastRun, nil
}
func (f *fakeStore) OldestOpen(context.Context) (*time.Time, error) { return f.oldest, nil }
func (f *fakeStore) Claim(_ context.Context, now time.Time) (bool, error) {
	f.lastRun = &now
	return true, nil
}
func (f *fakeStore) SaveLastTo(_ context.Context, to time.Time) error { f.savedTo = &to; return nil }
func (f *fakeStore) ApplyAllotment(_ context.Context, _, n string, q int64, _ *int64, _ time.Time) (bool, error) {
	if n != "KAS0000000000001" {
		return false, nil
	}
	if f.saved == nil {
		f.saved = map[string]int64{}
	}
	f.saved[n] = q
	return true, nil
}

type harness struct {
	nse            *fakeNSE
	store          *fakeStore
	d              deps
	stdout, stderr *bytes.Buffer
	opens          int
}

func newHarness(t *testing.T, loginOK bool) *harness {
	t.Helper()
	nse := &fakeNSE{loginOK: loginOK}
	srv := httptest.NewServer(nse)
	t.Cleanup(srv.Close)
	oldest := testNow.Add(-72 * time.Hour)
	h := &harness{nse: nse, store: &fakeStore{oldest: &oldest}, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	h.d = deps{
		stdin: strings.NewReader(""), stdout: h.stdout, stderr: h.stderr,
		now: func() time.Time { return testNow }, failuresPath: filepath.Join(t.TempDir(), nseguard.FailuresFile),
		loadEIPO: func() (*config.EIPOSettings, error) {
			s, err := config.EIPOFromLookup(func(n string) (string, bool) {
				v, ok := map[string]string{"EIPO_ENV": "production", "NSE_MEMBER": "90009",
					"NSE_LOGIN_ID": "ALLOTUSER", "NSE_PASSWORD": nsePassword}[n]
				return v, ok
			})
			if err == nil {
				s.BaseURL = srv.URL + "/eipo"
			}
			return s, err
		},
		loadDB: func() (*config.Secret, error) {
			return config.AppDBFromLookup(func(n string) (string, bool) {
				return "postgresql://ipo_app.ref:" + dbPassword + "@db.example.invalid:5432/postgres", n == "DATABASE_APP_URL"
			})
		},
		openStore: func(context.Context, string) (apply.JobStore, func(), error) {
			h.opens++
			return h.store, func() {}, nil
		},
		clientOpts: []eipo.Option{eipo.WithMinInterval(0)},
	}
	return h
}

func (h *harness) run(args ...string) int { return run(args, h.d) }
func (h *harness) out() string            { return h.stdout.String() + h.stderr.String() }

func noSecrets(t *testing.T, s string) {
	t.Helper()
	for _, bad := range []string{nsePassword, dbPassword, "db.example.invalid", "ALLOTUSER", "ABCPE1234F", "ZZZPZ9999Z", "OTHER0000000009"} {
		if strings.Contains(s, bad) {
			t.Fatalf("output leaks %q:\n%s", bad, s)
		}
	}
}

func TestRunSavesOursOnce(t *testing.T) {
	h := newHarness(t, true)
	if code := h.run("--yes"); code != 0 {
		t.Fatalf("exit %d\n%s", code, h.out())
	}
	if len(h.nse.windows) != 1 || h.store.saved["KAS0000000000001"] != 98 || len(h.store.saved) != 1 {
		t.Fatalf("%v %v", h.nse.windows, h.store.saved)
	}
	// Path: dd-MM-yyyy HH:mm:ss IST, space = %20.
	if want := "/allotment/09-12-2026%2018:00:00/12-12-2026%2018:00:00"; !strings.HasSuffix(h.nse.windows[0], want) {
		t.Fatalf("path %s", h.nse.windows[0])
	}
	if h.store.savedTo == nil || !h.store.savedTo.Equal(testNow) || !strings.Contains(h.out(), "hamari 1 (allotted 1), baaki 1") {
		t.Fatal(h.out())
	}
	noSecrets(t, h.out())

	// 15 min ke andar dobara: NSE nahi.
	h2 := newHarness(t, true)
	run := testNow.Add(-5 * time.Minute)
	h2.store.lastRun = &run
	if code := h2.run("--yes"); code != 0 || h2.nse.logins != 0 || len(h2.nse.windows) != 0 || !strings.Contains(h2.out(), "NSE call nahi") {
		t.Fatalf("exit %d logins %d\n%s", code, h2.nse.logins, h2.out())
	}
}

func TestNothingOpenMeansNoNSE(t *testing.T) {
	h := newHarness(t, true)
	h.store.oldest = nil
	if code := h.run("--yes"); code != 0 || h.nse.logins != 0 {
		t.Fatalf("exit %d logins %d", code, h.nse.logins)
	}
}

func TestDryRunSavesNothing(t *testing.T) {
	h := newHarness(t, true)
	if code := h.run("--yes", "--dry-run"); code != 0 || len(h.nse.windows) != 1 || len(h.store.saved) != 0 || h.store.savedTo != nil || h.store.lastRun == nil {
		t.Fatalf("exit %d\n%s", code, h.out())
	}
}

func TestGuards(t *testing.T) {
	h := newHarness(t, true)
	if code := h.run(); code != 2 || h.nse.logins != 0 { // bina terminal, bina --yes
		t.Fatalf("exit %d", code)
	}
	h = newHarness(t, false)
	if code := h.run("--yes"); code != 2 || h.nse.logins != 1 || len(h.nse.windows) != 0 {
		t.Fatalf("bad login: exit %d\n%s", code, h.out())
	}
	noSecrets(t, h.out())
	// Doosra failed login: counter 2 par, ab login hi nahi.
	h.store.lastRun = nil
	h.run("--yes")
	h.store.lastRun = nil
	logins := h.nse.logins
	if code := h.run("--yes"); code != 2 || h.nse.logins != logins {
		t.Fatalf("login after 2 failures: exit %d", code)
	}
	h = newHarness(t, true)
	h.d.openStore = func(context.Context, string) (apply.JobStore, func(), error) {
		return nil, nil, errors.New("dial tcp db.example.invalid ipo_app.ref:" + dbPassword)
	}
	if code := h.run("--yes"); code != 1 || h.nse.logins != 0 {
		t.Fatalf("db failure: exit %d", code)
	}
	noSecrets(t, h.out())
	h.d.loadEIPO = func() (*config.EIPOSettings, error) { return nil, nil }
	if code := h.run("--yes"); code != 2 {
		t.Fatal("no eipo config")
	}
	if code := h.run("extra"); code != 2 {
		t.Fatal("args")
	}
}
