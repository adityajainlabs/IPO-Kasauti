package eipo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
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

func TestAddErrorCarriesSafeDiagnostics(t *testing.T) {
	body := func(code int, s string) func(http.ResponseWriter, *http.Request, int) {
		return func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(s))
		}
	}
	cases := map[string]struct {
		h                    func(http.ResponseWriter, *http.Request, int)
		http                 int
		kind, status, reason string
		keys                 string
	}{
		"503 json": {body(503, `{"status":"failed","reason":"Service down for `+testPAN+` `+testUPI+`","code":7}`),
			503, "object", "failed", "Service down for", "code,reason,status"},
		"200 wrapped": {body(200, `{"data":{"status":"success","pan":"`+testPAN+`"},"message":"ok"}`),
			200, "object", "", "", "data,message"},
		"200 html": {body(200, "<html>gateway</html>"), 200, "html", "", "", ""},
		"401":      {body(401, ""), 401, "empty", "", "", ""},
		"400 text": {body(400, "Bad Request "+testPAN), 400, "text", "", "", ""},
	}
	for name, tc := range cases {
		c, _, _ := newClient(t, routes{"/v1/login": loginOK("tok-secret-1"), "/v1/transactions/add": tc.h})
		_, err := c.AddTransaction(context.Background(), addRequest())
		e, fields := diagOf(t, err)
		if e.HTTPStatus != tc.http || e.BodyKind != tc.kind || e.NSEStatus != tc.status ||
			!strings.HasPrefix(e.NSEReason, tc.reason) || strings.Join(e.Keys, ",") != tc.keys {
			t.Errorf("%s: %+v", name, e)
		}
		assertNoPII(t, fields)
		for _, s := range []string{password, "tok-secret-1", "gateway"} {
			if strings.Contains(fields, s) {
				t.Errorf("%s: leak %q in %s", name, s, fields)
			}
		}
	}
}

func TestFetchErrorCarriesSafeDiagnostics(t *testing.T) {
	c, _, _ := newClient(t, routes{"/v1/login": loginOK("t1"),
		"/v1/transactions/fetch": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, map[string]any{"status": "failed", "reason": "Invalid application for " + testPAN})
		}})
	_, err := c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123")
	e, fields := diagOf(t, err)
	if e.NSEStatus != "failed" || !strings.HasPrefix(e.NSEReason, "Invalid application for") {
		t.Fatalf("%+v", e)
	}
	assertNoPII(t, fields)

	c, _, _ = newClient(t, routes{"/v1/login": loginOK("t1"), "/v1/transactions/fetch": status(502)})
	_, err = c.FetchTransactions(context.Background(), "GUJVICTORY", "KAS000000000123")
	if e, _ = diagOf(t, err); e.HTTPStatus != 502 {
		t.Fatalf("%+v", e)
	}
}

func TestLogFieldsOrderAndOmitEmpty(t *testing.T) {
	e := (&Error{Op: "add", Msg: "HTTP 500"}).withBody(500, []byte(`{"status":"x"}`))
	got := fmt.Sprint(e.LogFields()...)
	want := fmt.Sprint("nse_error", "eIPO add: HTTP 500", "not_sent", false, "http_status", 500,
		"body_kind", "object", "nse_status", "x", "response_keys", "status")
	if got != want {
		t.Fatalf("\ngot  %s\nwant %s", got, want)
	}
}
