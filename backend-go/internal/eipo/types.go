package eipo

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Text: string field jo kabhi number ya bool bhi aa sakta hai. Ek ajeeb field se poora jawab
// fail na ho. null = "".
type Text string

func (t *Text) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case bytes.Equal(b, []byte("null")):
		*t = ""
	case len(b) > 0 && b[0] == '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*t = Text(strings.TrimSpace(s))
	default:
		*t = Text(b) // number / bool jaisa aaya waisa
	}
	return nil
}

func (t Text) String() string { return string(t) }

// Number: JSON number ya string ("100", "1,50,000"). Khaali, null ya na padha jaane wala = invalid
// (error nahi). Raw me jo aaya woh bacha rehta hai.
type Number struct {
	raw   string
	value float64
	valid bool
}

func (n *Number) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	*n = Number{}
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	s := string(b)
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
	}
	n.raw = s
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		n.value, n.valid = f, true
	}
	return nil
}

func (n Number) MarshalJSON() ([]byte, error) {
	switch {
	case n.valid:
		return []byte(strconv.FormatFloat(n.value, 'f', -1, 64)), nil
	case n.raw == "":
		return []byte("null"), nil
	}
	return json.Marshal(n.raw)
}

// Float: value, aur kya valid hai.
func (n Number) Float() (float64, bool) { return n.value, n.valid }

// Raw: jaisa NSE ne bheja (string ke quotes ke bina). Kuch nahi aaya to "".
func (n Number) Raw() string { return n.raw }

// Positive: sirf 0 se badi valid value, warna nil.
func (n Number) Positive() *float64 {
	if !n.valid || n.value <= 0 {
		return nil
	}
	v := n.value
	return &v
}

// NewNumber: tests aur code ke liye.
func NewNumber(f float64) Number {
	return Number{raw: strconv.FormatFloat(f, 'f', -1, 64), value: f, valid: true}
}

// Flag: true/false, "Y"/"N", "YES"/"NO", "TRUE"/"FALSE", 1/0. Kuch aur = invalid.
type Flag struct {
	value bool
	valid bool
}

func (f *Flag) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	*f = Flag{}
	s := string(b)
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
	}
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "TRUE", "Y", "YES", "1":
		*f = Flag{value: true, valid: true}
	case "FALSE", "N", "NO", "0":
		*f = Flag{value: false, valid: true}
	}
	return nil
}

func (f Flag) MarshalJSON() ([]byte, error) {
	if !f.valid {
		return []byte("null"), nil
	}
	return json.Marshal(f.value)
}

// Bool: value, aur kya valid hai.
func (f Flag) Bool() (bool, bool) { return f.value, f.valid }

// IsTrue: sirf pakka true.
func (f Flag) IsTrue() bool { return f.valid && f.value }

// --- ipomaster ----------------------------------------------------------------

type CategoryDetail struct {
	Code           Text `json:"code"`
	StartTime      Text `json:"startTime"`
	EndTime        Text `json:"endTime"`
	LastDayEndTime Text `json:"lastDayEndTime"`
}

type SubCategorySetting struct {
	CaCode        Text   `json:"caCode"`
	SubCatCode    Text   `json:"subCatCode"`
	MinValue      Number `json:"minValue"`
	MaxValue      Number `json:"maxValue"`
	AllowCutOff   Flag   `json:"allowCutOff"`
	DiscountType  Text   `json:"discountType"`
	DiscountPrice Number `json:"discountPrice"`
	MaxQuantity   Number `json:"maxQuantity"`
	AllowUpi      Flag   `json:"allowUpi"`
	MaxUpiLimit   Number `json:"maxUpiLimit"`
}

// IPOMaster: /v1/ipomaster ki ek row. Tareekhein "dd-MM-yyyy", samay "HH:mm:ss" (IST): ParseDate,
// ParseTime se padho. Raw = NSE ki asli row.
type IPOMaster struct {
	Symbol              Text                 `json:"symbol"`
	Name                Text                 `json:"name"`
	IssueType           Text                 `json:"issueType"`
	SubType             Text                 `json:"subType"`
	LotSize             Number               `json:"lotSize"`
	MinBidQuantity      Number               `json:"minBidQuantity"`
	FaceValue           Number               `json:"faceValue"`
	MinPrice            Number               `json:"minPrice"`
	MaxPrice            Number               `json:"maxPrice"`
	TickSize            Number               `json:"tickSize"`
	CutoffPrice         Number               `json:"cutOffPrice"` // NSE production yahi key bhejta hai
	BiddingStartDate    Text                 `json:"biddingStartDate"`
	BiddingEndDate      Text                 `json:"biddingEndDate"`
	DailyStartTime      Text                 `json:"dailyStartTime"`
	DailyEndTime        Text                 `json:"dailyEndTime"`
	ISIN                Text                 `json:"isin"`
	IssueSize           Number               `json:"issueSize"` // shares (production data se pakka)
	Registrar           Text                 `json:"registrar"`
	T1ModStartDate      Text                 `json:"t1ModStartDate"`
	T1ModEndDate        Text                 `json:"t1ModEndDate"`
	T1ModStartTime      Text                 `json:"t1ModStartTime"`
	T1ModEndTime        Text                 `json:"t1ModEndTime"`
	CategoryDetails     []CategoryDetail     `json:"categoryDetails"`
	SubCategorySettings []SubCategorySetting `json:"subCategorySettings"`

	Raw json.RawMessage `json:"-"`
}

func (m *IPOMaster) UnmarshalJSON(b []byte) error {
	type plain IPOMaster
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*m = IPOMaster(p)
	m.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// --- query server ---------------------------------------------------------------

// Demand: ek price point par bids. CutOffIndicator true ho to Price ka matlab nahi.
type Demand struct {
	CutOffIndicator    Flag   `json:"cutOffIndicator"`
	Series             Text   `json:"series"`
	Price              Number `json:"price"`
	AbsoluteQuantity   Number `json:"absoluteQuantity"`
	CumulativeQuantity Number `json:"cumulativeQuantity"`
	AbsoluteBidCount   Number `json:"absoluteBidCount"`
	CumulativeBidCount Number `json:"cumulativeBidCount"`

	Raw json.RawMessage `json:"-"`
}

func (d *Demand) UnmarshalJSON(b []byte) error {
	type plain Demand
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = Demand(p)
	d.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// Catwise: category / sub-category ki kul demand. NSE key kabhi "subCategory", kabhi
// "subcategory" bhejta hai: dono padhte hain.
type Catwise struct {
	Category    Text   `json:"category"`
	SubCategory Text   `json:"subCategory"`
	Quantity    Number `json:"quantity"`
	BidCount    Number `json:"bidCount"`

	Raw json.RawMessage `json:"-"`
}

func (c *Catwise) UnmarshalJSON(b []byte) error {
	var p struct {
		Category    Text   `json:"category"`
		SubCategory Text   `json:"subCategory"`
		Subcategory Text   `json:"subcategory"`
		Quantity    Number `json:"quantity"`
		BidCount    Number `json:"bidCount"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	sub := p.SubCategory
	if sub == "" {
		sub = p.Subcategory
	}
	*c = Catwise{Category: p.Category, SubCategory: sub, Quantity: p.Quantity, BidCount: p.BidCount,
		Raw: append(json.RawMessage(nil), b...)}
	return nil
}

// Int64: raw se poora integer (float64 ki precision ke bina; bid reference 16 ank tak). Na ho = false.
func (n Number) Int64() (int64, bool) {
	s := strings.ReplaceAll(n.raw, ",", "")
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i, true
	}
	if n.valid && n.value == math.Trunc(n.value) && math.Abs(n.value) < 1<<53 {
		return int64(n.value), true // "123.0" jaisa
	}
	return 0, false
}
