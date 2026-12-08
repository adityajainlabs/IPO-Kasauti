package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeCB struct {
	mu     sync.Mutex
	ids    map[string]string // symbol|number -> id
	dp     map[string]string
	pay    map[string]int32
	paise  map[string]int64
	reason map[string]string
	events []string
	finds  int
}

func newFakeCB() *fakeCB {
	return &fakeCB{ids: map[string]string{"TEST|KAS0000000000001": "app-1"}, dp: map[string]string{},
		pay: map[string]int32{}, paise: map[string]int64{}, reason: map[string]string{}}
}

func (f *fakeCB) FindByNumber(_ context.Context, symbol, number string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.finds++
	if id, ok := f.ids[symbol+"|"+number]; ok {
		return id, nil
	}
	return "", ErrNotFound
}

func (f *fakeCB) UpdateDP(_ context.Context, id, flag string, _, reason *string) error {
	f.dp[id] = flag
	if reason != nil {
		f.reason[id] = *reason
	}
	return nil
}

func (f *fakeCB) UpdatePay(_ context.Context, id string, status *int32, blocked *int64, reason *string) error {
	f.pay[id] = *status
	if blocked != nil {
		f.paise[id] = *blocked
	}
	if reason != nil {
		f.reason[id] = *reason
	}
	return nil
}

func (f *fakeCB) AddEvent(_ context.Context, _, kind string, _ int, p map[string]any) error {
	b, _ := json.Marshal(p)
	f.events = append(f.events, kind+" "+string(b))
	return nil
}

func TestCallbackAuthHeaderDocVector(t *testing.T) {
	// NSE WEB API v1.20.7, "Callback APIs": password "Pass@123".
	want := "MTdiOTNmNWFiNTZhZjYxNGUwZDg5OGVkNDcxYTZhMjlkZjNmYTJhYWQ1YjI3M2ZiZDlhOWVmYjhhMWMxYWNmMg=="
	if got := CallbackAuthHeader("Pass@123"); got != want {
		t.Fatal(got)
	}
}

func cbCall(t *testing.T, h http.Handler, kind, auth, body string) (int, map[string]string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, CallbackPrefix+"/"+kind, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestCallbacks(t *testing.T) {
	st := newFakeCB()
	logs := &bytes.Buffer{}
	h := NewCallbacks("Callback#Pass1", st, slog.New(slog.NewTextHandler(logs, nil)))
	good := CallbackAuthHeader("Callback#Pass1")

	// Auth.
	for _, a := range []string{"", "wrong", CallbackAuthHeader("Callback#Pass2"), "Basic " + good} {
		if code, out := cbCall(t, h, "appdpstatus", a, `{}`); code != 401 || out["status"] != "failed" {
			t.Fatalf("auth %q: %d", a, code)
		}
	}
	if st.finds != 0 {
		t.Fatal("db touched without auth")
	}

	// DP status.
	code, out := cbCall(t, h, "appdpstatus", good, `{"symbol":"TEST","applicationNumber":"KAS0000000000001",
		"dpVerStatusFlag":"F","dpVerFailCode":"E12","dpVerReason":"PAN ABCPE1234F does not match DP"}`)
	if code != 200 || out["status"] != "success" || st.dp["app-1"] != "F" || strings.Contains(st.reason["app-1"], "ABCPE1234F") {
		t.Fatalf("%d %v %v", code, out, st.reason)
	}
	if code, _ := cbCall(t, h, "appdpstatus", good, `{"symbol":"TEST","applicationNumber":"KAS0000000000001","dpVerStatusFlag":"X"}`); code != 400 {
		t.Fatal("bad flag", code)
	}
	code, out = cbCall(t, h, "appdpstatus", good, `{"symbol":"TEST","applicationNumber":"1200299929020","dpVerStatusFlag":"S"}`)
	if code != 200 || out["status"] != "failed" || out["reason"] != "Application no does not exist" {
		t.Fatalf("unknown: %d %v", code, out)
	}

	// UPI payment status (doc sample shape: number flag, decimal amount).
	code, out = cbCall(t, h, "apppaystatus", good, `{"symbol":"TEST","applicationNumber":"KAS0000000000001",
		"upiPaymentStatusFlag":100,"upiAmtBlocked":125000.00,"upiPayReason":null}`)
	if code != 200 || out["status"] != "success" || st.pay["app-1"] != 100 || st.paise["app-1"] != 12500000 {
		t.Fatalf("%d %v %v %v", code, out, st.pay, st.paise)
	}
	if code, _ := cbCall(t, h, "apppaystatus", good, `{"symbol":"TEST","applicationNumber":"KAS0000000000001"}`); code != 400 {
		t.Fatal("missing flag", code)
	}

	// Notification.
	code, out = cbCall(t, h, "notification", good, `{"type":2,"symbol":"TESTIPO","data":{"category":"RETAIL"},"timestamp":"15-05-2021 10:00:00"}`)
	if code != 200 || out["status"] != "success" || !strings.Contains(strings.Join(st.events, "\n"), `callback.notification {"category":"RETAIL"`) {
		t.Fatalf("%d %v %v", code, out, st.events)
	}

	// Baaki.
	if code, _ := cbCall(t, h, "other", good, `{}`); code != 404 {
		t.Fatal(code)
	}
	if code, _ := cbCall(t, h, "notification", good, `not json`); code != 400 {
		t.Fatal(code)
	}
	if code, _ := cbCall(t, h, "notification", good, `{"x":"`+strings.Repeat("a", 70000)+`"}`); code != 413 {
		t.Fatal("big body", code)
	}
	req := httptest.NewRequest(http.MethodGet, CallbackPrefix+"/appdpstatus", nil)
	req.Header.Set("Authorization", good)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 405 {
		t.Fatal(rec.Code)
	}
	for _, s := range []string{good, "Callback#Pass1", "ABCPE1234F"} {
		if strings.Contains(logs.String()+strings.Join(st.events, ""), s) {
			t.Fatalf("leak %q", s)
		}
	}
	if NewCallbacks("", st, nil) != nil {
		t.Fatal("empty password must disable callbacks")
	}
}
