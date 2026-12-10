package eipo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Nakli investor (kisi asli vyakti ka nahi).
const (
	testPAN  = "ABCPE1234F"
	testUPI  = "investor.one@okbank"
	testDP   = "IN301234"
	testBen  = "01234567"
	testName = "Test Investor"
)

type routes = map[string]func(http.ResponseWriter, *http.Request, int)

func addRequest() *AddRequest {
	return &AddRequest{
		Symbol: "GUJVICTORY", ApplicationNumber: "KAS000000000123", Category: "IND",
		ClientName: NewSensitive(testName), Depository: "NSDL", DPID: NewSensitive(testDP),
		ClientBenID: NewSensitive(testBen), PAN: NewSensitive(testPAN), UPI: NewSensitive(testUPI),
		Bids: []BidRequest{
			{ActivityType: "new", Quantity: 98, Price: "150", Amount: "14700", Remark: "b1"},
			{ActivityType: "new", Quantity: 196, AtCutOff: true, Amount: "29792", Remark: "b2"},
		},
	}
}

// addResponse: NSE jaisa jawab, investor fields echo ke saath.
func addResponse(status string, bidStatuses ...string) map[string]any {
	bids := []map[string]any{}
	for i, s := range bidStatuses {
		bids = append(bids, map[string]any{"activityType": "new", "bidReferenceNumber": 2026120900000011 + i,
			"quantity": 98, "atCutOff": false, "price": 150, "amount": 14700, "remark": fmt.Sprintf("b%d", i+1),
			"status": s, "reasonCode": map[bool]int{true: 0, false: 202}[s == "success"],
			"reason": map[bool]string{true: "", false: "Price above range for " + testPAN}[s == "success"]})
	}
	return map[string]any{
		"symbol": "GUJVICTORY", "applicationNumber": "KAS000000000123", "category": "IND",
		"clientName": testName, "depository": "NSDL", "dpId": testDP, "clientBenId": 1234567,
		"pan": testPAN, "upi": testUPI, "upiFlag": "Y", "allotmentMode": "demat",
		"dpVerStatusFlag": "P", "dpVerFailCode": nil, "dpVerReason": nil,
		"upiPaymentStatusFlag": 0, "upiAmtBlocked": nil, "timestamp": "09-12-2026 10:15:02",
		"status": status, "reasonCode": 0, "reason": "", "bids": bids,
	}
}

func assertNoPII(t *testing.T, s string) {
	t.Helper()
	for _, v := range []string{testPAN, testUPI, testDP, testBen, "1234567", testName} {
		if strings.Contains(s, v) {
			t.Fatalf("PII %q in %q", v, s)
		}
	}
}

func TestAddSendsExactBodyAndParsesResponse(t *testing.T) {
	var body map[string]any
	var token string
	c, nse, _ := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/transactions/add": func(w http.ResponseWriter, r *http.Request, _ int) {
			token = r.Header.Get("Access-Token")
			if r.Method != http.MethodPost {
				t.Errorf("method %s", r.Method)
			}
			b, _ := io.ReadAll(r.Body)
			dec := json.NewDecoder(bytes.NewReader(b))
			dec.UseNumber()
			_ = dec.Decode(&body)
			writeJSON(w, addResponse("success", "success", "success"))
		},
	})
	tx, err := c.AddTransaction(context.Background(), addRequest())
	if err != nil {
		t.Fatal(err)
	}
	if token != "t1" || nse.count("/v1/transactions/add") != 1 {
		t.Fatal(token)
	}
	want := map[string]any{
		"symbol": "GUJVICTORY", "applicationNumber": "KAS000000000123", "category": "IND",
		"depository": "NSDL", "dpId": testDP, "clientBenId": testBen,
		"pan": testPAN, "upi": testUPI, "upiFlag": "Y", "allotmentMode": "demat", "nonASBA": false,
	}
	// Khaali field bheje hi nahi jaate (null bhi nahi).
	for _, k := range []string{"bankCode", "locationCode", "referenceNumber", "timestamp", "clientName"} {
		if _, ok := body[k]; ok {
			t.Errorf("%s bheja gaya", k)
		}
	}
	for k, v := range want {
		if fmt.Sprint(body[k]) != fmt.Sprint(v) {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
	bids := body["bids"].([]any)
	b1, b2 := bids[0].(map[string]any), bids[1].(map[string]any)
	if b1["price"] != json.Number("150") || b1["amount"] != json.Number("14700") || b1["atCutOff"] != false ||
		b1["bidReferenceNumber"] != nil || len(b1) != 5 || b1["activityType"] != "new" || b1["quantity"] != json.Number("98") {
		t.Fatalf("bid1 %v", b1)
	}
	if _, hasPrice := b2["price"]; hasPrice || b2["atCutOff"] != true || b2["amount"] != json.Number("29792") {
		t.Fatalf("bid2 %v", b2)
	}

	if !tx.Succeeded() || tx.DPVerStatusFlag != "P" || tx.Timestamp != "09-12-2026 10:15:02" || len(tx.Bids) != 2 {
		t.Fatalf("%+v", tx)
	}
	if ref, ok := tx.Bids[1].BidReferenceNumber.Int64(); !ok || ref != 2026120900000012 {
		t.Fatalf("ref %d", ref)
	}
	if f, ok := tx.UPIPaymentStatusFlag.Float(); !ok || f != 0 {
		t.Fatal("upi flag")
	}
	// Jawab ke investor fields struct me aate hi nahi.
	assertNoPII(t, fmt.Sprintf("%+v %#v", tx, tx))
	j, _ := json.Marshal(tx)
	assertNoPII(t, string(j))
}

func TestAddFailedWithPartialBidsIsNotAnError(t *testing.T) {
	c, _, _ := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/transactions/add": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, addResponse("failed", "success", "failed"))
		},
	})
	tx, err := c.AddTransaction(context.Background(), addRequest())
	if err != nil || tx.Succeeded() || tx.Bids[0].Status != "success" || tx.Bids[1].Status != "failed" {
		t.Fatalf("%+v %v", tx, err)
	}
	if code, _ := tx.Bids[1].ReasonCode.Int64(); code != 202 {
		t.Fatal(code)
	}
	if r := CleanReason(string(tx.Bids[1].Reason)); r != "Price above range for ****" {
		t.Fatalf("%q", r)
	}
}

func TestAddTimeoutIsUnknownAndSentOnce(t *testing.T) {
	c, nse, _ := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/transactions/add": func(_ http.ResponseWriter, r *http.Request, _ int) {
			hang(r) // NSE ne jawab nahi diya
		},
	}, WithHTTPClient(&http.Client{Timeout: 200 * time.Millisecond}))
	_, err := c.AddTransaction(context.Background(), addRequest())
	if !errors.Is(err, ErrUnknownOutcome) || NotSent(err) {
		t.Fatalf("err = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	c2, nse2, _ := newClient(t, routes{
		"/v1/login":            loginOK("t1"),
		"/v1/transactions/add": func(_ http.ResponseWriter, r *http.Request, _ int) { hang(r) },
	})
	_, err = c2.AddTransaction(ctx, addRequest())
	if !errors.Is(err, ErrUnknownOutcome) {
		t.Fatalf("ctx deadline: %v", err)
	}
	if nse.count("/v1/transactions/add") != 1 || nse2.count("/v1/transactions/add") != 1 {
		t.Fatal("add dobara gaya")
	}
	assertNoPII(t, err.Error())
}

func TestAdd401IsUnknownNeverResent(t *testing.T) {
	c, nse, _ := newClient(t, routes{
		"/v1/login":            loginOK("t1", "t2"),
		"/v1/transactions/add": status(401),
		"/v1/transactions/fetch": func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Header.Get("Access-Token") != "t2" {
				t.Errorf("fetch token %q", r.Header.Get("Access-Token"))
			}
			writeJSON(w, map[string]any{"status": "failed", "reason": "No Records Found"})
		},
	})
	_, err := c.AddTransaction(context.Background(), addRequest())
	if !errors.Is(err, ErrUnknownOutcome) || nse.count("/v1/transactions/add") != 1 || nse.count("/v1/login") != 1 {
		t.Fatalf("err=%v add=%d login=%d", err, nse.count("/v1/transactions/add"), nse.count("/v1/login"))
	}
	// Agli call naye token se.
	txs, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123")
	if !errors.Is(err, ErrNoRecords) || txs != nil || nse.count("/v1/login") != 2 {
		t.Fatalf("%v %v", txs, err)
	}
}

func TestAddHTTPStatusKinds(t *testing.T) {
	cases := map[string]struct {
		h    func(http.ResponseWriter, *http.Request, int)
		kind error
	}{
		"500":      {status(500), ErrUnknownOutcome},
		"502":      {status(502), ErrUnknownOutcome},
		"403":      {status(403), ErrRejected},
		"400":      {status(400), ErrRejected},
		"429":      {status(429), ErrRejected},
		"html 200": {func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte("<html>")) }, ErrUnknownOutcome},
		"empty {}": {func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte("{}")) }, ErrUnknownOutcome},
	}
	for name, tc := range cases {
		c, nse, _ := newClient(t, routes{"/v1/login": loginOK("t1"), "/v1/transactions/add": tc.h})
		_, err := c.AddTransaction(context.Background(), addRequest())
		if !errors.Is(err, tc.kind) || nse.count("/v1/transactions/add") != 1 {
			t.Errorf("%s: err=%v count=%d", name, err, nse.count("/v1/transactions/add"))
		}
	}
}

func TestAddInvalidRequestNeverSent(t *testing.T) {
	mut := map[string]func(r *AddRequest){
		"pan":          func(r *AddRequest) { r.PAN = NewSensitive("ABCPE1234") },
		"upi":          func(r *AddRequest) { r.UPI = NewSensitive("no-at-sign") },
		"upi long":     func(r *AddRequest) { r.UPI = NewSensitive(strings.Repeat("a", 40) + "@okbank") },
		"nsdl dp":      func(r *AddRequest) { r.DPID = NewSensitive("12345678") },
		"nsdl ben":     func(r *AddRequest) { r.ClientBenID = NewSensitive("1234567") },
		"cdsl ben":     func(r *AddRequest) { r.Depository = "CDSL"; r.ClientBenID = NewSensitive("12345678") },
		"depository":   func(r *AddRequest) { r.Depository = "XYZ" },
		"app number":   func(r *AddRequest) { r.ApplicationNumber = "KAS-1" },
		"app too long": func(r *AddRequest) { r.ApplicationNumber = strings.Repeat("A", 17) },
		"symbol":       func(r *AddRequest) { r.Symbol = "" },
		"name":         func(r *AddRequest) { r.ClientName = NewSensitive(strings.Repeat("a", 51)) },
		"no bids":      func(r *AddRequest) { r.Bids = nil },
		"4 bids":       func(r *AddRequest) { r.Bids = append(r.Bids, r.Bids...) },
		"price 3dp":    func(r *AddRequest) { r.Bids[0].Price = "150.005" },
		"price+cutoff": func(r *AddRequest) { r.Bids[0].AtCutOff = true },
		"no price":     func(r *AddRequest) { r.Bids[0].Price = "" },
		"amount":       func(r *AddRequest) { r.Bids[0].Amount = "-1" },
		"qty":          func(r *AddRequest) { r.Bids[0].Quantity = 0 },
		"activity":     func(r *AddRequest) { r.Bids[0].ActivityType = "delete" },
		"cancel noref": func(r *AddRequest) { r.Bids[0].ActivityType = "cancel"; r.Timestamp = "x" },
		"cancel no ts": func(r *AddRequest) { r.Bids[0].ActivityType = "cancel"; r.Bids[0].BidReferenceNumber = 5 },
		"new with ref": func(r *AddRequest) { r.Bids[0].BidReferenceNumber = 5 },
		"remark":       func(r *AddRequest) { r.Bids[0].Remark = strings.Repeat("r", 31) },
	}
	c, nse, _ := newClient(t, routes{"/v1/login": loginOK("t1"), "/v1/transactions/add": status(500)})
	for name, m := range mut {
		r := addRequest()
		m(r)
		_, err := c.AddTransaction(context.Background(), r)
		if !NotSent(err) || !errors.Is(err, ErrRejected) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		assertNoPII(t, err.Error())
	}
	if nse.count("/v1/transactions/add") != 0 || nse.count("/v1/login") != 0 {
		t.Fatal("galat request NSE tak gayi")
	}
	// CDSL sahi: dpId nahi jaata.
	r := addRequest()
	r.Depository, r.DPID, r.ClientBenID = "CDSL", Sensitive{}, NewSensitive("1208160000000001")
	if err := r.check(); err != nil || r.body().DPID != "" || r.body().ClientBenID != "1208160000000001" {
		t.Fatalf("cdsl: %v", err)
	}
}

func TestAddLoginFailureIsNotSent(t *testing.T) {
	c, nse, _ := newClient(t, routes{
		"/v1/login":            func(w http.ResponseWriter, _ *http.Request, _ int) { writeJSON(w, map[string]any{"status": "failed"}) },
		"/v1/transactions/add": status(500),
	})
	_, err := c.AddTransaction(context.Background(), addRequest())
	if !NotSent(err) || !errors.Is(err, ErrAuth) || nse.count("/v1/transactions/add") != 0 {
		t.Fatalf("%v", err)
	}
}

func TestSensitiveNeverPrints(t *testing.T) {
	r := addRequest()
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("x", "req", r, "pan", r.PAN)
	j, _ := json.Marshal(r)
	assertNoPII(t, fmt.Sprintf("%v %+v %#v %s %s", r, r, r, j, logs.String()))
	if r.PAN.Reveal() != testPAN {
		t.Fatal("reveal")
	}
}

func TestFetchRetriesOnceOn401(t *testing.T) {
	c, nse, _ := newClient(t, routes{
		"/v1/login": loginOK("t1", "t2"),
		"/v1/transactions/fetch": func(w http.ResponseWriter, r *http.Request, n int) {
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["symbol"] != "GUJVICTORY" || b["applicationNumber"] != "KAS000000000123" || r.Method != http.MethodPost {
				t.Errorf("body %v", b)
			}
			if n == 1 {
				w.WriteHeader(401)
				return
			}
			writeJSON(w, map[string]any{"status": "success", "transactions": []any{addResponse("success", "success")}})
		},
	})
	txs, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123")
	if err != nil || len(txs) != 1 || !txs[0].Succeeded() || nse.count("/v1/login") != 2 {
		t.Fatalf("%v %v", txs, err)
	}
	assertNoPII(t, fmt.Sprintf("%+v", txs))
}

func TestFetchSpacing(t *testing.T) {
	c, _, clock := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/transactions/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "No Records Found"})
		},
	}, WithMinInterval(0))
	for range 3 {
		if _, err := c.FetchTransactions(context.Background(), "X", "A1"); !errors.Is(err, ErrNoRecords) {

			t.Fatal(err)
		}
	}
	if fmt.Sprint(clock.waits) != "[50ms 50ms]" {
		t.Fatalf("waits %v", clock.waits)
	}
}

func TestFetchAllotmentDropsPAN(t *testing.T) {
	c, _, _ := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/allotment/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "success", "transactions": []any{map[string]any{
				"symbol": "GUJVICTORY", "nameOfSecurity": "Gujarat Victory Ltd", "applicationNumber": "KAS000000000123",
				"panNumber": testPAN, "allotedQuantity": 98, "price": 152}}})
		},
	})
	al, err := c.FetchAllotment(context.Background(), "GUJVICTORY", "KAS000000000123")
	if err != nil || len(al) != 1 {
		t.Fatal(err)
	}
	if q, _ := al[0].AllotedQuantity.Int64(); q != 98 || al[0].Price.Raw() != "152" {
		t.Fatalf("%+v", al[0])
	}
	assertNoPII(t, fmt.Sprintf("%+v", al))
}

func TestAllotmentWindowPathAndFifteenMinuteRule(t *testing.T) {
	var paths []string
	c, nse, clock := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/allotment/": func(w http.ResponseWriter, r *http.Request, _ int) {
			paths = append(paths, r.URL.EscapedPath())
			writeJSON(w, map[string]any{"status": "failed", "reason": "No Records Found"})
		},
	}, WithMinInterval(0))
	from := time.Date(2026, 12, 12, 9, 30, 0, 0, IST)
	to := from.Add(2 * time.Hour)
	if rows, err := c.AllotmentWindow(context.Background(), from, to); err != nil || len(rows) != 0 {
		t.Fatal(err)
	}
	if paths[0] != "/eipo/v1/allotment/12-12-2026%2009:30:00/12-12-2026%2011:30:00" {
		t.Fatal(paths[0])
	}
	clock.now = clock.now.Add(14 * time.Minute)
	if _, err := c.AllotmentWindow(context.Background(), from, to); !errors.Is(err, ErrRateLimited) || !NotSent(err) {
		t.Fatalf("second: %v", err)
	}
	if nse.count("/v1/allotment/") != 1 {
		t.Fatal("15 min ke andar doosri call gayi")
	}
	clock.now = clock.now.Add(time.Minute)
	if _, err := c.AllotmentWindow(context.Background(), from, to); err != nil || nse.count("/v1/allotment/") != 2 {
		t.Fatal(err)
	}
	if _, err := c.AllotmentWindow(context.Background(), to, from); !NotSent(err) {
		t.Fatal("from>to")
	}
}

func TestLoginLimitPerWindow(t *testing.T) {
	c, nse, clock := newClient(t, routes{
		"/v1/login":     loginOK("t1", "t2", "t3", "t4"),
		"/v1/ipomaster": status(401),
	}, WithLoginLimit(3, time.Hour), WithMinInterval(0))
	_, _ = c.IPOMaster(context.Background()) // 2 login
	_, _ = c.IPOMaster(context.Background()) // 1 login, doosra seema par ruka
	if nse.count("/v1/login") != 3 {
		t.Fatalf("logins %d", nse.count("/v1/login"))
	}
	_, err := c.IPOMaster(context.Background())
	if !errors.Is(err, ErrAuth) || !NotSent(err) || nse.count("/v1/login") != 3 {
		t.Fatalf("%v", err)
	}
	clock.now = clock.now.Add(time.Hour + time.Second)
	_, _ = c.IPOMaster(context.Background())
	if nse.count("/v1/login") != 5 {
		t.Fatalf("after an hour logins %d", nse.count("/v1/login"))
	}
}

func TestRedactPII(t *testing.T) {
	in := "PAN abcpe1234f UPI a.b-c@oksbi DP IN301234 BO 1208160000000001 app KAS123 qty 98"
	out := RedactPII(in)
	if out != "PAN **** UPI **** DP **** BO **** app KAS123 qty 98" {
		t.Fatal(out)
	}
}

// hang: jawab mat do (client timeout tak), par test server band ho sake isliye 2s seema.
func hang(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-time.After(2 * time.Second):
	}
}

// Sirf saaf "No Records Found" = ErrNoRecords; baaki har galti alag (pata nahi).
func TestFetchNoRecordsOnlyOnExplicitAnswer(t *testing.T) {
	cases := map[string]struct {
		h         func(http.ResponseWriter, *http.Request, int)
		noRecords bool
		empty     bool
	}{
		"no records": {h: func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": " no records found "})
		}, noRecords: true},
		"success empty": {h: func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "success", "transactions": []any{}})
		}, empty: true},
		"other failure": {h: func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "Invalid symbol"})
		}},
		"500":      {h: status(500)},
		"429":      {h: status(429)},
		"not json": {h: func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte("<html>")) }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cl, _, _ := newClient(t, routes{"/v1/login": loginOK("t1"), "/v1/transactions/fetch": c.h}, WithMinInterval(0))
			txs, err := cl.FetchTransactions(context.Background(), "X", "A1")
			if errors.Is(err, ErrNoRecords) != c.noRecords {
				t.Fatalf("err %v", err)
			}
			if c.empty && (err != nil || txs == nil || len(txs) != 0) {
				t.Fatalf("%v %v", txs, err)
			}
			if !c.noRecords && !c.empty && err == nil {
				t.Fatal("must be an error")
			}
		})
	}
}

// add par khaali 200: dobara nahi bhejte (nateeja pakka nahi), par agli call naye login se.
func TestAddEmptyOKIsUnknownAndDropsSession(t *testing.T) {
	c, nse, _ := newClient(t, routes{
		"/v1/login":            loginOK("t1", "t2"),
		"/v1/transactions/add": func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(200) },
		"/v1/transactions/fetch": func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Header.Get("Access-Token") != "t2" {
				t.Errorf("fetch token %q", r.Header.Get("Access-Token"))
			}
			writeJSON(w, map[string]any{"status": "failed", "reason": "No Records Found"})
		},
	})
	_, err := c.AddTransaction(context.Background(), addRequest())
	if !errors.Is(err, ErrUnknownOutcome) || nse.count("/v1/transactions/add") != 1 {
		t.Fatalf("err=%v add=%d", err, nse.count("/v1/transactions/add"))
	}
	// Event/log me dikhe ki HTTP 200 aaya tha aur body khaali thi.
	if e, _ := diagOf(t, err); e.HTTPStatus != 200 || e.BodyKind != "empty" {
		t.Fatalf("%+v", e)
	}
	if _, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123"); !errors.Is(err, ErrNoRecords) || nse.count("/v1/login") != 2 {
		t.Fatalf("err=%v logins=%d", err, nse.count("/v1/login"))
	}
}

// Window call: "No data found." / "Record not exist." = abhi nateeja nahi (khaali, error nahi).
func TestAllotmentWindowNoDataIsEmpty(t *testing.T) {
	for _, reason := range []string{"No data found.", "Record not exist.", "No Records Found"} {
		c, _, _ := newClient(t, routes{
			"/v1/login": loginOK("t1"),
			"/v1/allotment/": func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, map[string]any{"status": "failed", "reason": reason})
			},
		}, WithMinInterval(0))
		from := time.Date(2026, 12, 12, 9, 30, 0, 0, IST)
		rows, err := c.AllotmentWindow(context.Background(), from, from.Add(time.Hour))
		if err != nil || len(rows) != 0 {
			t.Fatalf("%q: %v %d", reason, err, len(rows))
		}
	}
	// Koi aur "failed" ab bhi error.
	c, _, _ := newClient(t, routes{
		"/v1/login": loginOK("t1"),
		"/v1/allotment/": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "Invalid date"})
		},
	}, WithMinInterval(0))
	from := time.Date(2026, 12, 12, 9, 30, 0, 0, IST)
	if _, err := c.AllotmentWindow(context.Background(), from, from.Add(time.Hour)); err == nil {
		t.Fatal("asli failure nigal gaya")
	}
}

// Har asli login par ek "nse login ok" (session=new); EnsureSession dobara = reuse, login nahi.
// Log me token, login ID, member, password kabhi nahi.
func TestLoginLogLine(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	c, nse, _ := newClient(t, routes{"/v1/login": loginOK("tok-secret-1", "tok-secret-2")}, WithMinInterval(0), WithLogger(log))
	for i := 0; i < 3; i++ {
		if err := c.EnsureSession(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	out := buf.String()
	if n := strings.Count(out, `"msg":"nse login ok"`); n != 1 || nse.count("/v1/login") != 1 {
		t.Fatalf("login lines %d, logins %d\n%s", n, nse.count("/v1/login"), out)
	}
	if !strings.Contains(out, `"session":"new"`) || strings.Count(out, `"session":"reuse"`) != 2 {
		t.Fatal(out)
	}
	for _, bad := range []string{"tok-secret", "U0001", "M0001", password} {
		if strings.Contains(out, bad) {
			t.Fatalf("log me %q", bad)
		}
	}
}
