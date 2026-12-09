package eipo

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

const password = "Zcs@44556677"

// fakeClock: samay sirf Sleep se aage badhta hai. Har intezaar yaad rehta hai.
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	f.waits = append(f.waits, d)
	f.now = f.now.Add(d)
	f.mu.Unlock()
	return ctx.Err()
}

// fakeNSE: path -> handler. Har request ginta hai.
type fakeNSE struct {
	mu     sync.Mutex
	counts map[string]int
	routes map[string]func(w http.ResponseWriter, r *http.Request, n int)
}

func (f *fakeNSE) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	for path, h := range f.routes {
		if strings.HasPrefix(r.URL.Path, "/eipo"+path) {
			f.mu.Lock()
			f.counts[path]++
			n := f.counts[path]
			f.mu.Unlock()
			h(w, r, n)
			return
		}
	}
	http.Error(w, "anjaani request "+r.URL.Path, http.StatusTeapot)
}

func (f *fakeNSE) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[path]
}

func settings(baseURL string) *config.EIPOSettings {
	s, err := config.EIPOFromLookup(func(name string) (string, bool) {
		v, ok := map[string]string{
			"EIPO_ENV": "uat", "NSE_MEMBER": "M0001", "NSE_LOGIN_ID": "U0001", "NSE_PASSWORD": password,
		}[name]
		return v, ok
	})
	if err != nil {
		panic(err)
	}
	s.BaseURL = baseURL // test server http hai; config ki https jaanch yahan nahi
	return s
}

func newClient(t *testing.T, routes map[string]func(http.ResponseWriter, *http.Request, int), opts ...Option) (*Client, *fakeNSE, *fakeClock) {
	t.Helper()
	nse := &fakeNSE{counts: map[string]int{}, routes: routes}
	srv := httptest.NewServer(nse)
	t.Cleanup(srv.Close)
	clock := &fakeClock{now: time.Date(2026, 12, 8, 10, 0, 0, 0, IST)}
	c, err := New(settings(srv.URL+"/eipo"), append([]Option{WithClock(clock)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c, nse, clock
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func loginOK(tokens ...string) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, _ *http.Request, n int) {
		writeJSON(w, map[string]any{"status": "success", "token": tokens[min(n, len(tokens))-1],
			"currentTime": "08-12-2026 10:00:00"})
	}
}

func masterOK(rows ...map[string]any) func(http.ResponseWriter, *http.Request, int) {
	// Handler ek saath kai requests me chalta hai: rows sirf yahan (ek baar) badlo, handler me nahi.
	if rows == nil {
		rows = []map[string]any{}
	}
	return func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, map[string]any{"status": "success", "data": rows})
	}
}

func status(code int) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(code) }
}

func assertNoSecret(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("error chahiye tha")
	}
	for _, s := range []string{password, "nseindia", "127.0.0.1", "Basic "} {
		if strings.Contains(err.Error(), s) {
			t.Fatalf("error me %q hai: %v", s, err)
		}
	}
}

func TestLoginThenMasterUsesAccessToken(t *testing.T) {
	var loginBody map[string]string
	var masterHeader http.Header
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": func(w http.ResponseWriter, r *http.Request, n int) {
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" ||
				r.Header.Get("User-Agent") != "ipo-kasauti/0.1" {
				t.Errorf("login request: %s %v", r.Method, r.Header)
			}
			_ = json.NewDecoder(r.Body).Decode(&loginBody)
			loginOK("abc")(w, r, n)
		},
		"/v1/ipomaster": func(w http.ResponseWriter, r *http.Request, n int) {
			masterHeader = r.Header.Clone()
			masterOK(map[string]any{"symbol": "TESTIPO", "lotSize": 40})(w, r, n)
		},
	})
	rows, err := c.IPOMaster(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Symbol != "TESTIPO" || !strings.Contains(string(rows[0].Raw), `"TESTIPO"`) {
		t.Fatalf("rows = %+v", rows)
	}
	want := map[string]string{"member": "M0001", "loginId": "U0001", "password": password}
	if fmt.Sprint(loginBody) != fmt.Sprint(want) {
		t.Fatalf("login body = %v", loginBody)
	}
	if masterHeader.Get("Access-Token") != "abc" || masterHeader.Get("Authorization") != "" ||
		masterHeader.Get("User-Agent") != UserAgent || masterHeader.Get("Content-Type") != "application/json" {
		t.Fatalf("ipomaster headers = %v", masterHeader)
	}
}

func TestFailedLoginIsAuthErrorAndNeverRetried(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "Invalid password"})
		},
	})
	_, err := c.IPOMaster(context.Background())
	if !errors.Is(err, ErrAuth) || !errors.Is(err, ErrEIPO) || !strings.Contains(err.Error(), "Invalid password") {
		t.Fatalf("err = %v", err)
	}
	assertNoSecret(t, err)
	if n := nse.count("/v1/login"); n != 1 {
		t.Fatalf("login %d baar hua, 1 chahiye", n)
	}
}

func TestPasswordExpired(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "passwordExpired"})
		},
	})
	_, err := c.IPOMaster(context.Background())
	if !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "expire") {
		t.Fatalf("err = %v", err)
	}
	if nse.count("/v1/login") != 1 {
		t.Fatal("passwordExpired par retry hua")
	}
}

func TestLogin403HintsAtWhitelist(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){"/v1/login": status(403)})
	_, err := c.IPOMaster(context.Background())
	if !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "IP whitelist") {
		t.Fatalf("err = %v", err)
	}
	if nse.count("/v1/login") != 1 {
		t.Fatal("403 par retry hua")
	}
}

func TestExpiredTokenReloginsOnce(t *testing.T) {
	var tokens []string
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1", "t2"),
		"/v1/ipomaster": func(w http.ResponseWriter, r *http.Request, n int) {
			tokens = append(tokens, r.Header.Get("Access-Token"))
			if n == 1 {
				w.WriteHeader(401)
				return
			}
			masterOK()(w, r, n)
		},
	})
	rows, err := c.IPOMaster(context.Background())
	if err != nil || len(rows) != 0 || rows == nil {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if strings.Join(tokens, ",") != "t1,t2" || nse.count("/v1/login") != 2 {
		t.Fatalf("tokens=%v logins=%d", tokens, nse.count("/v1/login"))
	}
}

func TestRepeated401StopsAfterOneRelogin(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("t1", "t2"),
		"/v1/ipomaster": status(401),
	})
	_, err := c.IPOMaster(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") || errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v", err)
	}
	if nse.count("/v1/login") != 2 || nse.count("/v1/ipomaster") != 2 {
		t.Fatalf("logins=%d master=%d", nse.count("/v1/login"), nse.count("/v1/ipomaster"))
	}
	// teesra login kabhi nahi: request jaaye bina ErrAuth
	_, err = c.IPOMaster(context.Background())
	if !errors.Is(err, ErrAuth) || nse.count("/v1/login") != 2 {
		t.Fatalf("teesra login: err=%v logins=%d", err, nse.count("/v1/login"))
	}
}

func TestLoginObserverSeesOnlyNSEDecisions(t *testing.T) {
	var seen []bool
	obs := WithLoginObserver(func(ok bool) { seen = append(seen, ok) })

	// success, phir 401 -> re-login fail
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": func(w http.ResponseWriter, r *http.Request, n int) {
			if n == 1 {
				loginOK("t1")(w, r, n)
				return
			}
			writeJSON(w, map[string]any{"status": "failed", "reason": "Invalid"})
		},
		"/v1/ipomaster": status(401),
	}, obs)
	_, _ = c.IPOMaster(context.Background())
	_, _ = c.IPOMaster(context.Background()) // client ki apni 2-login seema: gina nahi jaata
	if fmt.Sprint(seen) != "[true false]" {
		t.Fatalf("seen = %v", seen)
	}

	// 403 = fail; 500 aur network error = koi faisla nahi
	seen = nil
	c, _, _ = newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){"/v1/login": status(403)}, obs)
	_ = c.Login(context.Background())
	c, _, _ = newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){"/v1/login": status(500)}, obs)
	_ = c.Login(context.Background())
	c, _ = New(settings("https://uat-ipo.nseindia.com/eipo"), obs, WithClock(&fakeClock{}),
		WithHTTPClient(&http.Client{Transport: failingTransport{}}))
	_ = c.Login(context.Background())
	if fmt.Sprint(seen) != "[false]" {
		t.Fatalf("seen = %v", seen)
	}
}

func TestConcurrentCallsLoginOnce(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("t1"),
		"/v1/ipomaster": masterOK(),
	})
	var wg sync.WaitGroup
	var failed atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.IPOMaster(context.Background()); err != nil {
				failed.Add(1)
			}
		}()
	}
	wg.Wait()
	if failed.Load() != 0 || nse.count("/v1/login") != 1 || nse.count("/v1/ipomaster") != 8 {
		t.Fatalf("failed=%d logins=%d", failed.Load(), nse.count("/v1/login"))
	}
}

func TestNoRecordsIsEmptyNotError(t *testing.T) {
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1"),
		"/v1/ipomaster": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "No Records Found"})
		},
		"/mktdata/v1/demand/": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"symbol": "X", "status": "failed", "reason": "No Records Found"})
		},
	})
	rows, err := c.IPOMaster(context.Background())
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	d, err := c.Demand(context.Background(), "X")
	if err != nil || d == nil || len(d) != 0 {
		t.Fatalf("demand=%v err=%v", d, err)
	}
}

func TestFailedStatusIsError(t *testing.T) {
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1"),
		"/v1/ipomaster": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "System error"})
		},
	})
	_, err := c.IPOMaster(context.Background())
	if err == nil || !strings.Contains(err.Error(), "System error") || errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v", err)
	}
}

func TestRateLimited(t *testing.T) {
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("t1"),
		"/v1/ipomaster": status(429),
	})
	if _, err := c.IPOMaster(context.Background()); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v", err)
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	return nil, fmt.Errorf("dial %s failed, body %s, password=%s", r.URL, body, password)
}

func TestNetworkErrorHasNoURLOrSecret(t *testing.T) {
	c, err := New(&config.EIPOSettings{Env: "uat", BaseURL: "https://uat-ipo.nseindia.com/eipo",
		Credentials: settings("x").Credentials},
		WithHTTPClient(&http.Client{Transport: failingTransport{}}), WithClock(&fakeClock{}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.IPOMaster(context.Background())
	assertNoSecret(t, err)
	if !strings.Contains(err.Error(), "network error") || errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v", err)
	}
	_, err = c.Catwise(context.Background(), "X")
	assertNoSecret(t, err)
}

func TestRedirectIsNotFollowed(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1"),
		"/v1/ipomaster": func(w http.ResponseWriter, r *http.Request, _ int) {
			http.Redirect(w, r, "/eipo/v1/elsewhere", http.StatusFound)
		},
		"/v1/elsewhere": masterOK(),
	})
	_, err := c.IPOMaster(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") || nse.count("/v1/elsewhere") != 0 {
		t.Fatalf("err=%v elsewhere=%d", err, nse.count("/v1/elsewhere"))
	}
}

func TestQueryUsesExactBasicAuthAndEncodesSymbol(t *testing.T) {
	var uri string
	var hdr http.Header
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/mktdata/v1/catwise/": func(w http.ResponseWriter, r *http.Request, _ int) {
			uri, hdr = r.RequestURI, r.Header.Clone()
			writeJSON(w, map[string]any{"symbol": "A&B", "status": "success", "demand": []map[string]any{
				{"category": "RETAIL", "subCategory": "IND", "quantity": 500, "bidCount": "5"},
				{"category": "QIB", "subcategory": "FII", "quantity": "200", "bidCount": 2},
			}})
		},
	})
	rows, err := c.Catwise(context.Background(), "A&B")
	if err != nil {
		t.Fatal(err)
	}
	if uri != "/eipo/mktdata/v1/catwise/A%26B" {
		t.Fatalf("uri = %s", uri)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("M0001^U0001:"+password))
	if hdr.Get("Authorization") != want || hdr.Get("Access-Token") != "" {
		t.Fatalf("headers = %v", hdr)
	}
	if nse.count("/v1/login") != 0 {
		t.Fatal("query server ke liye login nahi hona chahiye")
	}
	q, _ := rows[0].Quantity.Float()
	if len(rows) != 2 || q != 500 || rows[1].SubCategory != "FII" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestQuery401IsAuthErrorWithoutRetry(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/mktdata/v1/demand/": status(401),
	})
	_, err := c.Demand(context.Background(), "X")
	if !errors.Is(err, ErrAuth) || nse.count("/mktdata/v1/demand/") != 1 {
		t.Fatalf("err=%v calls=%d", err, nse.count("/mktdata/v1/demand/"))
	}
	assertNoSecret(t, err)
}

func TestSegment(t *testing.T) {
	cases := map[string]string{"A&B": "A%26B", "A/B": "A%2FB", "01-12-2026 09:30:00": "01-12-2026%2009%3A30%3A00"}
	for in, want := range cases {
		if got := Segment(in); got != want {
			t.Fatalf("Segment(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestThrottleSpacesCalls(t *testing.T) {
	c, _, clock := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/mktdata/v1/demand/": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "success", "demand": []any{}})
		},
	})
	for range 3 {
		if _, err := c.Demand(context.Background(), "X"); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(clock.waits) != fmt.Sprint([]time.Duration{600 * time.Millisecond, 600 * time.Millisecond}) {
		t.Fatalf("waits = %v", clock.waits)
	}
	// pehle se kaafi samay beet gaya ho to intezaar nahi
	clock.mu.Lock()
	clock.now = clock.now.Add(time.Second)
	clock.mu.Unlock()
	if _, err := c.Demand(context.Background(), "X"); err != nil || len(clock.waits) != 2 {
		t.Fatalf("waits = %v err=%v", clock.waits, err)
	}
}

func TestCloseLogsOutOnce(t *testing.T) {
	var logoutToken string
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("tok"),
		"/v1/ipomaster": masterOK(),
		"/v1/logout": func(w http.ResponseWriter, r *http.Request, _ int) {
			logoutToken = r.Header.Get("Access-Token")
			w.WriteHeader(500) // fail bhi ho to Close nil
		},
	})
	if _, err := c.IPOMaster(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	if nse.count("/v1/logout") != 1 || logoutToken != "tok" {
		t.Fatalf("logouts=%d token=%q", nse.count("/v1/logout"), logoutToken)
	}
	if _, err := c.IPOMaster(context.Background()); err == nil || nse.count("/v1/login") != 1 {
		t.Fatal("Close ke baad call nahi honi chahiye")
	}
}

func TestCloseWithoutLoginSendsNothing(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){"/v1/logout": status(200)})
	_ = c.Close()
	if nse.count("/v1/logout") != 0 {
		t.Fatal("bina login ke logout gaya")
	}
}

func TestHeartbeatRunsUntilStopped(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("t1"),
		"/v1/ipomaster": masterOK(),
		"/v1/heartbeat": func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Header.Get("Access-Token") != "t1" {
				t.Errorf("heartbeat token = %q", r.Header.Get("Access-Token"))
			}
			writeJSON(w, map[string]any{"status": "success"})
		},
		"/v1/logout": status(200),
	}, WithClock(realClock{}), WithMinInterval(0))
	if _, err := c.IPOMaster(context.Background()); err != nil {
		t.Fatal(err)
	}
	stop := c.StartHeartbeat(context.Background(), 5*time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for nse.count("/v1/heartbeat") < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	n := nse.count("/v1/heartbeat")
	if n < 2 {
		t.Fatalf("heartbeats = %d", n)
	}
	time.Sleep(30 * time.Millisecond)
	if nse.count("/v1/heartbeat") != n {
		t.Fatal("stop ke baad bhi heartbeat chala")
	}
	_ = c.Close()
}

// stop() chalti heartbeat ko beech me nahi chhodta: uske poora hone tak rukta hai. Isliye stop ke
// baad server par koi heartbeat nahi aata (CI me pehle kabhi-kabhi aa jaata tha).
func TestHeartbeatStopWaitsForCallInFlight(t *testing.T) {
	inHandler := make(chan struct{}, 1)
	release := make(chan struct{})
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("t1"),
		"/v1/ipomaster": masterOK(),
		"/v1/heartbeat": func(w http.ResponseWriter, _ *http.Request, _ int) {
			select {
			case inHandler <- struct{}{}:
			default:
			}
			<-release
			writeJSON(w, map[string]any{"status": "success"})
		},
		"/v1/logout": status(200),
	}, WithClock(realClock{}), WithMinInterval(0))
	if _, err := c.IPOMaster(context.Background()); err != nil {
		t.Fatal(err)
	}
	stop := c.StartHeartbeat(context.Background(), time.Millisecond)
	<-inHandler
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("stop() chalti heartbeat ke poora hone se pehle laut aaya")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-stopped
	n := nse.count("/v1/heartbeat")
	time.Sleep(30 * time.Millisecond)
	if got := nse.count("/v1/heartbeat"); got != n {
		t.Fatalf("stop ke baad heartbeat: %d -> %d", n, got)
	}
	_ = c.Close()
}

func TestHeartbeatNeverLogsIn(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1"),
	}, WithClock(realClock{}), WithMinInterval(0))
	ctx, cancel := context.WithCancel(context.Background())
	c.StartHeartbeat(ctx, time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	cancel()
	_ = c.Close() // Close bhi heartbeat rokta hai (stop dobara bulana surakshit)
	if nse.count("/v1/login") != 0 {
		t.Fatal("heartbeat ne login kiya")
	}
}

func TestSampleQueryJSONAndAuth(t *testing.T) {
	var method string
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/mktdata/v1/catwise/": func(w http.ResponseWriter, r *http.Request, _ int) {
			method = r.Method
			writeJSON(w, map[string]any{"symbol": "X", "status": "error", "reason": "Invalid request"})
		},
		"/mktdata/v1/demand/": status(401),
	})
	s, err := c.SampleQuery(context.Background(), "catwise", "X")
	if err != nil || method != http.MethodGet || s.Method != http.MethodGet || s.Status != "error" ||
		s.Reason != "Invalid request" || s.HTTPStatus != 200 || !s.JSON || s.Rows != 0 || s.BodyPreview != "" ||
		s.BodyBytes == 0 || !strings.HasPrefix(s.ContentType, "application/json") {
		t.Fatalf("method=%s err=%v s=%+v", method, err, s)
	}
	s, err = c.SampleQuery(context.Background(), "demand", "X")
	if !errors.Is(err, ErrAuth) || s == nil || s.HTTPStatus != 401 {
		t.Fatalf("401: err=%v s=%+v", err, s)
	}
	assertNoSecret(t, err)
	if _, err := c.SampleQuery(context.Background(), "ipomaster", "X"); err == nil {
		t.Fatal("galat kind")
	}
}

// JSON na ho to: Content-Type, lambai, aur chhupaya hua shuruaati hissa.
func TestSampleQueryNonJSONPreviewIsRedacted(t *testing.T) {
	basic := base64.StdEncoding.EncodeToString([]byte("M0001^U0001:" + password))
	html := "<html>\r\n<body>Login U0001 pw " + password + " auth " + basic +
		" token eyJhbGciOiJIUzI1NiJ9abcdefghijklmnop " + strings.Repeat("x", 400) + "</body></html>"
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/mktdata/v1/catwise/": func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			_, _ = w.Write([]byte(html))
		},
		"/mktdata/v1/demand/": func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("Content-Type", "text/plain")
		},
	})
	s, err := c.SampleQuery(context.Background(), "catwise", "X")
	if err != nil || s.JSON || s.ContentType != "text/html; charset=UTF-8" || s.BodyBytes != len(html) {
		t.Fatalf("err=%v s=%+v", err, s)
	}
	if !strings.HasPrefix(s.BodyPreview, "<html>  <body>Login **** pw **** auth **** token ****") ||
		len([]rune(s.BodyPreview)) > PreviewLimit {
		t.Fatalf("preview %q", s.BodyPreview)
	}
	for _, bad := range []string{password, "U0001", basic, "eyJhbGci", "\r", "\n"} {
		if strings.Contains(s.BodyPreview, bad) {
			t.Fatalf("preview me %q", bad)
		}
	}
	s, err = c.SampleQuery(context.Background(), "demand", "X")
	if err != nil || s.BodyBytes != 0 || s.JSON || s.BodyPreview != "" || s.ContentType != "text/plain" {
		t.Fatalf("khaali body: err=%v s=%+v", err, s)
	}
}

func TestHolidaysDocSample(t *testing.T) {
	var gotPath string
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1"),
		"/v1/holidaymaster/": func(w http.ResponseWriter, r *http.Request, _ int) {
			gotPath = r.URL.Path
			// NSE WEB API v1.20.7 p.73 ka sample.
			_, _ = w.Write([]byte(`{"data":[{"date":"31-12-2025","desc":"NEW YEAR","segmentEligibility":["IPO","DEBT","RIGHTS","TENDER"]},
				{"date":"21-02-2026","desc":"TEST","segmentEligibility":["NCB","GB"]}],"status":"success"}`))
		},
	})
	from := time.Date(2025, 12, 21, 0, 0, 0, 0, IST)
	to := time.Date(2026, 4, 1, 23, 0, 0, 0, IST)
	hs, err := c.Holidays(context.Background(), from, to)
	if err != nil || len(hs) != 2 {
		t.Fatalf("%v %v", hs, err)
	}
	if gotPath != "/eipo/v1/holidaymaster/21-12-2025/01-04-2026" || nse.count("/v1/holidaymaster/") != 1 {
		t.Fatalf("path %s", gotPath)
	}
	if string(hs[0].Date) != "31-12-2025" || !hs[0].AppliesToIPO() || hs[1].AppliesToIPO() {
		t.Fatalf("%+v", hs)
	}
}

func TestHolidaysNoRecordsAndFailure(t *testing.T) {
	c, _, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1"),
		"/v1/holidaymaster/": func(w http.ResponseWriter, _ *http.Request, n int) {
			if n == 1 {
				writeJSON(w, map[string]any{"status": "failed", "reason": "No Records Found"})
				return
			}
			w.WriteHeader(500)
		},
	})
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, IST)
	if hs, err := c.Holidays(context.Background(), now, now.AddDate(1, 0, 0)); err != nil || hs == nil || len(hs) != 0 {
		t.Fatalf("no records: %v %v", hs, err)
	}
	if _, err := c.Holidays(context.Background(), now, now.AddDate(1, 0, 0)); err == nil {
		t.Fatal("500 must be an error")
	}
}

func TestEnsureSessionReusesToken(t *testing.T) {
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login":     loginOK("abc"),
		"/v1/ipomaster": masterOK(map[string]any{"symbol": "TESTIPO"}),
	})
	ctx := context.Background()
	if err := c.EnsureSession(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.IPOMaster(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureSession(ctx); err != nil {
		t.Fatal(err)
	}
	if n := nse.count("/v1/login"); n != 1 {
		t.Fatalf("logins = %d, chalu session par naya login nahi chahiye", n)
	}
}

// Khaali 200 = session gira: ek naya login, phir wahi call. Dobara khaali ho to ruk jao.
func TestEmptyOKReloginsOnce(t *testing.T) {
	empty := func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(200) }
	c, nse, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1", "t2"),
		"/v1/ipomaster": func(w http.ResponseWriter, r *http.Request, n int) {
			if n == 1 {
				empty(w, r, n)
				return
			}
			masterOK()(w, r, n)
		},
	})
	if _, err := c.IPOMaster(context.Background()); err != nil || nse.count("/v1/login") != 2 {
		t.Fatalf("err=%v logins=%d", err, nse.count("/v1/login"))
	}

	c, nse, _ = newClient(t, map[string]func(http.ResponseWriter, *http.Request, int){
		"/v1/login": loginOK("t1", "t2"), "/v1/ipomaster": empty,
	})
	_, err := c.IPOMaster(context.Background())
	if err == nil || !strings.Contains(err.Error(), "khaali jawab") || nse.count("/v1/ipomaster") != 2 {
		t.Fatalf("err=%v master=%d", err, nse.count("/v1/ipomaster"))
	}
	if e, _ := diagOf(t, err); e.HTTPStatus != 200 || e.BodyKind != "empty" {
		t.Fatalf("%+v", e)
	}
}
