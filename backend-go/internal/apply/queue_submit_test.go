package apply

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

// GUJVICTORY bidding 09..11 Dec 2026, RETAIL 10:00-17:00.
func queueService(t *testing.T, now string) (*Service, *fakeStore, *fakeNSE) {
	t.Helper()
	nse := &fakeNSE{addFn: success}
	s, st, _ := newService(t, nse)
	tm := istAt(now)
	s.Now = func() time.Time { return tm }
	s.QueueEnabled = true
	return s, st, nse
}

func TestSubmitQueueDisabledKeepsOld422(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 11:00")
	s.QueueEnabled = false
	_, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if apiCode(err) != "validation_error" || !strings.Contains(detailCodes(err), "bidding_not_started") || nse.adds.Load() != 0 || len(st.apps) != 0 {
		t.Fatal(err)
	}
}

func TestSubmitQueuedOutsideHours(t *testing.T) {
	for now, want := range map[string]string{
		"2026-12-07 15:00": "2026-12-09", // upcoming
		"2026-12-09 08:00": "2026-12-09", // aaj, khulne se pehle
		"2026-12-09 17:30": "2026-12-10", // aaj band, kal bacha
		"2026-12-12 10:00": "",           // close ke baad: 422
	} {
		t.Run(now, func(t *testing.T) {
			s, st, nse := queueService(t, now)
			r, err := s.Submit(context.Background(), alice, "key-00000001", body())
			if want == "" {
				if !strings.Contains(detailCodes(err), "bidding_closed") || len(st.apps) != 0 {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			v := View(r.App)
			if r.App.Status != "queued" || nse.adds.Load() != 0 || v.QueuedFor == nil || *v.QueuedFor != want ||
				v.Message == nil || *v.Message != QueuedMessage || r.App.Number != "KAS0000000000001" {
				t.Fatalf("%+v adds=%d", v, nse.adds.Load())
			}
			if !strings.Contains(strings.Join(st.events, "\n"), `application.queued {"amount"`) ||
				!strings.Contains(strings.Join(st.events, "\n"), `"queued_for":"`+want+`"`) {
				t.Fatal(st.events)
			}
			// Ek IPO me ek chalti: queued bhi ginti me.
			_, err = s.Submit(context.Background(), alice, "key-00000002", body())
			if apiCode(err) != "application_exists" {
				t.Fatal(err)
			}
			// Wahi PAN, doosra user: bhi.
			_, err = s.Submit(context.Background(), bob, "key-00000003", body())
			if apiCode(err) != "application_exists" {
				t.Fatal(err)
			}
		})
	}
}

func TestSubmitQueueStillValidates(t *testing.T) {
	s, st, _ := queueService(t, "2026-12-08 11:00")
	b := body()
	b.Bids = []BidInput{{Quantity: 197, AtCutOff: true}}
	if _, err := s.Submit(context.Background(), alice, "key-00000001", b); !strings.Contains(detailCodes(err), "not_multiple_of_lot") {
		t.Fatal(err)
	}
	b = body()
	b.Bids = []BidInput{{Quantity: 98, Price: price(160)}}
	if _, err := s.Submit(context.Background(), alice, "key-00000002", b); !strings.Contains(detailCodes(err), "outside_price_band") {
		t.Fatal(detailCodes(err))
	}
	b = body()
	b.Investor.PAN = "ABCDE"
	if _, err := s.Submit(context.Background(), alice, "key-00000003", b); apiCode(err) != "validation_error" {
		t.Fatal(err)
	}
	if len(st.apps) != 0 {
		t.Fatal("queued on bad input")
	}
}

// Chhuttiyan pata nahi (table khaali / DB galti): queue nahi, purana 422.
func TestSubmitNoHolidaysNoQueue(t *testing.T) {
	for name, set := range map[string]func(*fakeStore){
		"empty": func(st *fakeStore) { st.hol = nil },
		"error": func(st *fakeStore) { st.holErr = context.DeadlineExceeded },
	} {
		t.Run(name, func(t *testing.T) {
			s, st, _ := queueService(t, "2026-12-08 11:00")
			set(st)
			_, err := s.Submit(context.Background(), alice, "key-00000001", body())
			if !strings.Contains(detailCodes(err), "bidding_not_started") || len(st.apps) != 0 {
				t.Fatal(err)
			}
		})
	}
}

// Holiday: 10 Dec chhutti, 9 Dec shaam ko apply = 11 Dec.
func TestSubmitQueueSkipsHoliday(t *testing.T) {
	s, st, _ := queueService(t, "2026-12-09 18:00")
	st.hol = nsecal.Holidays{"2026-12-10": true}
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil || *View(r.App).QueuedFor != "2026-12-11" {
		t.Fatal(err)
	}
}

func TestCancelQueuedWithoutNSE(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 11:00")
	s.CancelEnabled = false // queued ke liye zaroori nahi
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Cancel(context.Background(), alice, r.App.ID)
	if err != nil || c.App.Status != "cancelled" || c.Pending || nse.adds.Load() != 0 {
		t.Fatal(err, c)
	}
	// Cancel ke baad naya apply ho sakta hai.
	if _, err := s.Submit(context.Background(), alice, "key-00000002", body()); err != nil {
		t.Fatal(err)
	}
	// submitting (sender bhej raha hai): 409.
	r2, _ := s.Submit(context.Background(), bob, "key-00000003", bodyWithPAN("ABCPF1234G"))
	st.apps[r2.App.ID].Status = "submitting"
	if _, err := s.Cancel(context.Background(), bob, r2.App.ID); apiCode(err) != "cannot_cancel" {
		t.Fatal(err)
	}
	// Bina queue wali (NSE par gayi) application par CANCEL_ENABLED ka niyam waisa hi.
	st.apps[r2.App.ID].Status = "submitted"
	if _, err := s.Cancel(context.Background(), bob, r2.App.ID); apiCode(err) != "cancel_disabled" {
		t.Fatal(err)
	}
}

func TestSubmitQueuedDryRun(t *testing.T) {
	s, _, nse := queueService(t, "2026-12-08 11:00")
	s.DryRun = true
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil || r.App.Status != "queued" || !r.App.DryRun || nse.adds.Load() != 0 {
		t.Fatal(err)
	}
}

// detailCodes: validation_error ke details ke codes, ek string me.
func detailCodes(err error) string {
	b, _ := json.Marshal(err)
	return string(b)
}

// Admin ki taraf se: user ka allowlist nahi dekhta, par sirf usi user ki application.
func TestCancelForAdmin(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 11:00")
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CancelFor(context.Background(), bob.ID, r.App.ID); apiCode(err) != "not_found" {
		t.Fatal("doosre user ki id se:", err)
	}
	if err := s.RefreshFor(context.Background(), alice.ID, r.App.ID); err != nil {
		t.Fatal(err)
	}
	pending, err := s.CancelFor(context.Background(), alice.ID, r.App.ID)
	if err != nil || pending || st.apps[r.App.ID].Status != "cancelled" || nse.adds.Load() != 0 {
		t.Fatal(err, pending, st.apps[r.App.ID].Status)
	}
}
