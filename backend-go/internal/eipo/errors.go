// Package eipo: NSE eIPO member APIs ka client (sirf padhne wali calls).
//
// Do servers, ek base URL:
//   - WEB API v1: POST /v1/login se token, phir har call me header "Access-Token".
//     Token 1 ghante idle par expire hota hai.
//   - Query server: /mktdata/v1/{demand,catwise}/{symbol}, header
//     "Authorization: Basic base64(member^loginId:password)".
//
// Bid calls (transactions/add, fetch, allotment) transactions.go me: add kabhi dobara nahi
// bheja jaata, investor ki values Sensitive type me rehti hain aur jawab se padhi nahi jaati.
// eforms/* aur addbulk nahi hain.
// Password, token aur Authorization header kabhi kisi error ya log me nahi jaate.
package eipo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	// ErrEIPO: is package ki har error iska errors.Is match karti hai.
	ErrEIPO = errors.New("eipo")
	// ErrAuth: login nahi hua (galat password, password expire, IP whitelist). Dobara try MAT
	// karo: 5 galat password par account lock ho jaata hai.
	ErrAuth = errors.New("eipo: auth")
	// ErrRateLimited: NSE ne HTTP 429 diya, ya client ki apni seema.
	ErrRateLimited = errors.New("eipo: rate limited")
	// ErrUnknownOutcome: transactions/add bheja gaya par pakka jawab nahi mila (timeout, network,
	// 5xx, 401, samajh na aane wala body). Order lag bhi sakta hai: DOBARA MAT BHEJO, fetch se pata karo.
	ErrUnknownOutcome = errors.New("eipo: outcome unknown")
	// ErrRejected: NSE ne HTTP 4xx se request thukrayi (403 = field type/length galat). Order nahi laga.
	ErrRejected = errors.New("eipo: rejected")
	// ErrNoRecords: transactions/fetch ne saaf "No Records Found" kaha (status=failed). Sirf yahi
	// "NSE par application nahi hai" ka pakka saboot hai; baaki har galti = pata nahi.
	ErrNoRecords = errors.New("eipo: no records found")
)

// Error: eIPO ki galti. Message me kabhi koi secret ya URL nahi hota.
type Error struct {
	Op   string // login, ipomaster, demand ...
	Msg  string
	Kind error // ErrAuth, ErrRateLimited ya nil

	// NSE jawab ki pehchaan (sirf log/event ke liye; Error() me nahi). Sab kuch mask hokar:
	// PAN, UPI, naam, DP/BO id, token kabhi nahi (MaskBody, reasonText).
	HTTPStatus int      // 0 = HTTP jawab mila hi nahi
	BodyKind   string   // empty | object | array | html | text | bad-json
	NSEStatus  string   // jawab ka "status" (chhota, saaf)
	NSEReason  string   // jawab ka "reason" (reasonText: PII redact, 100 tak)
	NSECode    string   // jawab ka reasonCode / errorCode / code
	Keys       []string // top-level JSON keys ke sirf naam (sorted)
	Body       string   // MaskBody(jawab), 4000 bytes tak
	// Transport: HTTP jawab aane se pehle ki galti (dial, TLS, reset, timeout). URL kabhi nahi.
	TransportType string // Go error type, jaise *net.OpError
	TransportMsg  string // uska message (maskText, 200 tak)

	local bool  // NSE tak request gayi hi nahi (client ne khud roka)
	cause error // context jaisi wajah (errors.Is ke liye); message me nahi
}

func (e *Error) Error() string { return "eIPO " + e.Op + ": " + e.Msg }

// diagOrder: LogFields ka kram.
var diagOrder = []string{"nse_error", "not_sent", "http_status", "transport_type", "transport_error", "body_kind",
	"nse_status", "nse_reason_code", "nse_reason", "response_keys", "body"}

// LogFields: slog ke liye key/value. Kabhi password, token, PAN, UPI nahi.
func (e *Error) LogFields() []any {
	d := e.Diag()
	f := []any{}
	for _, k := range diagOrder {
		if v, ok := d[k]; ok {
			f = append(f, k, v)
		}
	}
	return f
}

// Diag: wahi jaankari map me (application_events payload ke liye). Khaali fields nahi.
func (e *Error) Diag() map[string]any {
	d := map[string]any{"nse_error": e.Error(), "not_sent": e.local}
	if e.HTTPStatus != 0 {
		d["http_status"] = e.HTTPStatus
	}
	for k, v := range map[string]string{"transport_type": e.TransportType, "transport_error": e.TransportMsg,
		"body_kind": e.BodyKind, "nse_status": e.NSEStatus, "nse_reason_code": e.NSECode, "nse_reason": e.NSEReason,
		"response_keys": strings.Join(e.Keys, ","), "body": e.Body} {
		if v != "" {
			d[k] = v
		}
	}
	return d
}

// withBody: HTTP status aur jawab ki pehchaan + masked body jodo (raw body kabhi nahi).
func (e *Error) withBody(status int, data []byte) *Error {
	if status != 0 {
		e.HTTPStatus = status
	}
	e.BodyKind, e.Keys, e.NSEStatus, e.NSEReason, e.NSECode = describeBody(data)
	e.Body = MaskBody(data)
	return e
}

// withTransport: network/TLS/timeout jaisi galti ka type aur message (url.Error khol kar: URL nahi).
func (e *Error) withTransport(err error) *Error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	if err != nil {
		e.TransportType = fmt.Sprintf("%T", err)
		e.TransportMsg = transportText(err)
	}
	return e
}

// transportPrefixes: Go ke apne network/TLS errors aise shuru hote hain; inme URL, body ya secret
// nahi hota. Kisi aur (custom transport) ka message nahi rakhte, sirf type.
var transportPrefixes = []string{"dial tcp", "read tcp", "write tcp", "net/http: ", "http: ", "http2: ", "tls: ",
	"x509: ", "remote error: tls", "EOF", "unexpected EOF", "context deadline exceeded", "context canceled", "lookup ",
	"proxyconnect tcp", "i/o timeout", "connection reset"}

func transportText(err error) string {
	msg := err.Error()
	for _, p := range transportPrefixes {
		if strings.HasPrefix(msg, p) {
			return clip(maskText(msg), 200)
		}
	}
	return ""
}

var safeKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

// describeBody: jawab ka prakaar, top-level keys ke naam, aur status/reason/code (saaf karke).
func describeBody(data []byte) (kind string, keys []string, status, reason, code string) {
	t := bytes.TrimSpace(data)
	switch {
	case len(t) == 0:
		return "empty", nil, "", "", ""
	case t[0] == '<':
		return "html", nil, "", "", ""
	case t[0] == '[':
		return "array", nil, "", "", ""
	case t[0] != '{':
		return "text", nil, "", "", ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(t, &m) != nil {
		return "bad-json", nil, "", "", ""
	}
	for k := range m {
		if len(keys) < 40 && safeKeyRe.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	short := func(s string) string { return clip(reasonText(s, ""), 20) }
	for _, k := range []string{"reasonCode", "errorCode", "code"} {
		if code = short(jsonScalar(m[k])); code != "" {
			break
		}
	}
	return "object", keys, short(jsonScalar(m["status"])), reasonText(jsonScalar(m["reason"]), ""), code
}

// jsonScalar: string ya number ko text; baaki khaali.
func jsonScalar(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

// Unwrap: sirf context errors jaisi wajah.
func (e *Error) Unwrap() error { return e.cause }

// NotSent: request NSE tak gayi hi nahi (validation, login guard, limiter, context pehle hi band).
func NotSent(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.local
}

func (e *Error) Is(target error) bool {
	return target == ErrEIPO || (e.Kind != nil && target == e.Kind)
}

// reasonText: NSE ka "reason" error me daalne layak: chhota aur bina control characters ke.
func reasonText(reason, fallback string) string {
	r := strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, strings.TrimSpace(reason))
	r = RedactPII(r) // NSE reason me PAN/UPI/BO id aa sakta hai
	if runes := []rune(r); len(runes) > 100 {
		r = string(runes[:100])
	}
	if r == "" {
		return fallback
	}
	return r
}
