package nsecal

import (
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

func ist(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", s, eipo.IST)
	return t
}

func TestWorkingDays(t *testing.T) {
	h := Holidays{"2026-12-25": true} // Friday
	if h.IsWorkingDay(ist("2026-12-25")) || h.IsWorkingDay(ist("2026-12-26")) || !h.IsWorkingDay(ist("2026-12-24")) {
		t.Fatal("working day")
	}
	if d, ok := h.FirstWorkingDay(ist("2026-12-25"), ist("2026-12-31")); !ok || Key(d) != "2026-12-28" {
		t.Fatal(d, ok)
	}
	if _, ok := h.FirstWorkingDay(ist("2026-12-25"), ist("2026-12-27")); ok {
		t.Fatal("sirf chhutti + weekend")
	}
	if d := h.AddWorkingDays(ist("2026-12-24"), 1); Key(d) != "2026-12-28" {
		t.Fatal(d)
	}
	// UTC samay bhi IST din me padha jaata hai (21:00 UTC = agle din 02:30 IST).
	if Key(time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)) != "2026-12-24" {
		t.Fatal("ist")
	}
}
