package eipo

// Bid lagane wali calls (EIPO-WEB API v1.20.7): transactions/add, transactions/fetch,
// allotment/fetch, allotment/{from}/{to}.
//
// Niyam:
//   - transactions/add KABHI dobara nahi bheja jaata: na 401 par, na timeout par. Pakka jawab na
//     mile to ErrUnknownOutcome; bulane wala transactions/fetch se pata kare.
//   - NSE jawab me PAN, UPI, DP/BO id, naam wapas bhejta hai. Hamare types unhe padhte hi nahi,
//     isliye woh kabhi log/DB tak nahi pahunchte. Raw body nahi rakhte; galti par sirf MaskBody
//     (investor values aur token "****") Error.Body me, taaki wajah pata chale.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// BidRequest: ek bid (NSE "bids[]").
type BidRequest struct {
	ActivityType       string // new | modify | cancel
	BidReferenceNumber int64  // modify/cancel me zaroori; new me 0
	Quantity           int64
	AtCutOff           bool
	Price              string // "106" ya "105.50"; cut-off par khaali
	Amount             string // quantity × price (cut-off par × cutoff price)
	Remark             string // 30 tak; hamari bid id
}

// AddRequest: transactions/add. Investor fields Sensitive hain: print/log me "****".
// Hamesha UPI bid: upiFlag Y, allotmentMode demat, nonASBA false; bankCode/locationCode nahi bhejte.
type AddRequest struct {
	Symbol            string
	ApplicationNumber string
	Category          string // IND
	ClientName        Sensitive
	Depository        string    // NSDL | CDSL
	DPID              Sensitive // NSDL: IN + 6 ank; CDSL: khaali
	ClientBenID       Sensitive // NSDL 8 ank, CDSL 16 ank
	PAN               Sensitive
	UPI               Sensitive
	Timestamp         string // modify/cancel: pichhle jawab ka timestamp
	Bids              []BidRequest
}

var (
	decimalRe  = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$`)
	symbolRe   = regexp.MustCompile(`^[A-Z0-9&_-]{1,12}$`)
	appNoRe    = regexp.MustCompile(`^[A-Z0-9]{1,16}$`)
	panFullRe  = regexp.MustCompile(`^[A-Z]{5}[0-9]{4}[A-Z]$`)
	dpIDFullRe = regexp.MustCompile(`^IN[0-9]{6}$`)
	upiFullRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{2,40}@[A-Za-z][A-Za-z0-9]{1,19}$`)
)

// check: NSE ke field type/length (403 se bachne ke liye). Business niyam (price band, lot ...)
// bulane wale ka kaam. Error me koi value nahi.
func (r *AddRequest) check() error {
	bad := func(field string) error {
		return &Error{Op: "add", Msg: "request galat: " + field, Kind: ErrRejected, local: true}
	}
	switch {
	case !symbolRe.MatchString(r.Symbol):
		return bad("symbol")
	case !appNoRe.MatchString(r.ApplicationNumber):
		return bad("applicationNumber")
	case r.Category == "" || len(r.Category) > 5:
		return bad("category")
	case len(r.ClientName.Reveal()) > 50:
		return bad("clientName")
	case !panFullRe.MatchString(r.PAN.Reveal()):
		return bad("pan")
	case len(r.UPI.Reveal()) > 45 || !upiFullRe.MatchString(r.UPI.Reveal()):
		return bad("upi")
	case len(r.Bids) == 0 || len(r.Bids) > 3:
		return bad("bids")
	}
	ben := r.ClientBenID.Reveal()
	switch r.Depository {
	case "NSDL":
		if !dpIDFullRe.MatchString(r.DPID.Reveal()) || len(ben) != 8 || !allDigits(ben) {
			return bad("dpId/clientBenId")
		}
	case "CDSL":
		if len(ben) != 16 || !allDigits(ben) {
			return bad("clientBenId")
		}
	default:
		return bad("depository")
	}
	for i, b := range r.Bids {
		f := func(name string) error { return bad(fmt.Sprintf("bids[%d].%s", i, name)) }
		switch b.ActivityType {
		case "new":
			if b.BidReferenceNumber != 0 {
				return f("bidReferenceNumber")
			}
		case "modify", "cancel":
			if b.BidReferenceNumber <= 0 || r.Timestamp == "" {
				return f("bidReferenceNumber/timestamp")
			}
		default:
			return f("activityType")
		}
		if b.Quantity <= 0 || b.Quantity > 1e12 {
			return f("quantity")
		}
		if b.AtCutOff != (b.Price == "") || (b.Price != "" && !decimalRe.MatchString(b.Price)) {
			return f("price")
		}
		if !decimalRe.MatchString(b.Amount) {
			return f("amount")
		}
		if len(b.Remark) > 30 {
			return f("remark")
		}
	}
	return nil
}

// Check: wahi jaanch jo AddTransaction bhejne se pehle karta hai (dry run ke liye).
func (r *AddRequest) Check() error { return r.check() }

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// addBody / addBid: NSE ka JSON, usi kram aur shape me jo production par chali request ka tha
// (testdata/add_request.json). Khaali field bheje hi nahi jaate (null bhi nahi); clientBenId
// string hai (aage ke 0 bache rahein). clientName aur remark us request me nahi the, isliye nahi
// bhejte (BidRequest.Remark sirf dry run ke nakli jawab ke liye). Sirf yahin asli investor values nikalti hain.
type addBody struct {
	Symbol            string   `json:"symbol"`
	ApplicationNumber string   `json:"applicationNumber"`
	Category          string   `json:"category"`
	Depository        string   `json:"depository"`
	DPID              string   `json:"dpId,omitempty"` // sirf NSDL
	ClientBenID       string   `json:"clientBenId"`
	NonASBA           bool     `json:"nonASBA"`
	PAN               string   `json:"pan"`
	AllotmentMode     string   `json:"allotmentMode"`
	UPIFlag           string   `json:"upiFlag"`
	UPI               string   `json:"upi"`
	Timestamp         string   `json:"timestamp,omitempty"` // sirf modify/cancel
	Bids              []addBid `json:"bids"`
}

type addBid struct {
	ActivityType       string      `json:"activityType"`
	BidReferenceNumber int64       `json:"bidReferenceNumber,omitempty"` // sirf modify/cancel
	Quantity           int64       `json:"quantity"`
	AtCutOff           bool        `json:"atCutOff"`
	Price              json.Number `json:"price,omitempty"` // cut-off par nahi
	Amount             json.Number `json:"amount"`
}

// plainDecimal: "14896.00" -> 14896, "105.50" -> 105.5 (NSE ko chali request me amount aisa hi tha).
func plainDecimal(s string) json.Number {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return json.Number(s)
}

func (r *AddRequest) body() addBody {
	bids := make([]addBid, 0, len(r.Bids))
	for _, b := range r.Bids {
		ab := addBid{ActivityType: b.ActivityType, Quantity: b.Quantity, AtCutOff: b.AtCutOff,
			Amount: plainDecimal(b.Amount)}
		if b.BidReferenceNumber > 0 {
			ab.BidReferenceNumber = b.BidReferenceNumber
		}
		if b.Price != "" {
			ab.Price = plainDecimal(b.Price)
		}
		bids = append(bids, ab)
	}
	out := addBody{
		Symbol: r.Symbol, ApplicationNumber: r.ApplicationNumber, Category: r.Category,
		Depository: r.Depository, ClientBenID: r.ClientBenID.Reveal(),
		PAN: r.PAN.Reveal(), AllotmentMode: "demat", UPIFlag: "Y", UPI: r.UPI.Reveal(),
		Timestamp: r.Timestamp, Bids: bids,
	}
	if r.Depository == "NSDL" {
		out.DPID = r.DPID.Reveal()
	}
	return out
}

// Bid: jawab ki ek bid.
type Bid struct {
	ActivityType       Text   `json:"activityType"`
	BidReferenceNumber Number `json:"bidReferenceNumber"`
	Quantity           Number `json:"quantity"`
	AtCutOff           Flag   `json:"atCutOff"`
	Price              Number `json:"price"`
	Amount             Number `json:"amount"`
	Remark             Text   `json:"remark"`
	Status             Text   `json:"status"`
	ReasonCode         Number `json:"reasonCode"`
	Reason             Text   `json:"reason"`
}

// Transaction: add/fetch ka jawab. Investor fields jaan-boojh kar nahi padhe jaate.
type Transaction struct {
	Symbol               Text   `json:"symbol"`
	ApplicationNumber    Text   `json:"applicationNumber"`
	Category             Text   `json:"category"`
	DPVerStatusFlag      Text   `json:"dpVerStatusFlag"` // P / S / F
	DPVerFailCode        Text   `json:"dpVerFailCode"`
	DPVerReason          Text   `json:"dpVerReason"`
	UPIPaymentStatusFlag Number `json:"upiPaymentStatusFlag"`
	UPIAmtBlocked        Number `json:"upiAmtBlocked"`
	Timestamp            Text   `json:"timestamp"`
	Status               Text   `json:"status"` // success / failed
	ReasonCode           Number `json:"reasonCode"`
	Reason               Text   `json:"reason"`
	Bids                 []Bid  `json:"bids"`
}

// Succeeded: NSE ne application "success" kaha.
func (t *Transaction) Succeeded() bool { return strings.EqualFold(string(t.Status), "success") }

// CleanReason: NSE ka reason log/DB/user ke layak: chhota, bina control characters, bina PII.
func CleanReason(s string) string { return RedactPII(reasonText(s, "")) }

// AddTransaction: ek baar POST transactions/add. Kabhi dobara nahi.
//
//   - nil error: NSE ka jawab mila (Status success ya failed; bids ke apne status).
//   - NotSent(err): request gayi hi nahi (field galat, login nahi hua, context pehle band).
//   - ErrRejected: NSE ne HTTP 4xx diya (403 = field type/length). Order nahi laga.
//   - ErrUnknownOutcome: bheja gaya par pakka jawab nahi. transactions/fetch se pata karo.
func (c *Client) AddTransaction(ctx context.Context, r *AddRequest) (*Transaction, error) {
	t, err := c.addTransaction(ctx, r)
	return t, c.scrub(err)
}

func (c *Client) addTransaction(ctx context.Context, r *AddRequest) (*Transaction, error) {
	const op = "add"
	if err := r.check(); err != nil {
		return nil, err
	}
	tok, err := c.ensureToken(ctx, op)
	if err != nil {
		return nil, markLocal(err)
	}
	if err := c.limit(ctx, op); err != nil {
		return nil, err
	}
	h := http.Header{}
	h.Set("Access-Token", tok)
	status, data, err := c.do(ctx, http.MethodPost, c.webURL("transactions/add"), op, h, r.body())
	switch {
	case err == nil:
	case NotSent(err):
		return nil, err
	case errors.Is(err, ErrRateLimited): // HTTP 429: NSE ne liya hi nahi
		return nil, recast(err, "rate limit (HTTP 429)", ErrRejected)
	default:
		return nil, unknown(err)
	}
	switch {
	case status == http.StatusUnauthorized:
		// Session gaya: token hatao (agli call naya login), par add dobara NAHI.
		c.dropToken(tok)
		return nil, (&Error{Op: op, Msg: "HTTP 401 (session); dobara nahi bheja", Kind: ErrUnknownOutcome}).withBody(status, data)
	case status >= 500 || status < 200:
		return nil, (&Error{Op: op, Msg: fmt.Sprintf("HTTP %d", status), Kind: ErrUnknownOutcome}).withBody(status, data)
	case status >= 300:
		return nil, (&Error{Op: op, Msg: fmt.Sprintf("HTTP %d", status), Kind: ErrRejected}).withBody(status, data)
	}
	if emptyOK(status, data) {
		// Session gira: token hatao (agli call naya login kare). add dobara nahi bhejte: nateeja pakka nahi.
		c.dropToken(tok)
		return nil, (&Error{Op: op, Msg: "khaali jawab (session); dobara nahi bheja", Kind: ErrUnknownOutcome}).withBody(status, data)
	}
	t, err := decode[Transaction](op, data)
	if err != nil || t.Status == "" {
		return nil, (&Error{Op: op, Msg: "jawab samajh nahi aaya", Kind: ErrUnknownOutcome}).withBody(status, data)
	}
	return t, nil
}

func unknown(err error) error {
	var e *Error
	msg := "jawab nahi mila"
	if errors.As(err, &e) {
		msg = e.Msg
	}
	return recast(err, msg+"; dobara nahi bheja", ErrUnknownOutcome)
}

// recast: add ki galti naye Msg/Kind ke saath; HTTP/transport/body ki pehchaan saath rehti hai.
func recast(err error, msg string, kind error) *Error {
	out := &Error{cause: errors.Unwrap(err)}
	var e *Error
	if errors.As(err, &e) {
		c := *e
		out = &c
	}
	out.Op, out.Msg, out.Kind = "add", msg, kind
	return out
}

// markLocal: login wagairah ki galti: add request NSE tak nahi gayi.
func markLocal(err error) error {
	var e *Error
	if errors.As(err, &e) {
		c := *e
		c.local = true
		return &c
	}
	return &Error{Op: "add", Msg: "login nahi hua", local: true, cause: err}
}

type transactionsResponse struct {
	Status       Text            `json:"status"`
	Reason       Text            `json:"reason"`
	Transactions json.RawMessage `json:"transactions"`
}

// noRecordReason: NSE "record nahi mila" kai tarah kehta hai: "No Records Found", "No data found."
// (production par dekha, 2026-12-09), "Record not exist." (doc, code 209).
func noRecordReason(reason string) bool {
	s := strings.ToLower(strings.TrimSpace(reason))
	for _, p := range []string{"no record", "no data found", "record not exist"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// FetchTransactions: POST transactions/fetch {symbol, applicationNumber}. NSE "No Records Found"
// kahe = ErrNoRecords (khaali list nahi), taaki "nahi mili" aur "pata nahi" alag rahein.
func (c *Client) FetchTransactions(ctx context.Context, symbol, applicationNumber string) ([]Transaction, error) {
	rows, err := c.fetchTransactions(ctx, symbol, applicationNumber)
	return rows, c.scrub(err)
}

func (c *Client) fetchTransactions(ctx context.Context, symbol, applicationNumber string) ([]Transaction, error) {
	data, err := c.webCall(ctx, "fetch", http.MethodPost, "transactions/fetch",
		map[string]string{"symbol": symbol, "applicationNumber": applicationNumber})
	if err != nil {
		return nil, err
	}
	r, err := decode[transactionsResponse]("fetch", data)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(string(r.Status), "success") && noRecordReason(string(r.Reason)) {
		return nil, ErrNoRecords
	}
	out, err := rows[Transaction]("fetch", r.Status, r.Reason, r.Transactions)
	var e *Error
	if errors.As(err, &e) {
		e.withBody(http.StatusOK, data) // NSE ne mana kiya / list na samjhi: poora (masked) jawab saath
	}
	return out, err
}

// Allotment: ek application ka nateeja. panNumber jaan-boojh kar nahi padha jaata.
type Allotment struct {
	Symbol            Text   `json:"symbol"`
	NameOfSecurity    Text   `json:"nameOfSecurity"`
	ApplicationNumber Text   `json:"applicationNumber"`
	AllotedQuantity   Number `json:"allotedQuantity"`
	Price             Number `json:"price"`
}

// FetchAllotment: POST allotment/fetch {symbol, applicationNumber}. Abhi nahi = khaali list.
func (c *Client) FetchAllotment(ctx context.Context, symbol, applicationNumber string) ([]Allotment, error) {
	data, err := c.webCall(ctx, "allotment-fetch", http.MethodPost, "allotment/fetch",
		map[string]string{"symbol": symbol, "applicationNumber": applicationNumber})
	if err != nil {
		return nil, c.scrub(err)
	}
	r, err := decode[transactionsResponse]("allotment-fetch", data)
	if err != nil {
		return nil, c.scrub(err)
	}
	out, err := rows[Allotment]("allotment-fetch", r.Status, r.Reason, r.Transactions)
	return out, c.scrub(err)
}

// AllotmentWindow: GET allotment/{from}/{to} (IST, dd-MM-yyyy HH:mm:ss). Is client se 15 min me
// ek hi baar; doosri baar NSE tak jaaye bina ErrRateLimited. NSE ek baar me 25000 tak deta hai.
func (c *Client) AllotmentWindow(ctx context.Context, from, to time.Time) ([]Allotment, error) {
	const op = "allotment-window"
	if !from.Before(to) {
		return nil, &Error{Op: op, Msg: "from, to se pehle hona chahiye", local: true}
	}
	if err := c.reserveWindow(); err != nil {
		return nil, err
	}
	// Doc jaisa: space = %20, ":" waisa hi (01-08-2024%2009:30:00).
	path := "allotment/" + url.PathEscape(from.In(IST).Format(DateTimeLayout)) + "/" + url.PathEscape(to.In(IST).Format(DateTimeLayout))
	data, err := c.webCall(ctx, op, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	r, err := decode[transactionsResponse](op, data)
	if err != nil {
		return nil, err
	}
	// "No data found." / "Record not exist." = is window me abhi koi nateeja nahi (galti nahi).
	if !strings.EqualFold(string(r.Status), "success") && noRecordReason(string(r.Reason)) {
		return nil, nil
	}
	return rows[Allotment](op, r.Status, r.Reason, r.Transactions)
}
