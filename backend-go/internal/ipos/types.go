// Package ipos serves the read-only IPO endpoints under /api/v1. Data comes only from the
// public views ipo_public and ipo_subscription_latest (role ipo_api), never from tables.
package ipos

import (
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// IST: saare timestamps isi offset me (+05:30) bheje jaate hain.
var IST = time.FixedZone("IST", 5*3600+30*60)

// Statuses in list order. Rank = index.
var Statuses = []string{"open", "upcoming", "closed", "listed", "archived"}

// DefaultStatuses: status filter na diya ho to.
var DefaultStatuses = []string{"open", "upcoming", "closed"}

// ---- Decimal ----

// uuidRe: sirf canonical 8-4-4-4-12 hex form.
var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var decimalRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// Decimal is a PostgreSQL numeric written as a JSON number exactly as stored (no float rounding).
// A *Decimal field needs the nullable:"true" tag: nil is JSON null.
type Decimal string

// ParseDecimal returns nil for anything that is not a plain decimal (NaN, Infinity, empty).
func ParseDecimal(s string) *Decimal {
	s = strings.TrimSpace(s)
	if !decimalRe.MatchString(s) {
		return nil
	}
	d := Decimal(s)
	return &d
}

func (d Decimal) MarshalJSON() ([]byte, error) { return []byte(d), nil }

func (Decimal) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeNumber}
}

// MinInvestment = price_max * coalesce(min_bid_quantity, lot_size), exact. Price ya dono
// quantities null hon to null.
func MinInvestment(priceMax *Decimal, minBidQuantity, lotSize *int32) *Decimal {
	qty := minBidQuantity
	if qty == nil {
		qty = lotSize
	}
	if priceMax == nil || qty == nil {
		return nil
	}
	r, ok := new(big.Rat).SetString(string(*priceMax))
	if !ok {
		return nil
	}
	r.Mul(r, new(big.Rat).SetInt64(int64(*qty)))
	scale := 0
	if _, frac, found := strings.Cut(string(*priceMax), "."); found {
		scale = len(frac)
	}
	return ParseDecimal(r.FloatString(scale))
}

// ---- Date ----

// Date is a calendar date written as "YYYY-MM-DD". Only use it as *Date: nil is JSON null.
type Date struct{ t time.Time }

// NewDate builds a Date (time of day and zone are ignored).
func NewDate(year int, month time.Month, day int) Date {
	return Date{time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// DateOf keeps only the calendar date of t, as written in t's own zone.
func DateOf(t time.Time) Date { return NewDate(t.Year(), t.Month(), t.Day()) }

func (d Date) String() string  { return d.t.Format(time.DateOnly) }
func (d Date) Time() time.Time { return d.t }

// days since 1970-01-01, cursor ke sort key ke liye.
func (d Date) days() int { return int(d.t.Unix() / 86400) }

func (d Date) MarshalJSON() ([]byte, error) { return []byte(`"` + d.String() + `"`), nil }

func (Date) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Format: "date"}
}

// ---- Response items ----

// IPOSummary is one row of GET /api/v1/ipos.
type IPOSummary struct {
	ID                    string   `json:"id" format:"uuid"`
	CompanyName           string   `json:"company_name"`
	Symbol                string   `json:"symbol"`
	Board                 string   `json:"board" enum:"mainboard,sme"`
	Status                string   `json:"status" enum:"open,upcoming,closed,listed,archived"`
	PriceMin              *Decimal `json:"price_min" nullable:"true"`
	PriceMax              *Decimal `json:"price_max" nullable:"true"`
	LotSize               *int32   `json:"lot_size"`
	MinBidQuantity        *int32   `json:"min_bid_quantity" doc:"Smallest bid in shares (SME: often 2 lots); null if NSE did not give it"`
	OpenDate              Date     `json:"open_date"`
	CloseDate             *Date    `json:"close_date" nullable:"true"`
	IssueSizeShares       *int64   `json:"issue_size_shares"`
	RegistrarName         *string  `json:"registrar_name" doc:"Registrar's full name (NSE gives a short code); the code itself when we have no mapping; null if unknown"`
	ExpectedAllotmentDate *Date    `json:"expected_allotment_date" nullable:"true" doc:"allotment_date if known, else an ESTIMATE: close + 1 working day (SEBI T+3, NSE holidays). null if unknown"`
	ExpectedListingDate   *Date    `json:"expected_listing_date" nullable:"true" doc:"listing_date if known, else an ESTIMATE: close + 3 working days. null if unknown"`
	MinInvestment         *Decimal `json:"min_investment" nullable:"true" doc:"price_max * coalesce(min_bid_quantity, lot_size): the cheapest valid bid; null if unknown"`
	LogoURL               *string  `json:"logo_url" nullable:"true" doc:"Company logo (PNG, JPG, WebP or SVG) on our storage; null = show initials instead"`
	Initials              string   `json:"initials" doc:"1-2 capital letters from company_name (e.g. GV), for when logo_url is null"`
}

// IPODetail is GET /api/v1/ipos/{id}: every ipo_public column plus min_investment.
type IPODetail struct {
	ID                    string    `json:"id" format:"uuid"`
	CompanyName           string    `json:"company_name"`
	Symbol                string    `json:"symbol"`
	ISIN                  *string   `json:"isin"`
	Board                 string    `json:"board" enum:"mainboard,sme"`
	IssueType             string    `json:"issue_type" enum:"ipo,fpo,unknown"`
	Status                string    `json:"status" enum:"open,upcoming,closed,listed,archived"`
	PriceMin              *Decimal  `json:"price_min" nullable:"true"`
	PriceMax              *Decimal  `json:"price_max" nullable:"true"`
	IssuePrice            *Decimal  `json:"issue_price" nullable:"true"`
	FaceValue             *Decimal  `json:"face_value" nullable:"true"`
	LotSize               *int32    `json:"lot_size"`
	MinBidQuantity        *int32    `json:"min_bid_quantity" doc:"Smallest bid in shares (SME: often 2 lots); null if NSE did not give it"`
	IssueSizeShares       *int64    `json:"issue_size_shares"`
	FreshIssueShares      *int64    `json:"fresh_issue_shares"`
	OFSShares             *int64    `json:"ofs_shares"`
	FreshIssueAmount      *Decimal  `json:"fresh_issue_amount" nullable:"true"`
	OFSAmount             *Decimal  `json:"ofs_amount" nullable:"true"`
	PricingMethod         *string   `json:"pricing_method"`
	OpenDate              Date      `json:"open_date"`
	CloseDate             *Date     `json:"close_date" nullable:"true"`
	AllotmentDate         *Date     `json:"allotment_date" nullable:"true"`
	ListingDate           *Date     `json:"listing_date" nullable:"true"`
	Registrar             *string   `json:"registrar" doc:"NSE's short registrar code, e.g. KARVY"`
	LeadManagers          *string   `json:"lead_managers"`
	RHPURL                *string   `json:"rhp_url"`
	UpdatedAt             time.Time `json:"updated_at"`
	RegistrarName         *string   `json:"registrar_name" doc:"Registrar's full name; the code itself when we have no mapping; null if unknown"`
	ExpectedAllotmentDate *Date     `json:"expected_allotment_date" nullable:"true" doc:"allotment_date if known, else an ESTIMATE: close + 1 working day (SEBI T+3, NSE holidays). null if unknown"`
	ExpectedListingDate   *Date     `json:"expected_listing_date" nullable:"true" doc:"listing_date if known, else an ESTIMATE: close + 3 working days. null if unknown"`
	MinInvestment         *Decimal  `json:"min_investment" nullable:"true" doc:"price_max * coalesce(min_bid_quantity, lot_size): the cheapest valid bid; null if unknown"`
	LogoURL               *string   `json:"logo_url" nullable:"true" doc:"Company logo (PNG, JPG, WebP or SVG) on our storage; null = show initials instead"`
	Initials              string    `json:"initials" doc:"1-2 capital letters from company_name (e.g. GV), for when logo_url is null"`
}

// SubscriptionRow is one category / sub-category from ipo_subscription_latest.
type SubscriptionRow struct {
	Category    string    `json:"category"`
	SubCategory *string   `json:"sub_category" doc:"null when the category has no sub-category"`
	Quantity    int64     `json:"quantity" doc:"shares bid"`
	BidCount    int64     `json:"bid_count"`
	CapturedAt  time.Time `json:"captured_at"`
}
