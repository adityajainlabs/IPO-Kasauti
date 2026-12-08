package eipo

import (
	"math"
	"strings"
	"time"
)

const (
	BoardMainboard = "mainboard"
	BoardSME       = "sme"
)

// IPOFields: ipomaster ki row se hamare kaam ke fields. Nil = NSE ne nahi diya (ya 0 diya).
type IPOFields struct {
	Symbol      string // upper case
	CompanyName string
	Board       string // mainboard | sme
	PriceMin    *float64
	PriceMax    *float64
	FaceValue   *float64
	LotSize     *int64
	// MinBidQuantity: kam se kam bid, shares me (SME me aksar 2 lot). Nil = NSE ne nahi diya.
	MinBidQuantity *int64
	// IssueSizeShares: issueSize, shares me (production data se pakka hua).
	IssueSizeShares *int64
	ISIN            *string // sirf 12 akshar wala
	Registrar       *string
	OpenDate        time.Time  // IST aadhi raat
	CloseDate       *time.Time // IST aadhi raat
}

// Board: EQUITY + subType khaali = mainboard, EQUITY + SME = sme. Baaki (DEBT, RIGHTS, REITS,
// INVIT, Call Money ...) hamare tracker ke nahi: "".
func Board(m IPOMaster) string {
	if !strings.EqualFold(strings.TrimSpace(string(m.IssueType)), "EQUITY") {
		return ""
	}
	switch strings.ToUpper(strings.TrimSpace(string(m.SubType))) {
	case "":
		return BoardMainboard
	case "SME":
		return BoardSME
	}
	return ""
}

// ParseIPOMaster: kaam ki row na ho (board nahi, symbol/naam/open date nahi) to false.
func ParseIPOMaster(m IPOMaster) (IPOFields, bool) {
	symbol := strings.ToUpper(strings.TrimSpace(string(m.Symbol)))
	name := strings.TrimSpace(string(m.Name))
	board := Board(m)
	open, ok := ParseDate(string(m.BiddingStartDate))
	if symbol == "" || name == "" || board == "" || !ok {
		return IPOFields{}, false
	}
	f := IPOFields{
		Symbol: symbol, CompanyName: name, Board: board, OpenDate: open,
		PriceMin: m.MinPrice.Positive(), PriceMax: m.MaxPrice.Positive(), FaceValue: m.FaceValue.Positive(),
	}
	if f.PriceMin != nil && f.PriceMax != nil && *f.PriceMin > *f.PriceMax {
		f.PriceMin, f.PriceMax = f.PriceMax, f.PriceMin
	}
	if close, ok := ParseDate(string(m.BiddingEndDate)); ok {
		f.CloseDate = &close
	}
	if lot := m.LotSize.Positive(); lot != nil && *lot >= 1 {
		n := int64(*lot)
		f.LotSize = &n
	}
	// Poora number, 1 se int32 tak (DB column integer hai).
	if mb := m.MinBidQuantity.Positive(); mb != nil && *mb >= 1 && *mb == math.Trunc(*mb) && *mb <= math.MaxInt32 {
		n := int64(*mb)
		f.MinBidQuantity = &n
	}
	if size := m.IssueSize.Positive(); size != nil && *size >= 1 && *size == math.Trunc(*size) && *size <= math.MaxInt64/2 {
		n := int64(*size)
		f.IssueSizeShares = &n
	}
	if isin := strings.ToUpper(strings.TrimSpace(string(m.ISIN))); len(isin) == 12 {
		f.ISIN = &isin
	}
	if reg := strings.TrimSpace(string(m.Registrar)); reg != "" {
		f.Registrar = &reg
	}
	return f, true
}
