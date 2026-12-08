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
	"errors"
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

	local bool  // NSE tak request gayi hi nahi (client ne khud roka)
	cause error // context jaisi wajah (errors.Is ke liye); message me nahi
}

func (e *Error) Error() string { return "eIPO " + e.Op + ": " + e.Msg }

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
