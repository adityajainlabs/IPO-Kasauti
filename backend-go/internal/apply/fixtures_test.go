package apply

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// NSE ipomaster jaisi rows (eipo_samples ke dhaanche par; asli file commit nahi hoti).
const acolJSON = `{"symbol":"ACOL","issueType":"EQUITY","subType":"SME","lotSize":1200,"minBidQuantity":2400,
 "minPrice":101,"maxPrice":106,"tickSize":1,"cutOffPrice":106,"biddingStartDate":"09-12-2026",
 "biddingEndDate":"11-12-2026","dailyStartTime":"10:00:00","dailyEndTime":"17:00:00",
 "categoryDetails":[{"code":"NIB","startTime":"10:00:00","endTime":"17:00:00","lastDayEndTime":"16:00:00"},
  {"code":"INDIV","startTime":"10:00:00","endTime":"17:00:00","lastDayEndTime":"16:00:00"}],
 "subCategorySettings":[
  {"subCatCode":"CO","caCode":"NIB","minValue":363600,"maxValue":418233600,"allowUpi":false,"maxUpiLimit":0,"allowCutOff":false,"discountType":""},
  {"subCatCode":"IND","caCode":"NIB","minValue":363600,"maxValue":418233600,"allowUpi":true,"maxUpiLimit":500000,"allowCutOff":false,"maxQuantity":3945600,"discountType":""},
  {"subCatCode":"IND","caCode":"INDIV","minValue":242400,"maxValue":254400,"allowUpi":true,"maxUpiLimit":254400,"allowCutOff":false,"maxQuantity":null,"discountType":""}]}`

const gujJSON = `{"symbol":"GUJVICTORY","issueType":"EQUITY","subType":"","lotSize":98,"minBidQuantity":98,
 "minPrice":142,"maxPrice":152,"tickSize":1,"cutOffPrice":152,"biddingStartDate":"09-12-2026",
 "biddingEndDate":"11-12-2026","dailyStartTime":"10:00:00","dailyEndTime":"17:00:00",
 "categoryDetails":[{"code":"NIB","startTime":"10:00:00","endTime":"17:00:00"},{"code":"RETAIL","startTime":"10:00:00","endTime":"17:00:00"}],
 "subCategorySettings":[
  {"subCatCode":"IND","caCode":"NIB","minValue":200001,"maxValue":1405988752,"allowUpi":true,"maxUpiLimit":500000,"allowCutOff":false,"maxQuantity":9249926,"discountType":""},
  {"subCatCode":"IND","caCode":"RETAIL","minValue":0,"maxValue":200000,"allowUpi":true,"maxUpiLimit":200000,"allowCutOff":true,"maxQuantity":null,"discountType":""}]}`

func master(t *testing.T, s string) *eipo.IPOMaster {
	t.Helper()
	var m eipo.IPOMaster
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return &m
}

// 9 Dec 2026, 11:00 IST (pehla din).
var openTime = time.Date(2026, 12, 9, 11, 0, 0, 0, eipo.IST)

func price(f float64) *float64 { return &f }

func goodInvestor() Investor {
	return Investor{PAN: "abcpe1234f", Depository: "NSDL", DPID: "in301234", ClientBenID: "12345678",
		UPI: "investor.name@okhdfc", ClientName: "Test  Investor"}
}
