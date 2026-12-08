package main

// Ye tests kabhi NSE se nahi judte: har run ko nakli httptest server ka config milta hai, aur
// config.LoadEIPO (jo .env padhta hai) kabhi nahi bulaya jaata.

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

const testPassword = "Probe-Secret-991"

var testNow = time.Date(2026, 12, 8, 15, 0, 0, 0, eipo.IST)

type fakeNSE struct {
	mu        sync.Mutex
	loginOK   bool
	requests  int
	loginHits int
	queries   []string // "METHOD kind"
}

func (f *fakeNSE) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests++
	ok := f.loginOK
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(r.URL.Path, "/v1/login"):
		f.mu.Lock()
		f.loginHits++
		f.mu.Unlock()
		if ok {
			_, _ = w.Write([]byte(`{"status":"success","token":"tok"}`))
		} else {
			_, _ = w.Write([]byte(`{"status":"failed","reason":"Invalid Login Id/Password"}`))
		}
	case strings.HasSuffix(r.URL.Path, "/v1/ipomaster"):
		_, _ = w.Write([]byte(`{"status":"success","data":[{"symbol":"ABC","name":"ABC Ltd","issueType":"EQUITY",
			"biddingStartDate":"01-12-2026","biddingEndDate":"03-12-2026","minPrice":100,"maxPrice":105}]}`))
	case strings.Contains(r.URL.Path, "/mktdata/v1/"):
		kind := "demand"
		if strings.Contains(r.URL.Path, "/catwise/") {
			kind = "catwise"
		}
		f.mu.Lock()
		f.queries = append(f.queries, r.Method+" "+kind)
		f.mu.Unlock()
		if kind == "catwise" {
			_, _ = w.Write([]byte(`{"symbol":"ABC","status":"error"}`))
		} else {
			_, _ = w.Write([]byte(`{"symbol":"ABC","status":"success","demand":[{"price":100,"absoluteQuantity":5},` +
				`{"price":101,"absoluteQuantity":6},{"price":102,"absoluteQuantity":7}]}`))
		}
	case strings.HasSuffix(r.URL.Path, "/v1/logout"):
		_, _ = w.Write([]byte(`{"status":"success"}`))
	default:
		w.WriteHeader(404)
	}
}

type probe struct {
	nse            *fakeNSE
	deps           deps
	stdout, stderr *bytes.Buffer
}

func newProbe(t *testing.T, loginOK bool) *probe {
	t.Helper()
	nse := &fakeNSE{loginOK: loginOK}
	srv := httptest.NewServer(nse)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	p := &probe{nse: nse, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	p.deps = deps{
		stdin: strings.NewReader(""), stdout: p.stdout, stderr: p.stderr,
		now: func() time.Time { return testNow }, failuresPath: filepath.Join(dir, nseguard.FailuresFile),
		samplesDir: filepath.Join(dir, "eipo_samples"),
		loadEIPO: func() (*config.EIPOSettings, error) {
			s, err := config.EIPOFromLookup(func(name string) (string, bool) {
				v, ok := map[string]string{"EIPO_ENV": "uat", "NSE_MEMBER": "90001",
					"NSE_LOGIN_ID": "TESTUSER01", "NSE_PASSWORD": testPassword}[name]
				return v, ok
			})
			if err == nil {
				s.BaseURL = srv.URL + "/eipo" // nakli server
			}
			return s, err
		},
		clientOpts: []eipo.Option{eipo.WithMinInterval(0)},
	}
	return p
}

func (p *probe) run(args ...string) int { return run(args, p.deps) }

func (p *probe) output() string { return p.stdout.String() + p.stderr.String() }

func (p *probe) failureLines(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(p.deps.failuresPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

func (p *probe) writeFailures(t *testing.T, times ...time.Time) {
	t.Helper()
	var b strings.Builder
	for _, tm := range times {
		b.WriteString(tm.Format(time.RFC3339) + "\n")
	}
	if err := os.WriteFile(p.deps.failuresPath, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestShowsTargetBeforeLoginWithoutSecrets(t *testing.T) {
	p := newProbe(t, true)
	if code := p.run("--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.output())
	}
	out := p.output()
	for _, want := range []string{"/eipo", "environment UAT", "member      90001", "login id    T****1", "login: ok", "ABC"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output me %q nahi:\n%s", want, out)
		}
	}
	if strings.Contains(out, testPassword) || strings.Contains(out, "TESTUSER01") || strings.Contains(strings.ToLower(out), "password") {
		t.Fatalf("output me secret / poori login id / password ki baat:\n%s", out)
	}
	if strings.Index(out, "login id") > strings.Index(out, "login: ok") {
		t.Fatal("target login ke baad dikha")
	}
}

func TestNonInteractiveWithoutYesNeverLogsIn(t *testing.T) {
	p := newProbe(t, true)
	if code := p.run(); code != 2 || p.nse.requests != 0 || !strings.Contains(p.output(), "--yes") {
		t.Fatalf("exit=%d requests=%d\n%s", code, p.nse.requests, p.output())
	}
}

func TestInteractivePromptNeedsYes(t *testing.T) {
	for _, answer := range []string{"no\n", "y\n", "\n", ""} {
		p := newProbe(t, true)
		p.deps.interactive, p.deps.stdin = true, strings.NewReader(answer)
		if code := p.run(); code != 2 || p.nse.requests != 0 {
			t.Fatalf("answer %q: exit=%d requests=%d", answer, code, p.nse.requests)
		}
		if !strings.Contains(p.output(), "Login karein? (yes/no)") {
			t.Fatal("sawaal nahi poochha")
		}
	}
	p := newProbe(t, true)
	p.deps.interactive, p.deps.stdin = true, strings.NewReader(" yes \n")
	if code := p.run(); code != 0 || p.nse.loginHits != 1 {
		t.Fatalf("yes: exit=%d logins=%d\n%s", code, p.nse.loginHits, p.output())
	}
}

func TestFailedLoginsAreCountedAndThenBlocked(t *testing.T) {
	p := newProbe(t, false)
	for i := 1; i <= 2; i++ {
		if code := p.run("--yes"); code != 2 {
			t.Fatalf("run %d: exit %d", i, code)
		}
		if n := len(p.failureLines(t)); n != i {
			t.Fatalf("run %d: counter me %d lines", i, n)
		}
	}
	before := p.nse.requests
	p.stderr.Reset()
	if code := p.run("--yes"); code != 2 || p.nse.requests != before {
		t.Fatalf("teesri baar login hua: exit=%d requests %d -> %d", code, before, p.nse.requests)
	}
	if !strings.Contains(p.stderr.String(), "--reset-failures") || strings.Contains(p.stderr.String(), testPassword) {
		t.Fatalf("message: %s", p.stderr.String())
	}
	if p.nse.loginHits != 2 {
		t.Fatalf("logins = %d", p.nse.loginHits)
	}
}

func TestOldFailuresDoNotBlockAndSuccessClearsCounter(t *testing.T) {
	p := newProbe(t, true)
	p.writeFailures(t, testNow.Add(-25*time.Hour), testNow.Add(-48*time.Hour), testNow.Add(-time.Hour))
	if code := p.run("--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.output())
	}
	if lines := p.failureLines(t); len(lines) != 0 {
		t.Fatalf("success ke baad counter khaali nahi: %v", lines)
	}
}

func TestUnreadableCounterLineCountsAsFailure(t *testing.T) {
	p := newProbe(t, true)
	if err := os.WriteFile(p.deps.failuresPath, []byte("kal subah\n"+testNow.Format(time.RFC3339)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := p.run("--yes"); code != 2 || p.nse.requests != 0 {
		t.Fatalf("exit=%d requests=%d", code, p.nse.requests)
	}
}

func TestResetFailuresClearsWithoutLogin(t *testing.T) {
	p := newProbe(t, true)
	p.writeFailures(t, testNow, testNow)
	if code := p.run("--reset-failures"); code != 0 || p.nse.requests != 0 {
		t.Fatalf("exit=%d requests=%d", code, p.nse.requests)
	}
	if len(p.failureLines(t)) != 0 {
		t.Fatal("counter khaali nahi hua")
	}
	if code := p.run("--yes"); code != 0 {
		t.Fatalf("reset ke baad login nahi chala: %s", p.output())
	}
}

func TestMissingConfigExits2WithoutRequests(t *testing.T) {
	p := newProbe(t, true)
	p.deps.loadEIPO = func() (*config.EIPOSettings, error) { return nil, nil }
	if code := p.run("--yes"); code != 2 || p.nse.requests != 0 {
		t.Fatal("bina config ke 2 chahiye")
	}
	p.deps.loadEIPO = func() (*config.EIPOSettings, error) { return nil, errors.New("NSE_MEMBER chahiye") }
	if code := p.run("--yes"); code != 2 || !strings.Contains(p.output(), "NSE_MEMBER") {
		t.Fatal("config error par 2 chahiye")
	}
}

func TestFailExitCodes(t *testing.T) {
	var buf bytes.Buffer
	if fail(&buf, &eipo.Error{Op: "login", Msg: "x", Kind: eipo.ErrAuth}) != 2 {
		t.Fatal("auth = 2")
	}
	if fail(&buf, &eipo.Error{Op: "ipomaster", Msg: "HTTP 502"}) != 1 || fail(&buf, errors.New("x")) != 1 {
		t.Fatal("baaki = 1")
	}
}

func TestPrintMaster(t *testing.T) {
	var rows []eipo.IPOMaster
	_ = json.Unmarshal([]byte(`[
		{"symbol":"abc","name":"ABC Ltd","issueType":"EQUITY","biddingStartDate":"01-12-2026",
		 "biddingEndDate":"03-12-2026","minPrice":"100","maxPrice":105.5,"lotSize":140,"issueSize":"1,00,000","isin":"INE000000001"},
		{"symbol":"SM","name":"SM Ltd","issueType":"EQUITY","subType":"SME","biddingStartDate":"02-12-2026"},
		{"symbol":"BOND","name":"Bond","issueType":"DEBT","biddingStartDate":"02-12-2026"}]`), &rows)
	var buf bytes.Buffer
	printMaster(&buf, rows)
	out := buf.String()
	for _, want := range []string{
		"ipomaster: 3 rows", "EQUITY/-", "EQUITY/SME", "DEBT/-",
		"ABC            mainboard 01-12-2026 -> 03-12-2026  price 100-105.5  lot 140  issueSize 1,00,000  isin INE000000001",
		"SM             sme       02-12-2026 -> -  price ---  lot -  issueSize -  isin -",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output me %q nahi:\n%s", want, out)
		}
	}
	if strings.Contains(out, "BOND ") {
		t.Fatal("DEBT equity list me aa gaya")
	}
}

func TestSafeName(t *testing.T) {
	if safeName("A&B/../x") != "A_B____x" {
		t.Fatal(safeName("A&B/../x"))
	}
}

func TestSymbolSamples(t *testing.T) {
	p := newProbe(t, true)
	if code := p.run("--yes", "--symbol", "ABC"); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, p.stdout, p.stderr)
	}
	if len(p.nse.queries) != 2 || p.nse.queries[0] != "GET catwise" || p.nse.queries[1] != "GET demand" {
		t.Fatalf("queries %v", p.nse.queries)
	}
	files, _ := filepath.Glob(filepath.Join(p.deps.samplesDir, "*_ABC_*.json"))
	if len(files) != 2 {
		t.Fatalf("files %v", files)
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, bad := range []string{testPassword, "tok", "Authorization", "Basic", "Access-Token"} {
			if strings.Contains(string(b), bad) {
				t.Fatalf("%s me %q", f, bad)
			}
		}
		var s eipo.QuerySample
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		if s.Kind == "demand" && (s.Rows != 3 || len(s.FirstRows) != 2 || s.Status != "success") {
			t.Fatalf("demand sample %+v", s)
		}
		if s.Kind == "catwise" && (s.Status != "error" || s.HTTPStatus != 200 || s.Method != "GET" ||
			s.ContentType != "application/json" || s.BodyBytes == 0) {
			t.Fatalf("catwise sample %+v", s)
		}
	}
	if !strings.Contains(p.stdout.String(), "catwise ABC (GET): HTTP 200, content-type application/json,") {
		t.Fatal(p.stdout.String())
	}
}

func TestMethodFlagRemoved(t *testing.T) {
	p := newProbe(t, true)
	if code := p.run("--yes", "--symbol", "ABC", "--method", "POST"); code != 2 || p.nse.requests != 0 {
		t.Fatalf("exit %d requests %d", code, p.nse.requests)
	}
}
