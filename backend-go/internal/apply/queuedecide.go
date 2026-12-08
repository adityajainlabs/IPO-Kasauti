package apply

import (
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

// SendDelay: bidding din ki category start ke itni der baad sender shuru (NSE ke khulte hi nahi).
const SendDelay = time.Minute

// Decision: abhi bhejo (SendNow), ya QueuedFor din tak queue, ya Code (422) mana.
type Decision struct {
	SendNow   bool
	QueuedFor time.Time // IST aadhi raat; sirf queue par
	Code      string
}

// QueueDecision: bidding din = ipomaster biddingStartDate..biddingEndDate ke working days (h).
// Aaj working day + window khuli = SendNow. Window se pehle = aaj ke liye queue. Window band ya aaj
// chhutti = agle working day (end tak) ke liye queue; aisa din na bache = bidding_closed.
func QueueDecision(m *eipo.IPOMaster, caCode string, now time.Time, h nsecal.Holidays) Decision {
	start, ok1 := eipo.ParseDate(string(m.BiddingStartDate))
	end, ok2 := eipo.ParseDate(string(m.BiddingEndDate))
	if !ok1 || !ok2 {
		return Decision{Code: "ipo_master_incomplete"}
	}
	start, end = nsecal.Day(start), nsecal.Day(end)
	day := nsecal.Day(now)
	if day.After(end) {
		return Decision{Code: "bidding_closed"}
	}
	searchFrom := start
	if !day.Before(start) {
		searchFrom = day.AddDate(0, 0, 1)
		if h.IsWorkingDay(day) {
			from, to, ok := dayWindow(m, caCode, day.Equal(end))
			if !ok {
				return Decision{Code: "ipo_master_incomplete"}
			}
			tod := now.Sub(day)
			switch {
			case tod < from:
				return Decision{QueuedFor: day}
			case tod < to:
				return Decision{SendNow: true}
			}
		}
	}
	next, ok := h.FirstWorkingDay(searchFrom, end)
	if !ok {
		return Decision{Code: "bidding_closed"}
	}
	return Decision{QueuedFor: next}
}

// SendAt: queued application kab bheji ja sakti hai: din + category start + SendDelay.
func SendAt(m *eipo.IPOMaster, caCode string, day time.Time) (time.Time, bool) {
	end, ok := eipo.ParseDate(string(m.BiddingEndDate))
	if !ok {
		return time.Time{}, false
	}
	day = nsecal.Day(day)
	from, _, ok := dayWindow(m, caCode, day.Equal(nsecal.Day(end)))
	if !ok {
		return time.Time{}, false
	}
	return day.Add(from + SendDelay), true
}
