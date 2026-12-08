package eipo

import (
	"encoding/json"
	"testing"
	"time"
)

func master(t *testing.T, over map[string]any) IPOMaster {
	t.Helper()
	row := map[string]any{
		"symbol": "testipo", "name": " Test Industries Limited ", "issueType": "EQUITY",
		"lotSize": 40, "minBidQuantity": "40", "faceValue": 10.0, "minPrice": 350.0, "maxPrice": 368.0,
		"tickSize": 1, "cutoffPrice": 368.0, "biddingStartDate": "01-12-2026", "biddingEndDate": "03-12-2026",
		"dailyStartTime": "10:00:00", "dailyEndTime": "17:00:00", "isin": "ine121212121",
		"issueSize": 150000000, "registrar": "KFin Technologies Limited",
	}
	for k, v := range over {
		row[k] = v
	}
	b, _ := json.Marshal(row)
	var m IPOMaster
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseMasterMainboard(t *testing.T) {
	f, ok := ParseIPOMaster(master(t, nil))
	if !ok {
		t.Fatal("row skip ho gayi")
	}
	if f.Symbol != "TESTIPO" || f.CompanyName != "Test Industries Limited" || f.Board != BoardMainboard ||
		*f.PriceMin != 350 || *f.PriceMax != 368 || *f.FaceValue != 10 || *f.LotSize != 40 ||
		*f.ISIN != "INE121212121" || *f.Registrar != "KFin Technologies Limited" || *f.IssueSizeShares != 150000000 {
		t.Fatalf("%+v", f)
	}
	if !f.OpenDate.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, IST)) || !f.CloseDate.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, IST)) {
		t.Fatalf("dates %v %v", f.OpenDate, f.CloseDate)
	}
}

func TestBoardRules(t *testing.T) {
	cases := []struct {
		issueType, subType any
		want               string
	}{
		{"EQUITY", nil, BoardMainboard}, {"equity", "", BoardMainboard}, {"EQUITY", "SME", BoardSME},
		{"EQUITY", "sme", BoardSME}, {"EQUITY", "Call Money", ""}, {"DEBT", nil, ""}, {"RIGHTS", nil, ""},
		{"REITS", nil, ""}, {"INVIT", nil, ""}, {nil, nil, ""},
	}
	for _, c := range cases {
		m := master(t, map[string]any{"issueType": c.issueType, "subType": c.subType})
		if got := Board(m); got != c.want {
			t.Fatalf("Board(%v, %v) = %q, want %q", c.issueType, c.subType, got, c.want)
		}
		if _, ok := ParseIPOMaster(m); ok != (c.want != "") {
			t.Fatalf("ParseIPOMaster(%v, %v) ok = %v", c.issueType, c.subType, ok)
		}
	}
}

func TestParseMasterSkipsIncompleteRows(t *testing.T) {
	for _, over := range []map[string]any{
		{"biddingStartDate": ""}, {"biddingStartDate": "2026-12-01"}, {"symbol": " "}, {"name": nil},
	} {
		if _, ok := ParseIPOMaster(master(t, over)); ok {
			t.Fatalf("%v: skip honi chahiye thi", over)
		}
	}
}

func TestParseMasterDropsZeroPricesBadISINAndMissingClose(t *testing.T) {
	f, ok := ParseIPOMaster(master(t, map[string]any{
		"minPrice": 0, "maxPrice": "0", "isin": "INE1", "faceValue": "", "lotSize": nil,
		"registrar": " ", "biddingEndDate": nil, "issueSize": 0,
	}))
	if !ok || f.IssueSizeShares != nil || f.PriceMin != nil || f.PriceMax != nil || f.ISIN != nil || f.FaceValue != nil ||
		f.LotSize != nil || f.Registrar != nil || f.CloseDate != nil {
		t.Fatalf("%+v", f)
	}
}

func TestParseMasterStringNumbersAndSwappedPrices(t *testing.T) {
	f, _ := ParseIPOMaster(master(t, map[string]any{"minPrice": "368", "maxPrice": "350.5", "lotSize": "100"}))
	if *f.PriceMin != 350.5 || *f.PriceMax != 368 || *f.LotSize != 100 {
		t.Fatalf("%v %v %v", *f.PriceMin, *f.PriceMax, *f.LotSize)
	}
}

func TestIssueSizeShares(t *testing.T) {
	cases := map[any]int64{"1,29,50,000": 12950000, 118298064: 118298064, "5196000": 5196000}
	for in, want := range cases {
		f, _ := ParseIPOMaster(master(t, map[string]any{"issueSize": in}))
		if f.IssueSizeShares == nil || *f.IssueSizeShares != want {
			t.Fatalf("%v -> %v", in, f.IssueSizeShares)
		}
	}
	for _, bad := range []any{-5, "abc", 10.5, nil} {
		if f, _ := ParseIPOMaster(master(t, map[string]any{"issueSize": bad})); f.IssueSizeShares != nil {
			t.Fatalf("%v -> %v", bad, *f.IssueSizeShares)
		}
	}
}

func TestMinBidQuantity(t *testing.T) {
	if f, _ := ParseIPOMaster(master(t, nil)); f.MinBidQuantity == nil || *f.MinBidQuantity != 40 {
		t.Fatalf("string \"40\": %v", f.MinBidQuantity)
	}
	// SME: 2 lot (asli ipomaster jaisa)
	f, _ := ParseIPOMaster(master(t, map[string]any{"subType": "SME", "lotSize": 1200, "minBidQuantity": 2400}))
	if f.MinBidQuantity == nil || *f.MinBidQuantity != 2400 || *f.LotSize != 1200 {
		t.Fatalf("sme: %v", f.MinBidQuantity)
	}
	for _, bad := range []any{nil, 0, "0", "", "abc", 1.5, -40, 3e9} {
		if f, _ := ParseIPOMaster(master(t, map[string]any{"minBidQuantity": bad})); f.MinBidQuantity != nil {
			t.Fatalf("%v: %v, want nil", bad, *f.MinBidQuantity)
		}
	}
}
