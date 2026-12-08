package ipos

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func dec(s string) *Decimal { return ParseDecimal(s) }

func i32(v int32) *int32 { return &v }

func TestParseDecimal(t *testing.T) {
	for _, ok := range []string{"0", "1234.50", "-5", "0.0001", " 12 "} {
		if ParseDecimal(ok) == nil {
			t.Fatalf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "NaN", "Infinity", "-Infinity", "1e5", "12.", ".5", "1,000"} {
		if ParseDecimal(bad) != nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestDecimalAndDateJSON(t *testing.T) {
	v := struct {
		A *Decimal `json:"a"`
		B *Decimal `json:"b"`
		C Date     `json:"c"`
		D *Date    `json:"d"`
	}{A: dec("1234.50"), C: NewDate(2026, 12, 8)}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"a":1234.50,"b":null,"c":"2026-12-08","d":null}` {
		t.Fatalf("got %s", b)
	}
}

func TestDateOfKeepsLocalCalendarDay(t *testing.T) {
	// 00:30 IST on 9 Dec is still 8 Dec in UTC: the local date must win.
	d := DateOf(time.Date(2026, 12, 9, 0, 30, 0, 0, IST))
	if d.String() != "2026-12-09" {
		t.Fatalf("got %s", d)
	}
}

func TestMinInvestment(t *testing.T) {
	cases := []struct {
		price  *Decimal
		minBid *int32
		lot    *int32
		want   string // "" = null
	}{
		{dec("100"), nil, i32(150), "15000"}, // min bid nahi: lot_size
		{dec("123.45"), nil, i32(121), "14937.45"},
		{dec("99.5"), nil, i32(3), "298.5"},
		{dec("0.1"), nil, i32(3), "0.3"},             // float64 would give 0.30000000000000004
		{dec("106"), i32(2400), i32(1200), "254400"}, // SME: 2 lot
		{dec("152"), i32(98), i32(98), "14896"},      // mainboard: 1 lot
		{dec("100.50"), i32(2400), nil, "241200.00"}, // lot nahi, min bid hai
		{nil, i32(2400), i32(1200), ""},              // price nahi
		{dec("100"), nil, nil, ""},
		{nil, nil, nil, ""},
	}
	for _, c := range cases {
		got := MinInvestment(c.price, c.minBid, c.lot)
		switch {
		case c.want == "" && got != nil:
			t.Fatalf("want null, got %s", *got)
		case c.want != "" && (got == nil || string(*got) != c.want):
			t.Fatalf("want %s, got %v", c.want, got)
		}
	}
}

func TestSortKeyOrder(t *testing.T) {
	early, late := NewDate(2026, 12, 1), NewDate(2026, 12, 5)
	// open/upcoming: earlier first.
	_, ke := SortKey("open", early)
	_, kl := SortKey("open", late)
	if ke >= kl {
		t.Fatal("open: earlier open_date must sort first")
	}
	// closed: later first.
	_, ke = SortKey("closed", early)
	_, kl = SortKey("closed", late)
	if kl >= ke {
		t.Fatal("closed: later open_date must sort first")
	}
	var prev = -1
	for _, s := range Statuses {
		r, _ := SortKey(s, early)
		if r <= prev {
			t.Fatalf("rank order broken at %s", s)
		}
		prev = r
	}
}

func TestCursorRoundTrip(t *testing.T) {
	f := FilterHash([]string{"open", "closed"}, "sme", "")
	item := IPOSummary{ID: "0d1f5c3e-8a3b-4b8e-9f00-000000000001", Status: "closed", OpenDate: NewDate(2026, 11, 20)}
	enc := CursorAfter(item, f).Encode()
	if strings.ContainsAny(enc, "+/=") {
		t.Fatalf("not URL-safe: %s", enc)
	}
	c, err := DecodeCursor(enc, FilterHash([]string{"closed", "open"}, "sme", "")) // order does not matter
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != item.ID || c.Rank != 2 {
		t.Fatalf("cursor %+v", c)
	}
	if !c.Before(c.Rank, c.Key, c.ID) || c.Before(c.Rank, c.Key+1, c.ID) {
		t.Fatal("Before is wrong at the boundary")
	}
}

func TestCursorRejectsBadInput(t *testing.T) {
	f := FilterHash(DefaultStatuses, "", "")
	good := CursorAfter(IPOSummary{ID: "0d1f5c3e-8a3b-4b8e-9f00-000000000001", Status: "open", OpenDate: NewDate(2026, 12, 1)}, f)
	other := FilterHash([]string{"listed"}, "", "")
	b64 := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for name, s := range map[string]string{
		"garbage":       "not-base64!!",
		"not json":      b64("hello"),
		"unknown field": b64(`{"v":1,"r":0,"k":1,"i":"0d1f5c3e-8a3b-4b8e-9f00-000000000001","f":"` + f + `","x":1}`),
		"bad version":   b64(`{"v":2,"r":0,"k":1,"i":"0d1f5c3e-8a3b-4b8e-9f00-000000000001","f":"` + f + `"}`),
		"bad rank":      b64(`{"v":1,"r":9,"k":1,"i":"0d1f5c3e-8a3b-4b8e-9f00-000000000001","f":"` + f + `"}`),
		"bad id":        b64(`{"v":1,"r":0,"k":1,"i":"x' or 1=1","f":"` + f + `"}`),
		"too long":      strings.Repeat("A", 300),
		"other filter":  CursorAfter(IPOSummary{ID: good.ID, Status: "open", OpenDate: NewDate(2026, 12, 1)}, other).Encode(),
		"padded base64": good.Encode() + "==",
	} {
		if _, err := DecodeCursor(s, f); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
