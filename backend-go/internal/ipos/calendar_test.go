package ipos_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipos"
)

type calBody struct {
	Data struct {
		From string `json:"from"`
		To   string `json:"to"`
		Days []struct {
			Date   string `json:"date"`
			Events []struct {
				Event       string  `json:"event"`
				IPOID       string  `json:"ipo_id"`
				Symbol      string  `json:"symbol"`
				CompanyName string  `json:"company_name"`
				Board       string  `json:"board"`
				LogoURL     *string `json:"logo_url"`
				Initials    string  `json:"initials"`
			} `json:"events"`
		} `json:"days"`
	} `json:"data"`
}

func fixNow(t *testing.T, s string) {
	t.Helper()
	old := ipos.Now
	ipos.Now = func() time.Time {
		v, _ := time.ParseInLocation("2006-01-02 15:04", s, ipos.IST)
		return v
	}
	t.Cleanup(func() { ipos.Now = old })
}

func calFixtures() *fakeRepo {
	a := ipo(1, "open", "mainboard", 7) // open 07, close 09
	a.ExpectedAllotmentDate, a.ExpectedListingDate = dp(10), dp(14)
	b := ipo(2, "upcoming", "sme", 9) // open 09 (A ke close wale din), close 11
	b.Symbol = "AAA"                  // din ke andar: event kram pehle, phir symbol
	c := ipo(3, "closed", "sme", 1)
	c.CloseDate = nil // sirf open
	return &fakeRepo{items: []ipos.IPODetail{a, b, c}}
}

func TestCalendarEventsAndOrder(t *testing.T) {
	fixNow(t, "2026-12-01 23:30")
	rec := newApp(t, calFixtures()).get(t, "/api/v1/calendar?from=2026-12-07&to=2026-12-14")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	b := decode[calBody](t, rec)
	if b.Data.From != "2026-12-07" || b.Data.To != "2026-12-14" {
		t.Fatalf("range %s %s", b.Data.From, b.Data.To)
	}
	var got []string
	for _, d := range b.Data.Days {
		for _, e := range d.Events {
			got = append(got, d.Date+" "+e.Event+" "+e.Symbol)
		}
	}
	want := []string{
		"2026-12-07 open CO1", // range ka pehla din shaamil
		"2026-12-09 open AAA", // open pehle, close baad me (symbol se pehle kram)
		"2026-12-09 close CO1",
		"2026-12-10 expected_allotment CO1",
		"2026-12-11 close AAA",
		"2026-12-14 expected_listing CO1", // aakhri din shaamil
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	e := b.Data.Days[0].Events[0]
	if e.IPOID != id(1) || e.CompanyName != "Company 1 Ltd" || e.Board != "mainboard" || e.Initials != "C1" || e.LogoURL != nil {
		t.Fatalf("%+v", e)
	}
	// Range ke bahar ke events nahi.
	b = decode[calBody](t, newApp(t, calFixtures()).get(t, "/api/v1/calendar?from=2026-12-10&to=2026-12-10"))
	if len(b.Data.Days) != 1 || len(b.Data.Days[0].Events) != 1 || b.Data.Days[0].Events[0].Event != "expected_allotment" {
		t.Fatalf("%+v", b.Data.Days)
	}
	// Koi event nahi: khaali list, null nahi.
	rec = newApp(t, calFixtures()).get(t, "/api/v1/calendar?from=2027-03-01&to=2027-03-02")
	if !strings.Contains(rec.Body.String(), `"days":[]`) {
		t.Fatal(rec.Body.String())
	}
}

func TestCalendarDefaultRange(t *testing.T) {
	fixNow(t, "2026-12-08 23:59") // IST me aaj 08 (UTC me bhi 08, par 00:30 IST par UTC 07 hota)
	b := decode[calBody](t, newApp(t, calFixtures()).get(t, "/api/v1/calendar"))
	if b.Data.From != "2026-12-08" || b.Data.To != "2027-01-07" {
		t.Fatalf("default %s %s", b.Data.From, b.Data.To)
	}
	fixNow(t, "2026-12-09 00:30")
	b = decode[calBody](t, newApp(t, calFixtures()).get(t, "/api/v1/calendar"))
	if b.Data.From != "2026-12-09" {
		t.Fatalf("IST today: %s", b.Data.From)
	}
	b = decode[calBody](t, newApp(t, calFixtures()).get(t, "/api/v1/calendar?from=2026-12-20"))
	if b.Data.From != "2026-12-20" || b.Data.To != "2027-01-19" {
		t.Fatalf("only from %s %s", b.Data.From, b.Data.To)
	}
	b = decode[calBody](t, newApp(t, calFixtures()).get(t, "/api/v1/calendar?to=2026-12-31"))
	if b.Data.From != "2026-12-01" || b.Data.To != "2026-12-31" {
		t.Fatalf("only to %s %s", b.Data.From, b.Data.To)
	}
}

func TestCalendarRangeLimits(t *testing.T) {
	fixNow(t, "2026-12-08 10:00")
	a := newApp(t, calFixtures())
	// 62 din (dono shaamil) chalega, 63 nahi.
	if rec := a.get(t, "/api/v1/calendar?from=2026-12-01&to=2027-01-31"); rec.Code != 200 {
		t.Fatalf("62 days: %d %s", rec.Code, rec.Body)
	}
	if rec := a.get(t, "/api/v1/calendar?from=2026-12-01&to=2026-12-01"); rec.Code != 200 {
		t.Fatal("1 day")
	}
	for target, loc := range map[string]string{
		"/api/v1/calendar?from=2026-12-01&to=2027-02-01": "to",
		"/api/v1/calendar?from=2026-12-10&to=2026-12-09": "to",
		"/api/v1/calendar?from=2026-02-30":               "from",
		"/api/v1/calendar?to=2026-13-01":                 "to",
		"/api/v1/calendar?from=abc":                      "from",
		"/api/v1/calendar?from=2026-1-01":                "from",
	} {
		rec := a.get(t, target)
		e := expectError(t, rec, 422, "validation_error")
		if len(e.Error.Details) == 0 || len(e.Error.Details[0].Loc) < 2 || e.Error.Details[0].Loc[1] != loc {
			t.Fatalf("%s: %s", target, rec.Body)
		}
		if body := withoutRequestID(rec.Body.String()); strings.Contains(body, "abc") || strings.Contains(body, "2026-02-30") {
			t.Fatalf("%s: value echoed: %s", target, rec.Body)
		}
	}
}

func TestBuildCalendarSameIPOManyEventsOneDay(t *testing.T) {
	d := ipos.NewDate(2026, 12, 9)
	p := ipos.CalendarIPO{ID: id(5), Symbol: "X", OpenDate: d, CloseDate: &d, ExpectedAllotmentDate: &d, ExpectedListingDate: &d}
	cal := ipos.BuildCalendar(d, d, []ipos.CalendarIPO{p})
	got, _ := json.Marshal(cal.Days[0].Events)
	for i, ev := range ipos.CalendarEvents {
		if cal.Days[0].Events[i].Event != ev {
			t.Fatalf("order %s", got)
		}
	}
}
