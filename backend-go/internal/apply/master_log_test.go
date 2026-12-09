package apply

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// failFetch: NSE ipomaster hamesha isi error se fail.
type failFetch struct{ err error }

func (f failFetch) IPOMaster(context.Context) ([]eipo.IPOMaster, error) { return nil, f.err }

func TestLiveMastersKeepsCause(t *testing.T) {
	cause := &eipo.Error{Op: "login", Msg: "login seema poori (6), ruk rahe hain", Kind: eipo.ErrAuth}
	l := &LiveMasters{Fetch: failFetch{cause}}
	_, err := l.Get(context.Background(), "GUJVICTORY")
	var e *eipo.Error
	if !errors.Is(err, ErrMasterUnavailable) || !errors.As(err, &e) || !errors.Is(err, eipo.ErrAuth) {
		t.Fatalf("cause lost: %v", err)
	}
}

func TestNseErrFields(t *testing.T) {
	got := nseErr(&eipo.Error{Op: "ipomaster", Msg: "HTTP 401 (naye login ke baad bhi)"})
	if len(got) != 4 || got[1] != "eIPO ipomaster: HTTP 401 (naye login ke baad bhi)" || got[3] != false {
		t.Fatalf("%v", got)
	}
	// Anjaan error: text kabhi nahi, sirf type (usme kuch bhi ho sakta hai).
	secret := errors.New("dial https://x?password=Secret#1")
	got = nseErr(errors.Join(ErrMasterUnavailable, secret))
	if len(got) != 2 || got[0] != "error_type" || strings.Contains(got[1].(string), "Secret") {
		t.Fatalf("%v", got)
	}
}

func TestSubmitLogsNSEErrorOn503(t *testing.T) {
	s, _, logs := newService(t, &fakeNSE{addFn: success})
	s.Masters = &LiveMasters{Fetch: failFetch{&eipo.Error{Op: "login", Msg: "login seema poori (6), ruk rahe hain", Kind: eipo.ErrAuth}}}
	_, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if apiCode(err) != "service_unavailable" {
		t.Fatalf("code %q (%v)", apiCode(err), err)
	}
	out := logs.String()
	if !strings.Contains(out, "apply: ipomaster unavailable") || !strings.Contains(out, "login seema poori") {
		t.Fatalf("NSE error not logged:\n%s", out)
	}
	for _, leak := range []string{"ABCPE1234F", alice.Email} {
		if strings.Contains(out, leak) {
			t.Fatalf("log leaks %q:\n%s", leak, out)
		}
	}
}

func TestQueueTickLogsNSEError(t *testing.T) {
	s, _, logs := newService(t, &fakeNSE{addFn: success})
	s.Masters = &LiveMasters{Fetch: failFetch{&eipo.Error{Op: "ipomaster", Msg: "HTTP 503"}}}
	if _, err := s.QueueTick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out := logs.String(); !strings.Contains(out, "queue: ipomaster refresh failed") || !strings.Contains(out, "eIPO ipomaster: HTTP 503") {
		t.Fatalf("NSE error not logged:\n%s", out)
	}
}

// Add/fetch ki NSE galti: log aur events me pehchaan (HTTP status, NSE status/reason/code, masked
// body), par PAN/email kabhi nahi. Fetch ki wahi galti 10 min me ek hi event.
func TestUnknownAddAndFetchFailureAreDiagnosable(t *testing.T) {
	nseErrBody := func(op string, code int, reason string) error {
		return &eipo.Error{Op: op, Msg: "HTTP " + reason, Kind: eipo.ErrUnknownOutcome, HTTPStatus: code,
			BodyKind: "object", NSEStatus: "failed", NSEReason: reason, NSECode: "9999", Keys: []string{"reason", "status"},
			Body: `{"pan":"****","reason":"` + reason + `","status":"failed"}`}
	}
	nse := &fakeNSE{addFn: func(*eipo.AddRequest) (*eipo.Transaction, error) { return nil, nseErrBody("add", 503, "Service down") }}
	s, st, logs := newService(t, nse)
	r, err := s.Submit(context.Background(), alice, "key-00000009", body())
	if err != nil || r.App.Status != "pending" {
		t.Fatalf("%v %+v", err, r)
	}
	fetchErr := nseErrBody("fetch", 502, "Bad gateway")
	nse.fetchFn = func() ([]eipo.Transaction, error) { return nil, fetchErr }
	count := func(kind string) int { return strings.Count(strings.Join(st.events, "\n"), kind+" {") }
	at := func(d time.Duration) {
		s.Now = func() time.Time { return openTime.Add(d) }
		_, _ = s.Get(context.Background(), alice, r.App.ID)
	}
	at(1 * time.Minute)
	at(2 * time.Minute) // wahi galti, 10 min ke andar: naya event nahi
	if count("nse.fetch.error") != 1 || nse.fetches.Load() != 2 {
		t.Fatalf("fetch.error events=%d fetches=%d", count("nse.fetch.error"), nse.fetches.Load())
	}
	fetchErr = &eipo.Error{Op: "fetch", Msg: "network error (*net.OpError)", TransportType: "*net.OpError", TransportMsg: "dial tcp: i/o timeout"}
	at(3 * time.Minute) // galti badli: turant naya event
	fetchErr = nseErrBody("fetch", 502, "Bad gateway")
	at(4 * time.Minute)
	at(15 * time.Minute) // wahi, par 10 min baad
	if count("nse.fetch.error") != 4 {
		t.Fatalf("fetch.error events=%d\n%s", count("nse.fetch.error"), strings.Join(st.events, "\n"))
	}

	events := strings.Join(st.events, "\n")
	for _, want := range []string{`nse.add.unknown {`, `"http_status":503`, `"nse_reason":"Service down"`, `"nse_reason_code":"9999"`,
		`"response_keys":"reason,status"`, `"body":"{\"pan\":\"****\",\"reason\":\"Service down\"`,
		`"transport_type":"*net.OpError"`, `"transport_error":"dial tcp: i/o timeout"`} {
		if !strings.Contains(events, want) {
			t.Fatalf("event me %s nahi:\n%s", want, events)
		}
	}
	// http_status column: add 503; aakhri fetch 502 (transport wale par 0 = NULL).
	if st.eventHTTP["nse.add.unknown"] != 503 || st.eventHTTP["nse.fetch.error"] != 502 {
		t.Fatalf("http_status column: %v", st.eventHTTP)
	}
	out := logs.String()
	for _, want := range []string{"eipo add outcome unknown", "eipo fetch failed", "http_status=503", "http_status=502",
		"nse_status=failed", "nse_reason_code=9999", "transport_type=*net.OpError", "body="} {
		if !strings.Contains(out, want) {
			t.Fatalf("log me %q nahi:\n%s", want, out)
		}
	}
	for _, leak := range []string{"ABCPE1234F", alice.Email} {
		if strings.Contains(out, leak) || strings.Contains(events, leak) {
			t.Fatalf("leak %q", leak)
		}
	}
}
