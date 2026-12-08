package apply

import (
	"fmt"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// FieldError: 422 ki ek detail. Value kabhi nahi (PAN/UPI echo na ho).
type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

// BidInput: app se aayi ek bid. Price rupee me (2 decimal tak); cut-off par nahi.
type BidInput struct {
	Quantity int64    `json:"quantity"`
	AtCutOff bool     `json:"at_cut_off"`
	Price    *float64 `json:"price,omitempty"`
}

// PlanBid: jaanchi hui bid, paise me.
type PlanBid struct {
	No          int
	Quantity    int64
	AtCutOff    bool
	PricePaise  int64 // cut-off par 0
	EffPaise    int64 // cut-off par cutOffPrice
	AmountPaise int64
}

// Plan: NSE ko jaane layak application.
type Plan struct {
	Symbol      string
	CaCode      string // RETAIL | INDIV | NIB
	AmountPaise int64  // sabse badi bid
	Bids        []PlanBid
}

// Rules: config se aane wali seemayein.
type Rules struct {
	MaxAmountPaise int64
}

// Validate: NSE ipomaster ke niyam (pure function, NSE call nahi). Pehli galtiyan lautata hai.
// Amount/category sabse badi bid se (user ka faisla); sirf IND category, sirf UPI.
// = validateBids + bidding window (aaj, abhi).
func Validate(m *eipo.IPOMaster, bids []BidInput, now time.Time, r Rules) (*Plan, []FieldError) {
	plan, errs := validateBids(m, bids, r)
	if plan == nil {
		return nil, errs
	}
	if code := windowError(m, plan.CaCode, now); code != "" {
		errs = append(errs, FieldError{Field: "ipo_id", Code: code})
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return plan, nil
}

// validateBids: window ke bina saari jaanch (lot, price band, category, UPI/max amount, cut-off).
// plan nil = category tak pahunche hi nahi; plan ke saath errs = category mili par niyam toote
// (Validate tab bhi window jaanchta hai, pehle jaisa).
func validateBids(m *eipo.IPOMaster, bids []BidInput, r Rules) (*Plan, []FieldError) {
	var errs []FieldError
	fail := func(field, code string) { errs = append(errs, FieldError{Field: field, Code: code}) }

	if !strings.EqualFold(string(m.IssueType), "EQUITY") {
		fail("ipo_id", "issue_type_not_supported")
		return nil, errs
	}
	lot, okLot := m.LotSize.Int64()
	minBid, okMin := m.MinBidQuantity.Int64()
	if !okMin || minBid <= 0 {
		minBid = lot
	}
	minP, ok1 := numberPaise(m.MinPrice)
	maxP, ok2 := numberPaise(m.MaxPrice)
	if !okLot || lot <= 0 || !ok1 || !ok2 || minP <= 0 || maxP < minP {
		fail("ipo_id", "ipo_master_incomplete")
		return nil, errs
	}
	tick, ok := numberPaise(m.TickSize)
	if !ok || tick <= 0 {
		tick = 1
	}
	cutP, ok := numberPaise(m.CutoffPrice)
	if !ok || cutP <= 0 {
		cutP = maxP
	}

	if len(bids) == 0 || len(bids) > 3 {
		fail("bids", "one_to_three_bids")
		return nil, errs
	}
	plan := &Plan{Symbol: string(m.Symbol)}
	seen := map[string]bool{}
	for i, b := range bids {
		f := fmt.Sprintf("bids[%d]", i)
		pb := PlanBid{No: i + 1, Quantity: b.Quantity, AtCutOff: b.AtCutOff}
		switch {
		case b.Quantity <= 0:
			fail(f+".quantity", "must_be_positive")
		case b.Quantity < minBid:
			fail(f+".quantity", "below_min_bid_quantity")
		case b.Quantity%lot != 0:
			fail(f+".quantity", "not_multiple_of_lot")
		}
		if b.AtCutOff {
			if b.Price != nil {
				fail(f+".price", "not_allowed_with_cut_off")
			}
			pb.EffPaise = cutP
		} else {
			p, ok := int64(0), false
			if b.Price != nil {
				p, ok = rupeesToPaise(*b.Price)
			}
			switch {
			case !ok:
				fail(f+".price", "invalid_price")
			case p < minP || p > maxP:
				fail(f+".price", "outside_price_band")
			case (p-minP)%tick != 0:
				fail(f+".price", "not_on_tick")
			}
			pb.PricePaise, pb.EffPaise = p, p
		}
		key := fmt.Sprintf("%d/%t/%d", b.Quantity, b.AtCutOff, pb.PricePaise)
		if seen[key] {
			fail(f, "duplicate_bid")
		}
		seen[key] = true
		if b.Quantity > 0 && b.Quantity <= 1e9 {
			pb.AmountPaise = b.Quantity * pb.EffPaise
		}
		if pb.AmountPaise > plan.AmountPaise {
			plan.AmountPaise = pb.AmountPaise
		}
		plan.Bids = append(plan.Bids, pb)
	}
	if len(errs) > 0 {
		return nil, errs
	}

	// Sabse badi bid jis IND band (minValue..maxValue) me aaye, wahi caCode.
	sub := chooseSub(m, plan.AmountPaise)
	if sub == nil {
		fail("bids", "amount_outside_category_bands")
		return nil, errs
	}
	plan.CaCode = string(sub.CaCode)
	if string(sub.DiscountType) != "" {
		fail("bids", "discount_not_supported")
	}
	if limit, ok := numberPaise(sub.MaxUpiLimit); ok && limit > 0 && plan.AmountPaise > limit {
		fail("bids", "above_upi_limit")
	}
	if plan.AmountPaise > r.MaxAmountPaise {
		fail("bids", "above_apply_max_amount")
	}
	maxQ, hasMaxQ := sub.MaxQuantity.Int64()
	for i, b := range plan.Bids {
		if b.AtCutOff && !sub.AllowCutOff.IsTrue() {
			fail(fmt.Sprintf("bids[%d].at_cut_off", i), "cut_off_not_allowed")
		}
		if hasMaxQ && maxQ > 0 && b.Quantity > maxQ {
			fail(fmt.Sprintf("bids[%d].quantity", i), "above_max_quantity")
		}
	}
	return plan, errs
}

// chooseSub: IND + UPI wali subCategory jiske band me amount aaye (RETAIL/INDIV/NIB).
func chooseSub(m *eipo.IPOMaster, amount int64) *eipo.SubCategorySetting {
	for i := range m.SubCategorySettings {
		s := &m.SubCategorySettings[i]
		code := string(s.CaCode)
		if string(s.SubCatCode) != "IND" || !s.AllowUpi.IsTrue() ||
			(code != "RETAIL" && code != "INDIV" && code != "NIB") || !hasCategory(m, code) {
			continue
		}
		minV, okMin := numberPaise(s.MinValue)
		maxV, okMax := numberPaise(s.MaxValue)
		if !okMax || maxV <= 0 { // band ke bina nahi chuna jaata
			continue
		}
		if (!okMin || amount >= minV) && amount <= maxV {
			return s
		}
	}
	return nil
}

func hasCategory(m *eipo.IPOMaster, code string) bool {
	return categoryDetail(m, code) != nil
}

func categoryDetail(m *eipo.IPOMaster, code string) *eipo.CategoryDetail {
	for i := range m.CategoryDetails {
		if string(m.CategoryDetails[i].Code) == code {
			return &m.CategoryDetails[i]
		}
	}
	return nil
}

// windowError: bidding dates aur us category ka samay (IST). Aakhri din lastDayEndTime.
func windowError(m *eipo.IPOMaster, caCode string, now time.Time) string {
	start, ok1 := eipo.ParseDate(string(m.BiddingStartDate))
	end, ok2 := eipo.ParseDate(string(m.BiddingEndDate))
	if !ok1 || !ok2 {
		return "ipo_master_incomplete"
	}
	n := now.In(eipo.IST)
	day := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, eipo.IST)
	if day.Before(start) {
		return "bidding_not_started"
	}
	if day.After(end) {
		return "bidding_closed"
	}
	from, to, ok := dayWindow(m, caCode, day.Equal(end))
	if !ok {
		return "ipo_master_incomplete"
	}
	tod := n.Sub(day)
	if tod < from {
		return "outside_bidding_hours"
	}
	if tod >= to {
		if day.Equal(end) {
			return "bidding_closed"
		}
		return "outside_bidding_hours"
	}
	return ""
}

// dayWindow: us category ka us din ka samay (aadhi raat se). Aakhri din lastDayEndTime.
func dayWindow(m *eipo.IPOMaster, caCode string, lastDay bool) (from, to time.Duration, ok bool) {
	from, okF := eipo.ParseTime(string(m.DailyStartTime))
	to, okT := eipo.ParseTime(string(m.DailyEndTime))
	if c := categoryDetail(m, caCode); c != nil {
		if t, ok := eipo.ParseTime(string(c.StartTime)); ok {
			from, okF = t, true
		}
		if t, ok := eipo.ParseTime(string(c.EndTime)); ok {
			to, okT = t, true
		}
		if lastDay {
			if t, ok := eipo.ParseTime(string(c.LastDayEndTime)); ok {
				to, okT = t, true
			}
		}
	}
	return from, to, okF && okT
}
