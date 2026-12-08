package ipsync

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Row: ipomaster ki ek kaam ki (equity) row, likhne ke liye taiyaar.
type Row struct {
	Fields eipo.IPOFields
	Raw    json.RawMessage
	Status string // naye row ke liye (listing date nahi); maujooda rows ka status SQL nikalta hai
}

// Key: ipo_sources ki key (source='nse').
func (r Row) Key() SourceKey {
	return SourceKey{Symbol: r.Fields.Symbol, OpenDate: DateString(r.Fields.OpenDate)}
}

// SourceKey: (source_symbol, open_date).
type SourceKey struct {
	Symbol   string
	OpenDate string // YYYY-MM-DD
}

// Prepare: ipomaster -> equity rows. skipped = DEBT/RIGHTS/adhuri rows; dups = ek hi
// (symbol, open_date) dobara aaya (pehla rakha).
func Prepare(master []eipo.IPOMaster, today time.Time) (rows []Row, skipped, skipTest, dups int) {
	seen := map[SourceKey]bool{}
	for _, m := range master {
		f, ok := eipo.ParseIPOMaster(m)
		if !ok {
			skipped++
			continue
		}
		if IsTestSymbol(f.Symbol) {
			skipTest++
			continue
		}
		r := Row{Fields: f, Raw: m.Raw, Status: Status(&f.OpenDate, f.CloseDate, nil, today)}
		if seen[r.Key()] {
			dups++
			continue
		}
		seen[r.Key()] = true
		rows = append(rows, r)
	}
	return rows, skipped, skipTest, dups
}

// IsTestSymbol: NSE production ipomaster me test IPO bhi bhejta hai (TESTSMEAPI jaise); "TEST" se
// shuru hone wale symbol kabhi nahi likhte.
func IsTestSymbol(symbol string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(symbol)), "TEST")
}

// OpenForBidding: aaj bidding me khule (open <= aaj <= close).
func (r Row) OpenForBidding(today time.Time) bool {
	return Status(&r.Fields.OpenDate, r.Fields.CloseDate, nil, today) == "open"
}

// dataColumns: sync ipos me sirf yahi likhta hai (issue_type/primary_source sirf naye row me).
var dataColumns = []string{
	"company_name", "symbol", "isin", "board", "price_min", "price_max", "face_value",
	"lot_size", "issue_size_shares", "registrar", "open_date", "close_date", "min_bid_quantity",
}

// values: dataColumns ke kram me. nil = NSE ne nahi diya (SQL coalesce purani value rakhta hai).
func (r Row) values() []any {
	f := r.Fields
	var closeDate *string
	if f.CloseDate != nil {
		s := DateString(*f.CloseDate)
		closeDate = &s
	}
	return []any{
		f.CompanyName, f.Symbol, f.ISIN, f.Board, f.PriceMin, f.PriceMax, f.FaceValue,
		f.LotSize, f.IssueSizeShares, f.Registrar, DateString(f.OpenDate), closeDate, f.MinBidQuantity,
	}
}

// Parsed: ipo_sources.parsed (sirf jo NSE ne diya; purane keys SQL me bache rehte hain).
func (r Row) Parsed() map[string]any {
	out := map[string]any{}
	for i, v := range r.values() {
		if !isNil(v) {
			out[dataColumns[i]] = deref(v)
		}
	}
	return out
}

// InsertFieldSources: naye row ka field_sources: diye gaye fields "nse", status "derived".
func (r Row) InsertFieldSources() map[string]string {
	out := map[string]string{"status": "derived"}
	for k := range r.Parsed() {
		out[k] = "nse"
	}
	return out
}

func isNil(v any) bool {
	switch p := v.(type) {
	case *string:
		return p == nil
	case *float64:
		return p == nil
	case *int64:
		return p == nil
	}
	return v == nil
}

func deref(v any) any {
	switch p := v.(type) {
	case *string:
		return *p
	case *float64:
		return *p
	case *int64:
		return *p
	}
	return v
}

// Detail: report ke liye ek line (status naye row ka; SQL refresh baad me badal sakta hai).
func (r Row) Detail() string {
	f := r.Fields
	num := func(p *float64) string {
		if p == nil {
			return "-"
		}
		return strconv.FormatFloat(*p, 'f', -1, 64)
	}
	whole := func(p *int64) string {
		if p == nil {
			return "-"
		}
		return strconv.FormatInt(*p, 10)
	}
	closeDate := "-"
	if f.CloseDate != nil {
		closeDate = DateString(*f.CloseDate)
	}
	return fmt.Sprintf("%s %s close %s price %s-%s lot %s min_bid %s shares %s", f.Board, r.Status, closeDate,
		num(f.PriceMin), num(f.PriceMax), whole(f.LotSize), whole(f.MinBidQuantity), whole(f.IssueSizeShares))
}

// --- subscription ----------------------------------------------------------------

// Snapshot: catwise ki ek row, ipo_subscription_snapshots ke liye.
type Snapshot struct {
	Category    string
	SubCategory string // khaali = ''
	Quantity    int64
	BidCount    int64
}

// Snapshots: catwise -> snapshots. Khaali category skip; quantity/bid na ho to 0.
func Snapshots(rows []eipo.Catwise) []Snapshot {
	out := []Snapshot{}
	for _, c := range rows {
		cat := strings.ToUpper(strings.TrimSpace(string(c.Category)))
		if cat == "" {
			continue
		}
		out = append(out, Snapshot{
			Category:    cat,
			SubCategory: strings.ToUpper(strings.TrimSpace(string(c.SubCategory))),
			Quantity:    whole(c.Quantity),
			BidCount:    whole(c.BidCount),
		})
	}
	return out
}

func whole(n eipo.Number) int64 {
	if v, ok := n.Float(); ok && v > 0 && v < 9e18 {
		return int64(v)
	}
	return 0
}
