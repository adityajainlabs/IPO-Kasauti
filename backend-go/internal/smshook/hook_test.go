package smshook

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

// Nakli values (asli nahi).
const (
	testSecret  = "v1,whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
	testAuthKey = "fake-msg91-authkey-123"
	testTmpl    = "tmpl-abc"
	testOTP     = "561166"
	testPhone   = "919876543210"
)

// fakeMSG91: requests yaad rakhta hai; reply se jawab.
type fakeMSG91 struct {
	mu    sync.Mutex
	reqs  []*http.Request
	reply func(w http.ResponseWriter)
	srv   *httptest.Server
}

func newFakeMSG91(t *testing.T) *fakeMSG91 {
	f := &fakeMSG91{reply: func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":"success","request_id":"34676b6d426b303131363537"}`))
	}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.Clone(r.Context()))
		reply := f.reply
		f.mu.Unlock()
		reply(w)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeMSG91) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type env struct {
	h    *Handler
	msg  *fakeMSG91
	clk  *clock
	logs *bytes.Buffer
	key  []byte
}

func newEnv(t *testing.T, limits Limits) *env {
	t.Helper()
	keys, err := config.HookSecretKeys(testSecret)
	if err != nil {
		t.Fatal(err)
	}
	msg := newFakeMSG91(t)
	clk := &clock{time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
	logs := &bytes.Buffer{}
	sender := &MSG91{BaseURL: msg.srv.URL, AuthKey: testAuthKey, TemplateID: testTmpl, HTTP: msg.srv.Client()}
	h := New(keys, sender, limits, slog.New(slog.NewTextHandler(logs, nil)), clk.now)
	return &env{h: h, msg: msg, clk: clk, logs: logs, key: keys[0]}
}

func body(phone, otp string) []byte {
	b, _ := json.Marshal(map[string]any{
		"user": map[string]any{"id": "8ccaa7af-909f-44e7-84cb-67cdccb56be6", "aud": "authenticated",
			"role": "authenticated", "phone": phone, "app_metadata": map[string]any{"provider": "phone"}},
		"sms": map[string]any{"otp": otp},
	})
	return b
}

func (e *env) sign(id string, ts int64, b []byte) string {
	mac := hmac.New(sha256.New, e.key)
	mac.Write([]byte(id + "." + strconv.FormatInt(ts, 10) + "." + string(b)))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (e *env) post(t *testing.T, id string, ts int64, sig string, b []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, Path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if id != "" {
		req.Header.Set("webhook-id", id)
	}
	req.Header.Set("webhook-timestamp", strconv.FormatInt(ts, 10))
	if sig != "" {
		req.Header.Set("webhook-signature", sig)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

var idN int

func (e *env) send(t *testing.T, phone string) *httptest.ResponseRecorder {
	t.Helper()
	idN++
	id := fmt.Sprintf("msg_%d", idN)
	ts := e.clk.t.Unix()
	b := body(phone, testOTP)
	return e.post(t, id, ts, e.sign(id, ts, b), b)
}

func hookError(t *testing.T, rec *httptest.ResponseRecorder) (int, string) {
	t.Helper()
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("content-type %q", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Retry-After") != "" {
		t.Fatal("retry-after must not be set")
	}
	var r struct {
		Error struct {
			HTTPCode int    `json:"http_code"`
			Message  string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("body %s", rec.Body)
	}
	return r.Error.HTTPCode, r.Error.Message
}

func (e *env) assertNoSecrets(t *testing.T) {
	t.Helper()
	for _, s := range []string{testOTP, testPhone, "9876543210", testAuthKey, "whsec_"} {
		if strings.Contains(e.logs.String(), s) {
			t.Fatalf("%q in logs:\n%s", s, e.logs)
		}
	}
}

func TestValidHookSendsOTPThroughMSG91(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	for _, phone := range []string{"+919876543210", "919876543210"} {
		rec := e.send(t, phone)
		if rec.Code != 200 || rec.Body.String() != "{}" || rec.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%s: %d %s", phone, rec.Code, rec.Body)
		}
	}
	if e.msg.count() != 2 {
		t.Fatal(e.msg.count())
	}
	r := e.msg.reqs[0]
	q := r.URL.Query()
	if r.Method != http.MethodPost || r.URL.Path != "/api/v5/otp" || r.Header.Get("authkey") != testAuthKey ||
		q.Get("template_id") != testTmpl || q.Get("mobile") != testPhone || q.Get("otp") != testOTP {
		t.Fatalf("%s %s %v", r.Method, r.URL.Path, q)
	}
	if !strings.Contains(e.logs.String(), "phone_last4=3210") {
		t.Fatal(e.logs)
	}
	e.assertNoSecrets(t)
}

func TestSignatureChecks(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	b := body(testPhone, testOTP)
	now := e.clk.t.Unix()
	good := e.sign("msg_x", now, b)
	other, _ := config.HookSecretKeys("v1,whsec_" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	mac := hmac.New(sha256.New, other[0])
	mac.Write([]byte("msg_x." + strconv.FormatInt(now, 10) + "." + string(b)))
	wrongKey := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))

	cases := map[string]struct {
		id  string
		ts  int64
		sig string
		b   []byte
	}{
		"missing signature": {"msg_x", now, "", b},
		"missing id":        {"", now, good, b},
		"wrong key":         {"msg_x", now, wrongKey, b},
		"tampered body":     {"msg_x", now, good, body("919999999999", testOTP)},
		"other id":          {"msg_y", now, good, b},
		"old timestamp":     {"msg_x", now - 301, e.sign("msg_x", now-301, b), b},
		"future timestamp":  {"msg_x", now + 301, e.sign("msg_x", now+301, b), b},
		"v2 prefix":         {"msg_x", now, "v2," + strings.TrimPrefix(good, "v1,"), b},
		"garbage":           {"msg_x", now, "v1,not-base64", b},
	}
	for name, c := range cases {
		rec := e.post(t, c.id, c.ts, c.sig, c.b)
		if code, _ := hookError(t, rec); rec.Code != 401 || code != 401 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if e.msg.count() != 0 {
		t.Fatal("unsigned request reached MSG91")
	}
	// Within tolerance, and several signatures (rotation): one match is enough.
	rec := e.post(t, "msg_x", now-299, wrongKey+" "+e.sign("msg_x", now-299, b), b)
	if rec.Code != 200 || e.msg.count() != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.assertNoSecrets(t)
}

func TestOnlyIndianNumbers(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	for _, p := range []string{"+14155550100", "+44 7700 900123", "+915876543210", "9876543210", "+91987654321", ""} {
		rec := e.send(t, p)
		if code, msg := hookError(t, rec); rec.Code != 400 || code != 400 || !strings.Contains(msg, "+91") {
			t.Errorf("%q: %d %s", p, rec.Code, rec.Body)
		}
	}
	if e.msg.count() != 0 {
		t.Fatal("sent to a non-Indian number")
	}
}

func TestBadOTPRefused(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	b := body(testPhone, "12ab56")
	ts := e.clk.t.Unix()
	if rec := e.post(t, "m1", ts, e.sign("m1", ts, b), b); rec.Code != 400 || e.msg.count() != 0 {
		t.Fatal(rec.Code)
	}
}

func TestPerPhoneLimits(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	for i := range 3 {
		if rec := e.send(t, testPhone); rec.Code != 200 {
			t.Fatalf("sms %d: %d", i+1, rec.Code)
		}
	}
	rec := e.send(t, testPhone)
	if code, msg := hookError(t, rec); rec.Code != 429 || code != 429 || !strings.Contains(msg, "10 minutes") {
		t.Fatalf("4th: %d %s", rec.Code, rec.Body)
	}
	if rec := e.send(t, "919812345678"); rec.Code != 200 {
		t.Fatal("other phone must not be limited")
	}
	// 10 min baad phir chalta hai; din me 10 ke baad band.
	sent := 3
	for sent < 10 {
		e.clk.t = e.clk.t.Add(11 * time.Minute)
		for range 3 {
			if sent == 10 {
				break
			}
			if rec := e.send(t, testPhone); rec.Code != 200 {
				t.Fatalf("sms %d: %d %s", sent+1, rec.Code, rec.Body)
			}
			sent++
		}
	}
	e.clk.t = e.clk.t.Add(11 * time.Minute)
	rec = e.send(t, testPhone)
	if _, msg := hookError(t, rec); rec.Code != 429 || !strings.Contains(msg, "today") {
		t.Fatalf("11th: %d %s", rec.Code, rec.Body)
	}
	e.clk.t = e.clk.t.Add(24 * time.Hour)
	if rec := e.send(t, testPhone); rec.Code != 200 {
		t.Fatal("next day must work")
	}
	if !strings.Contains(e.logs.String(), "rate limited") {
		t.Fatal("limit not logged")
	}
	e.assertNoSecrets(t)
}

func TestHourlyTotalLimit(t *testing.T) {
	e := newEnv(t, Limits{PerPhone10Min: 3, PerPhoneDay: 10, PerHourTotal: 2})
	e.send(t, "919800000001")
	e.send(t, "919800000002")
	rec := e.send(t, "919800000003")
	if _, msg := hookError(t, rec); rec.Code != 429 || !strings.Contains(msg, "busy") || e.msg.count() != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.clk.t = e.clk.t.Add(time.Hour)
	if rec := e.send(t, "919800000003"); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
}

func TestDuplicateWebhookIDNotResent(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	b := body(testPhone, testOTP)
	ts := e.clk.t.Unix()
	sig := e.sign("msg_dup", ts, b)
	for range 2 {
		if rec := e.post(t, "msg_dup", ts, sig, b); rec.Code != 200 {
			t.Fatal(rec.Code)
		}
	}
	if e.msg.count() != 1 {
		t.Fatalf("sent %d times", e.msg.count())
	}
}

func TestMSG91Failures(t *testing.T) {
	cases := map[string]func(w http.ResponseWriter){
		"error with 200": func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"type":"error","message":"The provided flow ID or template ID is invalid. 919876543210"}`))
		},
		"401": func(w http.ResponseWriter) {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"type":"error","message":"Auth Key missing"}`))
		},
		"500 html": func(w http.ResponseWriter) { w.WriteHeader(500); _, _ = w.Write([]byte("<html>")) },
	}
	for name, reply := range cases {
		e := newEnv(t, DefaultLimits)
		e.msg.reply = reply
		rec := e.send(t, testPhone)
		if code, _ := hookError(t, rec); rec.Code != 500 || code != 500 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if !strings.Contains(e.logs.String(), "msg91 send failed") {
			t.Errorf("%s: not logged", name)
		}
		e.assertNoSecrets(t)
	}
}

func TestMSG91NetworkErrorHidesURL(t *testing.T) {
	m := &MSG91{BaseURL: "http://127.0.0.1:1", AuthKey: testAuthKey, TemplateID: testTmpl}
	err := m.SendOTP(t.Context(), testPhone, testOTP)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, s := range []string{testOTP, testPhone, testAuthKey, "127.0.0.1"} {
		if strings.Contains(err.Error(), s) {
			t.Fatalf("%q in %v", s, err)
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	e := newEnv(t, DefaultLimits)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path, nil))
	if rec.Code != 405 {
		t.Fatal(rec.Code)
	}
}

func TestIndianMobile(t *testing.T) {
	for in, want := range map[string]string{
		"+919876543210": "919876543210", "919876543210": "919876543210", " +916000000000 ": "916000000000",
		"+915876543210": "", "+9198765432100": "", "+91987654321a": "", "+14155550100": "", "": "",
	} {
		if got, _ := IndianMobile(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}
