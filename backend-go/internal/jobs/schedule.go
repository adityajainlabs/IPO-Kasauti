// Package jobs: NSE sync aur allotment, API process ke andar, API ke hi eIPO client/session se.
// Pehle ye ipo-sync/ipo-allotment systemd timers the; har run naya NSE login karta tha aur API ka
// session tod deta tha. Ab poore system me ek hi login.
package jobs

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Slot: IST me ek waqt. Weekdays = sirf Mon-Fri, warna roz.
type Slot struct {
	Hour, Min int
	Weekdays  bool
}

// Schedule: slots ki list (kram zaroori nahi).
type Schedule []Slot

// Next: after ke baad (strictly) pehla slot.
func (s Schedule) Next(after time.Time) time.Time {
	t := after.In(eipo.IST)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, eipo.IST)
	for d := 0; d < 8; d++ {
		date := day.AddDate(0, 0, d)
		wd := date.Weekday()
		var best time.Time
		for _, sl := range s {
			if sl.Weekdays && (wd == time.Saturday || wd == time.Sunday) {
				continue
			}
			at := time.Date(date.Year(), date.Month(), date.Day(), sl.Hour, sl.Min, 0, 0, eipo.IST)
			if at.After(after) && (best.IsZero() || at.Before(best)) {
				best = at
			}
		}
		if !best.IsZero() {
			return best
		}
	}
	return time.Time{} // khaali schedule
}

// SyncSchedule: purane ipo-sync.timer jaisa. Mon-Fri 09:00-17:30 har 30 min aur 18:00; roz 08:00
// aur 20:00 IST.
func SyncSchedule() Schedule {
	s := Schedule{{Hour: 8}, {Hour: 20}, {Hour: 18, Weekdays: true}}
	for h := 9; h <= 17; h++ {
		s = append(s, Slot{Hour: h, Weekdays: true}, Slot{Hour: h, Min: 30, Weekdays: true})
	}
	sort.Slice(s, func(i, j int) bool { return s[i].Hour*60+s[i].Min < s[j].Hour*60+s[j].Min })
	return s
}

// AllotmentSchedule: purane ipo-allotment.timer jaisa. Roz 19:30 aur 21:30 IST.
func AllotmentSchedule() Schedule {
	return Schedule{{Hour: 19, Min: 30}, {Hour: 21, Min: 30}}
}

// Daily: env (JOBS_SYNC_AT / JOBS_ALLOTMENT_AT) ke waqt, roz IST. Khaali = def (code ka default).
func Daily(at []config.JobTime, def Schedule) Schedule {
	if len(at) == 0 {
		return def
	}
	s := make(Schedule, 0, len(at))
	for _, t := range at {
		s = append(s, Slot{Hour: t.Hour, Min: t.Min})
	}
	return s
}

// String: log ke liye, "09:00,18:00" (Mon-Fri wale slot ke aage "wd").
func (s Schedule) String() string {
	parts := make([]string, 0, len(s))
	for _, sl := range s {
		p := fmt.Sprintf("%02d:%02d", sl.Hour, sl.Min)
		if sl.Weekdays {
			p += "wd"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ",")
}
