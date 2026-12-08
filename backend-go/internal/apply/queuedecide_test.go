package apply

import (
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

func istAt(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, eipo.IST)
	if err != nil {
		panic(err)
	}
	return t
}

// GUJVICTORY: bidding 09-12-2026 (Wed) .. 11-12-2026 (Fri), RETAIL 10:00-17:00.
// ACOL: same din, INDIV aakhri din 16:00 tak.
func TestQueueDecision(t *testing.T) {
	guj, acol := master(t, gujJSON), master(t, acolJSON)
	none := nsecal.Holidays{}
	hol10 := nsecal.Holidays{"2026-12-10": true}
	for name, c := range map[string]struct {
		m    *eipo.IPOMaster
		ca   string
		now  string
		h    nsecal.Holidays
		send bool
		for_ string
		code string
	}{
		"upcoming IPO":                   {guj, "RETAIL", "2026-12-07 15:00", none, false, "2026-12-09", ""},
		"upcoming, start par chhutti":    {guj, "RETAIL", "2026-12-08 12:00", nsecal.Holidays{"2026-12-09": true}, false, "2026-12-10", ""},
		"aaj start se pehle":             {guj, "RETAIL", "2026-12-09 08:30", none, false, "2026-12-09", ""},
		"window ke andar":                {guj, "RETAIL", "2026-12-09 11:00", none, true, "", ""},
		"aaj band, kal bacha":            {guj, "RETAIL", "2026-12-09 17:00", none, false, "2026-12-10", ""},
		"aaj band, kal chhutti":          {guj, "RETAIL", "2026-12-09 18:00", hol10, false, "2026-12-11", ""},
		"aaj chhutti (din me)":           {guj, "RETAIL", "2026-12-10 11:00", hol10, false, "2026-12-11", ""},
		"aakhri din samay ke baad":       {guj, "RETAIL", "2026-12-11 17:00", none, false, "", "bidding_closed"},
		"aakhri din lastDayEnd":          {acol, "INDIV", "2026-12-11 16:00", none, false, "", "bidding_closed"},
		"aakhri din lastDayEnd se pehle": {acol, "INDIV", "2026-12-11 15:59", none, true, "", ""},
		"aakhri din subah":               {guj, "RETAIL", "2026-12-11 09:00", none, false, "2026-12-11", ""},
		"close ke baad":                  {guj, "RETAIL", "2026-12-12 10:00", none, false, "", "bidding_closed"},
		"aakhri din chhutti":             {guj, "RETAIL", "2026-12-10 18:00", nsecal.Holidays{"2026-12-11": true}, false, "", "bidding_closed"},
	} {
		t.Run(name, func(t *testing.T) {
			d := QueueDecision(c.m, c.ca, istAt(c.now), c.h)
			got := ""
			if !d.QueuedFor.IsZero() {
				got = nsecal.Key(d.QueuedFor)
			}
			if d.SendNow != c.send || got != c.for_ || d.Code != c.code {
				t.Fatalf("%+v (for %s)", d, got)
			}
		})
	}
}

// Weekend: bidding Fri..Mon ho to Sat/Sun ko queue Monday ke liye.
func TestQueueDecisionWeekend(t *testing.T) {
	m := master(t, gujJSON)
	m.BiddingStartDate, m.BiddingEndDate = "11-12-2026", "14-12-2026"
	for _, now := range []string{"2026-12-11 17:30", "2026-12-12 11:00", "2026-12-13 20:00"} {
		d := QueueDecision(m, "RETAIL", istAt(now), nsecal.Holidays{})
		if d.Code != "" || d.SendNow || nsecal.Key(d.QueuedFor) != "2026-12-14" {
			t.Fatalf("%s: %+v", now, d)
		}
	}
	m.BiddingEndDate = "12-12-2026" // Fri..Sat: Fri ke baad koi working day nahi
	if d := QueueDecision(m, "RETAIL", istAt("2026-12-11 17:30"), nsecal.Holidays{}); d.Code != "bidding_closed" {
		t.Fatalf("%+v", d)
	}
}

func TestSendAt(t *testing.T) {
	acol := master(t, acolJSON)
	if s, ok := SendAt(acol, "INDIV", istAt("2026-12-10 00:00")); !ok || !s.Equal(istAt("2026-12-10 10:01")) {
		t.Fatal(s, ok)
	}
}

// Validate ka purana behaviour waisa hi (window errors bids ke saath).
func TestValidateStillChecksWindow(t *testing.T) {
	m := master(t, gujJSON)
	_, errs := Validate(m, []BidInput{{Quantity: 98, AtCutOff: true}}, istAt("2026-12-08 11:00"), Rules{MaxAmountPaise: 500000 * 100})
	if len(errs) != 1 || errs[0].Code != "bidding_not_started" {
		t.Fatal(errs)
	}
	plan, errs := validateBids(m, []BidInput{{Quantity: 98, AtCutOff: true}}, Rules{MaxAmountPaise: 500000 * 100})
	if len(errs) != 0 || plan.CaCode != "RETAIL" {
		t.Fatal(errs)
	}
}
