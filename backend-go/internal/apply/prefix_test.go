package apply

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func strp(s string) *string { return &s }

// IPO ka override prefix; na ho to default (Service.Prefix).
func TestSubmitUsesIPOPrefixOverride(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, _ := newService(t, nse)
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil || r.App.Number != "KAS0000000000001" {
		t.Fatalf("default: %v %+v", err, r)
	}
	ref := st.ipos[ipoID]
	ref.Prefix = strp("AB")
	st.ipos[ipoID] = ref
	r, err = s.Submit(context.Background(), bob, "key-00000002", bodyWithPAN("ABCPF1234G"))
	if err != nil {
		t.Fatal(err)
	}
	if r.App.Number != "AB00000000000002" || nse.last.Load().ApplicationNumber != "AB00000000000002" {
		t.Fatalf("override: %s", r.App.Number)
	}
}

func bodyWithPAN(pan string) ApplyBody {
	b := body()
	b.Investor.PAN = pan
	return b
}

// Galat prefix (DB check ke bawajood) ya khaali default: NSE/DB se pehle saaf 500.
func TestSubmitBadPrefixFailsBeforeNSE(t *testing.T) {
	for name, set := range map[string]func(*Service, *fakeStore){
		"override lowercase": func(_ *Service, st *fakeStore) {
			r := st.ipos[ipoID]
			r.Prefix = strp("ab")
			st.ipos[ipoID] = r
		},
		"override too long": func(_ *Service, st *fakeStore) {
			r := st.ipos[ipoID]
			r.Prefix = strp("ABCDE")
			st.ipos[ipoID] = r
		},
		"no default": func(s *Service, _ *fakeStore) { s.Prefix = "" },
	} {
		t.Run(name, func(t *testing.T) {
			nse := &fakeNSE{addFn: success}
			s, st, logs := newService(t, nse)
			set(s, st)
			_, err := s.Submit(context.Background(), alice, "key-00000001", body())
			if apiCode(err) != "application_number_unavailable" || nse.adds.Load() != 0 || len(st.apps) != 0 {
				t.Fatalf("%v adds=%d apps=%d", err, nse.adds.Load(), len(st.apps))
			}
			if !strings.Contains(logs.String(), "application number unavailable") {
				t.Fatal(logs.String())
			}
		})
	}
}

// 16 ki seema: sequence itna bada ki prefix + digits 16 se lamba ho = saaf 500, NSE ko kuch nahi.
func TestSubmitNumberTooLong(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, _ := newService(t, nse)
	r := st.ipos[ipoID]
	r.Prefix = strp("ABCD")
	st.ipos[ipoID] = r
	st.seq = 999_999_999_999 // agla 1e12: 4 + 13 = 17
	_, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if apiCode(err) != "application_number_unavailable" || nse.adds.Load() != 0 {
		t.Fatalf("%v adds=%d", err, nse.adds.Load())
	}
}

func TestApplicationNumberWidth(t *testing.T) {
	for _, c := range []struct {
		prefix string
		seq    int64
		want   string
	}{
		{"A", 1, "A000000000000001"},
		{"ABCD", 999_999_999_999, "ABCD999999999999"},
		{"KAS", 42, "KAS0000000000042"},
	} {
		if got, err := applicationNumber(c.prefix, c.seq); err != nil || got != c.want || len(got) != NumberWidth {
			t.Fatalf("%s %d: %q %v", c.prefix, c.seq, got, err)
		}
	}
	for _, c := range []struct {
		prefix string
		seq    int64
	}{{"ABCD", 1_000_000_000_000}, {"A", 1e15}, {"ABCDE", 1}, {"ab", 1}, {"", 1}, {"A1", 1}, {"KAS", 0}} {
		if _, err := applicationNumber(c.prefix, c.seq); !errors.Is(err, ErrNumberUnavailable) {
			t.Fatalf("%q %d: %v", c.prefix, c.seq, err)
		}
	}
}
