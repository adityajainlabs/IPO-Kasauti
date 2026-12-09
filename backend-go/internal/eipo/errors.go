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

	// NSE jawab ki secret-free pehchaan (sirf log/event ke liye; Error() me nahi). Raw body kabhi nahi.
	HTTPStatus int      // 0 = pata nahi / jawab nahi
	BodyKind   string   // empty | object | array | html | text | bad-json
	NSEStatus  string   // jawab ka "status" (chhota, saaf)
	NSEReason  string   // jawab ka "reason" (reasonText: PII redact, 100 tak)
	Keys       []string // top-level JSON keys ke sirf naam (sorted)

	local bool  // NSE tak request gayi hi nahi (client ne khud roka)
	cause error // context jaisi wajah (errors.Is ke liye); message me nahi
}

func (e *Error) Error() string { return "eIPO " + e.Op + ": " + e.Msg }

// LogFields: slog ke liye key/value. Kabhi password, token, PAN, UPI nahi.
func (e *Error) LogFields() []any {
	d := e.Diag()
	f := []any{}
	for _, k := range []string{"nse_error", "not_sent", "http_status", "body_kind", "nse_status", "nse_reason", "response_keys"} {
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
	if e.BodyKind != "" {
		d["body_kind"] = e.BodyKind
	}
	if e.NSEStatus != "" {
		d["nse_status"] = e.NSEStatus
	}
	if e.NSEReason != "" {
		d["nse_reason"] = e.NSEReason
	}
	if len(e.Keys) > 0 {
		d["response_keys"] = strings.Join(e.Keys, ",")
	}
	return d
}

// withBody: HTTP status aur jawab ki pehchaan jodo (body khud kabhi nahi rakhte).
func (e *Error) withBody(status int, data []byte) *Error {
	if status != 0 {
		e.HTTPStatus = status
	}
	e.BodyKind, e.Keys, e.NSEStatus, e.NSEReason = describeBody(data)
	return e
}

var safeKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

// describeBody: jawab ka prakaar, top-level keys ke naam, aur status/reason (saaf karke).
func describeBody(data []byte) (kind string, keys []string, status, reason string) {
	t := bytes.TrimSpace(data)
	switch {
	case len(t) == 0:
		return "empty", nil, "", ""
	case t[0] == '<':
		return "html", nil, "", ""
	case t[0] == '[':
		return "array", nil, "", ""
	case t[0] != '{':
		return "text", nil, "", ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(t, &m) != nil {
		return "bad-json", nil, "", ""
	}
	for k := range m {
		if len(keys) < 40 && safeKeyRe.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	status = reasonText(jsonScalar(m["status"]), "")
	if r := []rune(status); len(r) > 20 {
		status = string(r[:20])
	}
	return "object", keys, status, reasonText(jsonScalar(m["reason"]), "")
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
