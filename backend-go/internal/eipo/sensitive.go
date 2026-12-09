package eipo

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"unicode"
)

// Sensitive: investor ki value (PAN, UPI, DP id, BO id, naam). Print, log, JSON me hamesha
// "****"; asli value sirf Reveal se (NSE request body banate waqt).
type Sensitive struct{ v string }

const masked = "****"

func NewSensitive(s string) Sensitive { return Sensitive{s} }

func (s Sensitive) Reveal() string                { return s.v }
func (s Sensitive) IsZero() bool                  { return s.v == "" }
func (Sensitive) String() string                  { return masked }
func (Sensitive) GoString() string                { return masked }
func (Sensitive) MarshalText() ([]byte, error)    { return []byte(masked), nil }
func (Sensitive) MarshalJSON() ([]byte, error)    { return []byte(`"` + masked + `"`), nil }
func (Sensitive) LogValue() slog.Value            { return slog.StringValue(masked) }
func (s *Sensitive) UnmarshalText(_ []byte) error { *s = Sensitive{}; return nil } // jawab se kabhi nahi

var (
	panRe    = regexp.MustCompile(`[A-Za-z]{5}[0-9]{4}[A-Za-z]`)
	upiRe    = regexp.MustCompile(`[A-Za-z0-9._-]{2,}@[A-Za-z][A-Za-z0-9.]{1,}`)
	digitsRe = regexp.MustCompile(`[0-9]{8,}`) // DP/BO id, account, phone
	dpIDRe   = regexp.MustCompile(`IN[0-9]{6}`)
)

// RedactPII: PAN, UPI id, IN+6 DP id aur 8+ ank ki ginti ko **** karta hai. NSE ke reason ya
// kisi bhi bahar se aaye text ko log/DB me daalne se pehle.
func RedactPII(s string) string {
	s = panRe.ReplaceAllString(s, masked)
	s = upiRe.ReplaceAllString(s, masked)
	s = dpIDRe.ReplaceAllString(s, masked)
	return digitsRe.ReplaceAllString(s, masked)
}

// --- NSE jawab ko save/log karne layak banana ---------------------------------------

const (
	maskedBodyMax  = 4000 // bytes; application_events.payload ki seema 16 KB hai
	maskedValueMax = 300
	maskedTextMax  = 1000
)

// safeKeys: in keys ki values rakhi jaati hain (investor ki pehchaan nahi). Baaki har key ki
// scalar value "****" (key ka naam dikhta hai), jab tak woh diagKeyRe jaisi na ho.
var safeKeys = map[string]bool{
	"symbol": true, "applicationnumber": true, "category": true, "depository": true, "nonasba": true,
	"allotmentmode": true, "upiflag": true, "bankcode": true, "locationcode": true, "timestamp": true,
	"dpverstatusflag": true, "dpverfailcode": true, "dpverreason": true, "upipaymentstatusflag": true,
	"upiamtblocked": true, "status": true, "reasoncode": true, "reason": true, "bids": true,
	"transactions": true, "activitytype": true, "bidreferencenumber": true, "series": true,
	"quantity": true, "atcutoff": true, "price": true, "amount": true, "remark": true,
	"message": true, "error": true, "errors": true, "errorcode": true, "code": true, "path": true,
	"data": true, "type": true, "title": true, "detail": true, "description": true,
	"allotedquantity": true, "nameofsecurity": true,
}

// verbatimKeys: hamari apni values; RedactPII inhe na bigade (application number me 8+ ank).
var verbatimKeys = map[string]bool{"symbol": true, "applicationnumber": true, "timestamp": true}

var (
	// sensitiveKeyRe: aisi key kabhi nahi khulti, chahe diagKeyRe se mile.
	sensitiveKeyRe = regexp.MustCompile(`(?i)pan|upi|name|dp|ben|client|holder|account|ifsc|token|password|secret|mobile|phone|email|address|cheque|dob|guardian|user|login|member`)
	// diagKeyRe: anjaan par galti samjhane wali keys (errorMessage, statusCode ...).
	diagKeyRe   = regexp.MustCompile(`(?i)(error|message|reason|status|code|detail|description|type|title|path|flag)$`)
	longTokenRe = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)
)

// MaskBody: NSE ka jawab, DB/log me rakhne layak. JSON: keys ke naam rehte hain, investor ki
// values (PAN, UPI, naam, DP/BO id, account ...) aur token "****". Baaki text: RedactPII + chhota.
func MaskBody(data []byte) string {
	t := bytes.TrimSpace(data)
	if len(t) == 0 {
		return ""
	}
	if t[0] == '{' || t[0] == '[' {
		dec := json.NewDecoder(bytes.NewReader(t))
		dec.UseNumber()
		var v any
		if dec.Decode(&v) == nil {
			if out, err := json.Marshal(maskValue("", v, true)); err == nil {
				return clip(string(out), maskedBodyMax)
			}
		}
	}
	return clip(maskText(string(t)), maskedTextMax)
}

// maskValue: keep = is jagah ki scalar values rakhi ja sakti hain (key safe hai).
func maskValue(key string, v any, keep bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, child := range x {
			lk := strings.ToLower(k)
			ok := safeKeys[lk] || (diagKeyRe.MatchString(k) && !sensitiveKeyRe.MatchString(k))
			out[k] = maskValue(lk, child, ok)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, child := range x {
			out[i] = maskValue(key, child, keep)
		}
		return out
	case nil:
		return nil
	case string:
		switch {
		case !keep:
			return masked
		case verbatimKeys[key]:
			return clip(x, maskedValueMax)
		}
		return clip(maskText(x), maskedValueMax)
	default: // json.Number, bool
		if !keep {
			return masked
		}
		return x
	}
}

// maskText: control characters hatao, PII aur lambi token-jaisi strings chhupao.
func maskText(s string) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(s, "?"))
	return longTokenRe.ReplaceAllString(RedactPII(s), masked)
}

func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return strings.ToValidUTF8(s[:max], "") + "…"
}
