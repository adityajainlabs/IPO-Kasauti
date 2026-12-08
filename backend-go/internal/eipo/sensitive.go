package eipo

import (
	"log/slog"
	"regexp"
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
