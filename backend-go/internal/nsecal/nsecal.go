// Package nsecal: NSE IPO ke working days. Working day = Saturday/Sunday nahi, aur NSE
// holidaymaster me "IPO" segment wali chhutti nahi. Tareekhein IST me.
package nsecal

import (
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// SEBI T+3: allotment = close ke baad 1 working day, listing = 3.
const (
	AllotmentWorkingDays = 1
	ListingWorkingDays   = 3
)

// Holidays: IPO segment ki chhuttiyan, "2006-01-02" (IST) se.
type Holidays map[string]bool

// Day: t ki IST tareekh (aadhi raat).
func Day(t time.Time) time.Time {
	y, m, d := t.In(eipo.IST).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, eipo.IST)
}

// Key: IST tareekh "YYYY-MM-DD".
func Key(t time.Time) string { return t.In(eipo.IST).Format("2006-01-02") }

// IsWorkingDay: Sat/Sun nahi aur chhutti nahi.
func (h Holidays) IsWorkingDay(d time.Time) bool {
	d = Day(d)
	if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	return !h[Key(d)]
}

// AddWorkingDays: d ke BAAD n-va working day (d khud nahi ginta).
func (h Holidays) AddWorkingDays(d time.Time, n int) time.Time {
	d = Day(d)
	for n > 0 {
		d = d.AddDate(0, 0, 1)
		if h.IsWorkingDay(d) {
			n--
		}
	}
	return d
}

// FirstWorkingDay: from se to tak (dono shaamil) pehla working day. Na mile to ok false.
func (h Holidays) FirstWorkingDay(from, to time.Time) (time.Time, bool) {
	for d, end := Day(from), Day(to); !d.After(end); d = d.AddDate(0, 0, 1) {
		if h.IsWorkingDay(d) {
			return d, true
		}
	}
	return time.Time{}, false
}

// Estimates: close date se (allotment, listing).
func (h Holidays) Estimates(close time.Time) (allot, listing time.Time) {
	return h.AddWorkingDays(close, AllotmentWorkingDays), h.AddWorkingDays(close, ListingWorkingDays)
}
