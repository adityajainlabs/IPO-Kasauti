package eipo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

// diagOf: error ke log fields ek string me (leak jaanch ke liye).
func diagOf(t *testing.T, err error) (*Error, string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("not *Error: %v", err)
	}
	return e, fmt.Sprint(e.LogFields()...)
}

func assertNoClientSecret(t *testing.T, s string) {
	t.Helper()
	for _, v := range []string{password, "tok-secret-1", "U0001"} {
		if strings.Contains(s, v) {
			t.Fatalf("secret %q in %s", v, s)
		}
	}
}

func TestAddErrorCarriesSafeDiagnostics(t *testing.T) {
	body := func(code int, s string) func(http.ResponseWriter, *http.Request, int) {
		return func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(s))
		}
	}
	cases := map[string]struct {
		h                          func(http.ResponseWriter, *http.Request, int)
		http                       int
		kind, status, reason, code string
		keys, bodyHas              string
	}{
		"503 json": {body(503, `{"status":"failed","reasonCode":9999,"reason":"System error for `+testPAN+` `+testUPI+` user U0001","pan":"`+testPAN+`"}`),
			503, "object", "failed", "System error for", "9999", "pan,reason,reasonCode,status", `"reasonCode":9999`},
		"200 wrapped": {body(200, `{"data":{"status":"success","pan":"`+testPAN+`","clientName":"`+testName+`"},"message":"ok"}`),
			200, "object", "", "", "", "data,message", `"message":"ok"`},
		"200 html": {body(200, "<html>gateway "+testPAN+"</html>"), 200, "html", "", "", "", "", "gateway"},
		"401":      {body(401, ""), 401, "empty", "", "", "", "", ""},
		"400 text": {body(400, "Bad Request "+testPAN+" "+password), 400, "text", "", "", "", "", "Bad Request"},
		"500 errorCode": {body(500, `{"errorCode":"E12","errorMessage":"OMS not connected","token":"tok-secret-1"}`),
			500, "object", "", "", "E12", "errorCode,errorMessage,token", "OMS not connected"},
	}
	for name, tc := range cases {
		c, _, _ := newClient(t, routes{"/v1/login": loginOK("tok-secret-1"), "/v1/transactions/add": tc.h})
		_, err := c.AddTransaction(context.Background(), addRequest())
		e, fields := diagOf(t, err)
		if e.HTTPStatus != tc.http || e.BodyKind != tc.kind || e.NSEStatus != tc.status || e.NSECode != tc.code ||
			!strings.HasPrefix(e.NSEReason, tc.reason) || strings.Join(e.Keys, ",") != tc.keys || !strings.Contains(e.Body, tc.bodyHas) {
			t.Errorf("%s: %+v", name, e)
		}
		assertNoPII(t, fields)
		assertNoClientSecret(t, fields)
		if e.TransportType != "" {
			t.Errorf("%s: HTTP jawab par transport: %s", name, e.TransportType)
		}
	}
}

func TestMaskBodyKeepsDiagnosisDropsInvestor(t *testing.T) {
	resp := addResponse("failed", "failed")
	resp["investorName"], resp["mobile"], resp["token"] = testName, "9876543210", "tok-secret-1"
	resp["bankAccount"], resp["weird"] = "123456", map[string]any{"x": testName, "errorMessage": "inner ok"}
	raw, _ := json.Marshal(resp)
	out := MaskBody(raw)
	assertNoPII(t, out)
	for _, bad := range []string{"9876543210", "tok-secret-1", "123456\""} {
		if strings.Contains(out, bad) {
			t.Fatalf("leak %q in %s", bad, out)
		}
	}
	// Jaanch ke kaam ki cheezein rehti hain; application number poora (hamara apna).
	for _, want := range []string{`"status":"failed"`, `"applicationNumber":"KAS000000000123"`, `"reasonCode":202`,
		`"reason":"Price above range for ****"`, `"symbol":"GUJVICTORY"`, `"pan":"****"`, `"clientName":"****"`,
		`"investorName":"****"`, `"errorMessage":"inner ok"`, `"timestamp":"09-12-2026 10:15:02"`, `"atCutOff":false`} {
		if !strings.Contains(out, want) {
			t.Fatalf("%s nahi mila:\n%s", want, out)
		}
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatalf("masked body JSON nahi: %v", err)
	}

	// Text / HTML: PII redact, chhota.
	txt := MaskBody([]byte("Error for " + testPAN + " " + testUPI + " " + strings.Repeat("x ", 2000)))
	assertNoPII(t, txt)
	if len(txt) > maskedTextMax+4 || !strings.HasPrefix(txt, "Error for ****") {
		t.Fatalf("len=%d %q", len(txt), txt[:40])
	}
	// Bahut bada JSON: seema.
	big, _ := json.Marshal(map[string]any{"status": "failed", "reason": "x", "errors": strings.Split(strings.Repeat("e,", 5000), ",")})
	if got := MaskBody(big); len(got) > maskedBodyMax+4 {
		t.Fatalf("len=%d", len(got))
	}
	if MaskBody(nil) != "" || MaskBody([]byte("  ")) != "" {
		t.Fatal("khaali body")
	}
}

func TestFetchErrorCarriesSafeDiagnostics(t *testing.T) {
	c, _, _ := newClient(t, routes{"/v1/login": loginOK("tok-secret-1"),
		"/v1/transactions/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reasonCode": 209, "reason": "Record not exist. " + testPAN + " user U0001"})
		}})
	_, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123")
	e, fields := diagOf(t, err)
	if e.NSEStatus != "failed" || e.NSECode != "209" || !strings.HasPrefix(e.NSEReason, "Record not exist.") ||
		e.HTTPStatus != 200 || !strings.Contains(e.Body, `"reasonCode":209`) {
		t.Fatalf("%+v", e)
	}
	assertNoPII(t, fields)
	assertNoClientSecret(t, fields)

	c, _, _ = newClient(t, routes{"/v1/login": loginOK("t1"), "/v1/transactions/fetch": status(502)})
	_, err = c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123")
	if e, _ = diagOf(t, err); e.HTTPStatus != 502 {
		t.Fatalf("%+v", e)
	}
}

// Transport error: type hamesha; message sirf Go ke jaane-pehchaane network errors ka.
func TestTransportErrorTypeAndMessage(t *testing.T) {
	// Custom transport jiska message URL, body aur password rakhta hai: sirf type.
	c, err := New(&config.EIPOSettings{Env: "uat", BaseURL: "https://uat-ipo.nseindia.com/eipo",
		Credentials: settings("x").Credentials},
		WithHTTPClient(&http.Client{Transport: failingTransport{}}), WithClock(&fakeClock{}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.IPOMaster(context.Background())
	e, fields := diagOf(t, err)
	if e.TransportType == "" || e.TransportMsg != "" || e.HTTPStatus != 0 {
		t.Fatalf("%+v", e)
	}
	assertNoClientSecret(t, fields)
	if strings.Contains(fields, "nseindia") {
		t.Fatalf("URL in %s", fields)
	}

	// Asli band port: add = unknown (bheja gaya ho sakta hai), type + "dial tcp ..." message.
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c2, err := New(settings(url), WithClock(&fakeClock{}))
	if err != nil {
		t.Fatal(err)
	}
	c2.token = "tok-secret-1" // login chhodo: seedha add
	_, err = c2.AddTransaction(context.Background(), addRequest())
	e, fields = diagOf(t, err)
	if !errors.Is(err, ErrUnknownOutcome) || NotSent(err) || e.TransportType != "*net.OpError" ||
		!strings.HasPrefix(e.TransportMsg, "dial tcp") || e.HTTPStatus != 0 || e.Body != "" {
		t.Fatalf("%+v", e)
	}
	assertNoPII(t, fields)
	assertNoClientSecret(t, fields)
}

func TestLogFieldsOrderAndOmitEmpty(t *testing.T) {
	e := (&Error{Op: "add", Msg: "HTTP 500"}).withBody(500, []byte(`{"status":"x"}`))
	got := fmt.Sprint(e.LogFields()...)
	want := fmt.Sprint("nse_error", "eIPO add: HTTP 500", "not_sent", false, "http_status", 500,
		"body_kind", "object", "nse_status", "x", "response_keys", "status", "body", `{"status":"x"}`)
	if got != want {
		t.Fatalf("\ngot  %s\nwant %s", got, want)
	}
}
