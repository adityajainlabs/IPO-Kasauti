package apply

import (
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

var rules = Rules{MaxAmountPaise: 500000 * 100}

func codes(errs []FieldError) string {
	var s []string
	for _, e := range errs {
		s = append(s, e.Field+":"+e.Code)
	}
	return strings.Join(s, ",")
}

func TestValidateMainboardRetailCutOff(t *testing.T) {
	m := master(t, gujJSON)
	plan, errs := Validate(m, []BidInput{{Quantity: 98, AtCutOff: true}, {Quantity: 196, Price: price(150)}}, openTime, rules)
	if errs != nil {
		t.Fatal(codes(errs))
	}
	if plan.CaCode != "RETAIL" || plan.AmountPaise != 196*150*100 {
		t.Fatalf("%+v", plan)
	}
	if plan.Bids[0].EffPaise != 15200 || plan.Bids[0].AmountPaise != 98*15200 || plan.Bids[0].PricePaise != 0 {
		t.Fatalf("cut-off bid %+v", plan.Bids[0])
	}
}

func TestValidateLargestBidChoosesNIB(t *testing.T) {
	m := master(t, gujJSON)
	// 1372 x 152 = 208544 > 2 lakh: NIB; NIB me cut-off nahi.
	plan, errs := Validate(m, []BidInput{{Quantity: 98, Price: price(142)}, {Quantity: 1372, Price: price(152)}}, openTime, rules)
	if errs != nil || plan.CaCode != "NIB" {
		t.Fatalf("%v %+v", codes(errs), plan)
	}
	_, errs = Validate(m, []BidInput{{Quantity: 98, AtCutOff: true}, {Quantity: 1372, Price: price(152)}}, openTime, rules)
	if codes(errs) != "bids[0].at_cut_off:cut_off_not_allowed" {
		t.Fatal(codes(errs))
	}
}

func TestValidateSMEIndiv(t *testing.T) {
	m := master(t, acolJSON)
	plan, errs := Validate(m, []BidInput{{Quantity: 2400, Price: price(106)}}, openTime, rules)
	if errs != nil || plan.CaCode != "INDIV" || plan.AmountPaise != 254400*100 {
		t.Fatalf("%v %+v", codes(errs), plan)
	}
	cases := map[string]struct {
		bids []BidInput
		want string
	}{
		"one lot":       {[]BidInput{{Quantity: 1200, Price: price(106)}}, "bids[0].quantity:below_min_bid_quantity"},
		"not lot":       {[]BidInput{{Quantity: 2500, Price: price(106)}}, "bids[0].quantity:not_multiple_of_lot"},
		"cut-off":       {[]BidInput{{Quantity: 2400, AtCutOff: true}}, "bids[0].at_cut_off:cut_off_not_allowed"},
		"band":          {[]BidInput{{Quantity: 2400, Price: price(107)}}, "bids[0].price:outside_price_band"},
		"tick":          {[]BidInput{{Quantity: 2400, Price: price(105.5)}}, "bids[0].price:not_on_tick"},
		"3 decimals":    {[]BidInput{{Quantity: 2400, Price: price(105.555)}}, "bids[0].price:invalid_price"},
		"no price":      {[]BidInput{{Quantity: 2400}}, "bids[0].price:invalid_price"},
		"price+cutoff":  {[]BidInput{{Quantity: 2400, AtCutOff: true, Price: price(106)}}, "bids[0].price:not_allowed_with_cut_off"},
		"duplicate":     {[]BidInput{{Quantity: 2400, Price: price(106)}, {Quantity: 2400, Price: price(106)}}, "bids[1]:duplicate_bid"},
		"four bids":     {make([]BidInput, 4), "bids:one_to_three_bids"},
		"no ind band":   {[]BidInput{{Quantity: 2400, Price: price(106)}}, ""},
		"nib upi limit": {[]BidInput{{Quantity: 6000, Price: price(106)}}, "bids:above_upi_limit,bids:above_apply_max_amount"},
	}
	// 3 lot x 101 = 363600: theek NIB ki minimum.
	if p, errs := Validate(m, []BidInput{{Quantity: 3600, Price: price(101)}}, openTime, rules); errs != nil || p.CaCode != "NIB" {
		t.Fatal(codes(errs))
	}
	// Koi IND+UPI band na ho.
	noBand := master(t, strings.ReplaceAll(acolJSON, `"subCatCode":"IND"`, `"subCatCode":"X"`))
	if _, errs := Validate(noBand, []BidInput{{Quantity: 2400, Price: price(106)}}, openTime, rules); codes(errs) != "bids:amount_outside_category_bands" {
		t.Fatal(codes(errs))
	}
	for name, c := range cases {
		_, errs := Validate(m, c.bids, openTime, rules)
		if codes(errs) != c.want {
			t.Errorf("%s: got %q want %q", name, codes(errs), c.want)
		}
	}
}

func TestValidateApplyMaxAmount(t *testing.T) {
	_, errs := Validate(master(t, gujJSON), []BidInput{{Quantity: 98, Price: price(152)}}, openTime, Rules{MaxAmountPaise: 10000 * 100})
	if codes(errs) != "bids:above_apply_max_amount" {
		t.Fatal(codes(errs))
	}
}

func TestValidateWindow(t *testing.T) {
	m := master(t, acolJSON)
	bid := []BidInput{{Quantity: 2400, Price: price(106)}}
	at := func(d, h, min int) time.Time { return time.Date(2026, 12, d, h, min, 0, 0, eipo.IST) }
	for when, want := range map[time.Time]string{
		at(8, 12, 0):   "ipo_id:bidding_not_started",
		at(9, 9, 59):   "ipo_id:outside_bidding_hours",
		at(9, 17, 0):   "ipo_id:outside_bidding_hours",
		at(10, 16, 30): "",
		at(11, 15, 59): "",
		at(11, 16, 0):  "ipo_id:bidding_closed", // aakhri din lastDayEndTime 16:00
		at(12, 11, 0):  "ipo_id:bidding_closed",
	} {
		if _, errs := Validate(m, bid, when, rules); codes(errs) != want {
			t.Errorf("%v: got %q want %q", when, codes(errs), want)
		}
	}
	// UTC me diya samay bhi IST me jaancha jaata hai.
	if _, errs := Validate(m, bid, at(9, 11, 0).UTC(), rules); errs != nil {
		t.Fatal(codes(errs))
	}
}

func TestValidateRejectsRightsAndDiscount(t *testing.T) {
	m := master(t, strings.Replace(gujJSON, `"EQUITY"`, `"RIGHTS"`, 1))
	if _, errs := Validate(m, []BidInput{{Quantity: 98, AtCutOff: true}}, openTime, rules); codes(errs) != "ipo_id:issue_type_not_supported" {
		t.Fatal(codes(errs))
	}
	m = master(t, strings.Replace(gujJSON, `"maxUpiLimit":200000,"allowCutOff":true,"maxQuantity":null,"discountType":""`,
		`"maxUpiLimit":200000,"allowCutOff":true,"maxQuantity":null,"discountType":"A"`, 1))
	if _, errs := Validate(m, []BidInput{{Quantity: 98, AtCutOff: true}}, openTime, rules); codes(errs) != "bids:discount_not_supported" {
		t.Fatal(codes(errs))
	}
}

func TestInvestorValidation(t *testing.T) {
	in := goodInvestor().normalise()
	if errs := in.validate(); errs != nil || in.PAN != "ABCPE1234F" || in.DPID != "IN301234" || in.ClientName != "Test Investor" {
		t.Fatalf("%v %s", codes(errs), in.ClientName)
	}
	bad := Investor{PAN: "ABCCE1234F", Depository: "CDSL", DPID: "IN301234", ClientBenID: "123", UPI: "x", ClientName: "1abc"}.normalise()
	got := codes(bad.validate())
	want := "investor.pan:pan_not_individual,investor.dp_id:not_allowed_for_cdsl,investor.client_ben_id:invalid_client_ben_id,investor.upi:invalid_upi,investor.client_name:invalid_client_name"
	if got != want {
		t.Fatal(got)
	}
	if strings.Contains(got, "ABCCE") {
		t.Fatal("value in error")
	}
	if maskUPI("investor.name@okhdfc") != "in***@okhdfc" || maskPAN("234F") != "XXXXXX234F" {
		t.Fatal("mask")
	}
	if in.String() != "****" {
		t.Fatal("Investor prints values")
	}
}

func TestMoney(t *testing.T) {
	if p, ok := rupeesToPaise(105.5); !ok || p != 10550 {
		t.Fatal(p)
	}
	if _, ok := rupeesToPaise(0.001); ok {
		t.Fatal("3 decimals accepted")
	}
	if formatPaise(10600) != "106" || formatPaise(10550) != "105.50" || formatPaise(5) != "0.05" {
		t.Fatal("format")
	}
	if n, _ := applicationNumber("KAS", 42); n != "KAS0000000000042" {
		t.Fatal(n)
	}
	if _, err := applicationNumber("KAS", 1e14); err == nil {
		t.Fatal("overflow accepted")
	}
}
