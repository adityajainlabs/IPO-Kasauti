package nseguard

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

var now = time.Date(2026, 12, 8, 15, 0, 0, 0, eipo.IST)

func TestMaskID(t *testing.T) {
	cases := map[string]string{"": "****", "A": "A****", "AB": "A****B", "TESTUSER01": "T****1"}
	for in, want := range cases {
		if got := MaskID(in); got != want {
			t.Fatalf("MaskID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCounter(t *testing.T) {
	path := filepath.Join(t.TempDir(), FailuresFile)
	if n, err := RecentFailures(path, now); n != 0 || err != nil {
		t.Fatalf("file nahi: %d %v", n, err)
	}
	_ = RecordFailure(path, now.Add(-25*time.Hour)) // purana, nahi ginta
	_ = RecordFailure(path, now.Add(-time.Hour))
	if n, _ := RecentFailures(path, now); n != 1 {
		t.Fatalf("n = %d", n)
	}
	var stderr bytes.Buffer
	if _, ok := AllowLogin(path, now, &stderr); !ok {
		t.Fatal("1 failure par login hona chahiye")
	}
	_ = RecordFailure(path, now)
	if n, ok := AllowLogin(path, now, &stderr); ok || n != 2 || !strings.Contains(stderr.String(), "--reset-failures") {
		t.Fatalf("2 par rukna chahiye: n=%d ok=%v", n, ok)
	}
	_ = ClearFailures(path)
	if n, _ := RecentFailures(path, now); n != 0 {
		t.Fatal("clear ke baad 0")
	}
	_ = os.WriteFile(path, []byte("kal subah\n"), 0o600)
	if n, _ := RecentFailures(path, now); n != 1 {
		t.Fatal("na padhi line failure ginni chahiye")
	}
}

func TestObserver(t *testing.T) {
	// Observer eipo option deta hai; seedha counter functions se hi kaam karta hai
	path := filepath.Join(t.TempDir(), FailuresFile)
	if Observer(path, func() time.Time { return now }, &bytes.Buffer{}) == nil {
		t.Fatal("option nil")
	}
}

func TestConfirm(t *testing.T) {
	var out, errb bytes.Buffer
	if !Confirm(strings.NewReader(""), false, true, &out, &errb) {
		t.Fatal("--yes = haan")
	}
	if Confirm(strings.NewReader("yes\n"), false, false, &out, &errb) || !strings.Contains(errb.String(), "--yes") {
		t.Fatal("bina terminal ke mana")
	}
	for in, want := range map[string]bool{"yes\n": true, " YES \n": true, "y\n": false, "no\n": false, "": false} {
		if got := Confirm(strings.NewReader(in), true, false, &out, &errb); got != want {
			t.Fatalf("%q -> %v", in, got)
		}
	}
}

func TestPrintTargetHidesSecrets(t *testing.T) {
	s, _ := config.EIPOFromLookup(func(n string) (string, bool) {
		v, ok := map[string]string{"EIPO_ENV": "production", "NSE_MEMBER": "90009",
			"NSE_LOGIN_ID": "PROBE", "NSE_PASSWORD": "Secret-123"}[n]
		return v, ok
	})
	var out bytes.Buffer
	PrintTarget(&out, s, 1)
	o := out.String()
	if !strings.Contains(o, "PRODUCTION") || !strings.Contains(o, "P****E") || strings.Contains(o, "Secret-123") ||
		strings.Contains(o, "PROBE") {
		t.Fatal(o)
	}
}

func TestGateRefusesAfterTwoFailures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "failures")
	t0 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	defer srv.Close()
	s := &config.EIPOSettings{BaseURL: srv.URL}
	for range 2 {
		if err := RecordFailure(path, t0); err != nil {
			t.Fatal(err)
		}
	}
	c, err := eipo.New(s, Gate(path, func() time.Time { return t0 }), eipo.WithMinInterval(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Login(context.Background()); !errors.Is(err, eipo.ErrAuth) || hits != 0 {
		t.Fatalf("err=%v hits=%d", err, hits)
	}
	// 24 ghante baad phir chalne do (server 500 deta hai, par request gayi).
	later := t0.Add(25 * time.Hour)
	c, _ = eipo.New(s, Gate(path, func() time.Time { return later }), eipo.WithMinInterval(0))
	_ = c.Login(context.Background())
	if hits != 1 {
		t.Fatalf("hits=%d", hits)
	}
}
