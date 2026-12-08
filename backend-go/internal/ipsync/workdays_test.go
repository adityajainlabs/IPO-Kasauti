package ipsync

import (
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

func ist(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, eipo.IST)
	if err != nil {
		panic(err)
	}
	return t
}

func hol(date string, segs ...string) eipo.Holiday {
	h := eipo.Holiday{Date: eipo.Text(ist(date).Format(eipo.DateLayout)), Desc: "x"}
	for _, s := range segs {
		h.Segments = append(h.Segments, eipo.Text(s))
	}
	return h
}

func TestEstimates(t *testing.T) {
	// 2026-12-11 Friday. 2026-12-14 Monday.
	for _, c := range []struct {
		name, close    string
		holidays       []eipo.Holiday
		allot, listing string
	}{
		{"friday close", "2026-12-11", nil, "2026-12-14", "2026-12-16"},
		{"saturday close", "2026-12-12", nil, "2026-12-14", "2026-12-16"},
		{"sunday close", "2026-12-13", nil, "2026-12-14", "2026-12-16"},
		{"T+1 holiday", "2026-12-11", []eipo.Holiday{hol("2026-12-14", "IPO", "DEBT")}, "2026-12-15", "2026-12-17"},
		{"holiday on close day", "2026-12-09", []eipo.Holiday{hol("2026-12-09", "IPO")}, "2026-12-10", "2026-12-14"},
		{"listing holiday", "2026-12-08", []eipo.Holiday{hol("2026-12-11", "IPO")}, "2026-12-09", "2026-12-14"},
		{"DEBT-only holiday counts as working", "2026-12-11", []eipo.Holiday{hol("2026-12-14", "DEBT", "NCB")}, "2026-12-14", "2026-12-16"},
		{"lowercase segment", "2026-12-11", []eipo.Holiday{hol("2026-12-14", " ipo ")}, "2026-12-15", "2026-12-17"},
		{"year end", "2026-12-31", []eipo.Holiday{hol("2027-01-01", "IPO")}, "2027-01-04", "2027-01-06"},
		{"two holidays in a row", "2026-12-11", []eipo.Holiday{hol("2026-12-14", "IPO"), hol("2026-12-15", "IPO")}, "2026-12-16", "2026-12-18"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := HolidaysFrom(c.holidays)
			a, l := h.Estimates(ist(c.close))
			if DateString(a) != c.allot || DateString(l) != c.listing {
				t.Fatalf("got %s / %s, want %s / %s", DateString(a), DateString(l), c.allot, c.listing)
			}
		})
	}
}

func TestHolidaysFromSkipsBadDates(t *testing.T) {
	h := HolidaysFrom([]eipo.Holiday{{Date: "31-02-2026", Segments: []eipo.Text{"IPO"}}, {Date: "", Segments: []eipo.Text{"IPO"}}, hol("2026-12-25", "IPO")})
	if len(h) != 1 || !h["2026-12-25"] {
		t.Fatalf("%v", h)
	}
	if h.IsWorkingDay(ist("2026-12-25")) || !h.IsWorkingDay(ist("2026-12-24")) || h.IsWorkingDay(ist("2026-12-26")) {
		t.Fatal("working day")
	}
}
