package eipo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// testdata/add_*.json: NSE production par chali transactions/add request aur uska jawab, wahi
// keys, kram aur types; investor values nakli (PAN, BO id, UPI kisi asli vyakti ke nahi).

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func compact(t *testing.T, b []byte) string {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, b); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// fixtureRequest: wahi order jo chala tha (CDSL, ek cut-off bid, naam/remark nahi).
func fixtureRequest() *AddRequest {
	return &AddRequest{
		Symbol: "GUJVICTORY", ApplicationNumber: "IPO261208100145", Category: "IND", Depository: "CDSL",
		ClientBenID: NewSensitive("1208160000000001"), PAN: NewSensitive(testPAN), UPI: NewSensitive("investor.one@okhdfcbank"),
		Bids: []BidRequest{{ActivityType: "new", Quantity: 98, AtCutOff: true, Amount: "14896.00"}},
	}
}

// Request builder ka output chali hui request se byte-dar-byte mile: keys, kram, types.
func TestAddBodyMatchesWorkingRequest(t *testing.T) {
	r := fixtureRequest()
	if err := r.check(); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(r.body())
	if err != nil {
		t.Fatal(err)
	}
	if want := compact(t, fixture(t, "add_request.json")); string(got) != want {
		t.Fatalf("\ngot  %s\nwant %s", got, want)
	}
	for _, bad := range []string{"null", "price", "dpId", "timestamp", "referenceNumber", "bidReferenceNumber",
		"bankCode", "locationCode", "remark", "clientName"} {
		if strings.Contains(string(got), bad) {
			t.Fatalf("%q request me hai: %s", bad, got)
		}
	}

	// NSDL: dpId jaata hai, clientBenId string (aage ka 0 bacha). Limit bid: price number.
	// addRequest() me ClientName aur Remark bhare hain.
	n := addRequest()
	b, _ := json.Marshal(n.body())
	for _, want := range []string{`"dpId":"` + testDP + `"`, `"clientBenId":"` + testBen + `"`,
		`{"activityType":"new","quantity":98,"atCutOff":false,"price":150,"amount":14700}`,
		`{"activityType":"new","quantity":196,"atCutOff":true,"amount":29792}`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("%s nahi:\n%s", want, b)
		}
	}
	// clientName aur remark bhare hon tab bhi nahi jaate (chali hui request me nahi the).
	if strings.Contains(string(b), "clientName") || strings.Contains(string(b), "remark") || strings.Contains(string(b), testName) {
		t.Fatalf("clientName/remark gaya: %s", b)
	}
	// Modify/cancel: bidReferenceNumber (16 ank, poora) aur timestamp jaate hain.
	n.Timestamp = "08-12-2026 10:01:45"
	n.Bids = []BidRequest{{ActivityType: "cancel", BidReferenceNumber: 2026120800021955, Quantity: 98, Price: "150.50", Amount: "14749.00"}}
	b, _ = json.Marshal(n.body())
	for _, want := range []string{`"timestamp":"08-12-2026 10:01:45"`, `"bidReferenceNumber":2026120800021955`, `"price":150.5`, `"amount":14749`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("%s nahi:\n%s", want, b)
		}
	}
}

func checkFixtureTx(t *testing.T, tx *Transaction) {
	t.Helper()
	if !tx.Succeeded() || tx.ApplicationNumber != "IPO261208100145" || tx.DPVerStatusFlag != "P" ||
		tx.Timestamp != "08-12-2026 10:01:45" || len(tx.Bids) != 1 {
		t.Fatalf("%+v", tx)
	}
	if _, ok := tx.UPIPaymentStatusFlag.Float(); ok || tx.UPIPaymentStatusFlag.Raw() != "" {
		t.Fatalf("upiPaymentStatusFlag null: %+v", tx.UPIPaymentStatusFlag)
	}
	if v, ok := tx.UPIAmtBlocked.Float(); !ok || v != 0 {
		t.Fatalf("upiAmtBlocked: %+v", tx.UPIAmtBlocked)
	}
	if v, ok := tx.ReasonCode.Int64(); !ok || v != 0 {
		t.Fatalf("reasonCode: %+v", tx.ReasonCode)
	}
	b := tx.Bids[0]
	// 16 ank: poora, bina float ke.
	if ref, ok := b.BidReferenceNumber.Int64(); !ok || ref != 2026120800021955 || b.BidReferenceNumber.Raw() != "2026120800021955" {
		t.Fatalf("bidReferenceNumber: %+v", b.BidReferenceNumber)
	}
	price, _ := b.Price.Float()
	amount, _ := b.Amount.Float()
	qty, _ := b.Quantity.Int64()
	if price != 999999.99 || amount != 14896 || qty != 98 || b.Status != "success" || b.ActivityType != "new" {
		t.Fatalf("bid: %+v", b)
	}
	if at, ok := b.AtCutOff.Bool(); !ok || !at {
		t.Fatalf("atCutOff: %+v", b.AtCutOff)
	}
}

// Jawab: number JSON number ho ya string, dono padhe jaayein; add aur fetch dono me.
func TestParsesWorkingResponseNumbersOrStrings(t *testing.T) {
	asNumbers := fixture(t, "add_response.json")
	asStrings := string(asNumbers)
	for _, kv := range [][2]string{{`"bidReferenceNumber":2026120800021955`, `"bidReferenceNumber":"2026120800021955"`},
		{`"reasonCode":0`, `"reasonCode":"0"`}, {`"upiAmtBlocked":0`, `"upiAmtBlocked":"0"`},
		{`"price":999999.99`, `"price":"999999.99"`}, {`"amount":14896`, `"amount":"14896"`}, {`"quantity":98`, `"quantity":"98"`}} {
		if !strings.Contains(asStrings, kv[0]) {
			t.Fatalf("fixture me %s nahi", kv[0])
		}
		asStrings = strings.ReplaceAll(asStrings, kv[0], kv[1])
	}
	// Bahut bada reference (float me ank kho jaate): string aur number dono se poora.
	for _, raw := range []string{`9007199254740993`, `"9007199254740993"`} {
		var n Number
		if err := json.Unmarshal([]byte(raw), &n); err != nil {
			t.Fatal(err)
		}
		if v, ok := n.Int64(); !ok || v != 9007199254740993 {
			t.Fatalf("%s -> %d %v", raw, v, ok)
		}
	}

	for name, resp := range map[string][]byte{"numbers": asNumbers, "strings": []byte(asStrings)} {
		var sent []byte
		c, _, _ := newClient(t, routes{"/v1/login": loginOK("t1"),
			"/v1/transactions/add": func(w http.ResponseWriter, r *http.Request, _ int) {
				sent, _ = io.ReadAll(r.Body)
				_, _ = w.Write(resp)
			},
			"/v1/transactions/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
				_, _ = w.Write([]byte(`{"status":"success","reason":"","transactions":[` + string(resp) + `]}`))
			}})
		tx, err := c.AddTransaction(context.Background(), fixtureRequest())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		checkFixtureTx(t, tx)
		if string(sent) != compact(t, fixture(t, "add_request.json")) {
			t.Fatalf("%s: wire par %s", name, sent)
		}
		rows, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "IPO261208100145")
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s fetch: %v %d", name, err, len(rows))
		}
		checkFixtureTx(t, &rows[0])
	}
}

// NSE "record nahi mila" kai shabdon me kehta hai; sab ErrNoRecords. Koi aur failed reason = galti.
func TestFetchNoRecordWordings(t *testing.T) {
	for reason, noRec := range map[string]bool{
		"No Records Found": true, "No data found.": true, "Record not exist.": true, " no DATA found ": true,
		"System error": false, "Invalid application number": false, "": false,
	} {
		c, _, _ := newClient(t, routes{"/v1/login": loginOK("t1"),
			"/v1/transactions/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, map[string]any{"status": "failed", "reason": reason})
			}})
		rows, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "IPO261208100145")
		if len(rows) != 0 || err == nil || errors.Is(err, ErrNoRecords) != noRec {
			t.Errorf("%q: err=%v", reason, err)
		}
	}
	// status success ho to reason ka shabd maayne nahi rakhta.
	c, _, _ := newClient(t, routes{"/v1/login": loginOK("t1"),
		"/v1/transactions/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
			_, _ = w.Write([]byte(`{"status":"success","reason":"No data found.","transactions":[` + string(fixture(t, "add_response.json")) + `]}`))
		}})
	if rows, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "IPO261208100145"); err != nil || len(rows) != 1 {
		t.Fatalf("%v %d", err, len(rows))
	}
}
