package apply

import (
	"context"
	"errors"
	"strings"
	"testing"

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
