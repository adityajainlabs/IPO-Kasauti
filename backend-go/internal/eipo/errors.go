// Package eipo: NSE eIPO member APIs ka client (sirf padhne wali calls).
//
// Do servers, ek base URL:
//   - WEB API v1: POST /v1/login se token, phir har call me header "Access-Token".
//     Token 1 ghante idle par expire hota hai.
//   - Query server: /mktdata/v1/{demand,catwise}/{symbol}, header
//     "Authorization: Basic base64(member^loginId:password)".
//
// Bid lagane wali APIs (transactions/*, eforms/*) jaan-boojh kar is package me NAHI hain.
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
	// ErrRateLimited: NSE ne HTTP 429 diya.
	ErrRateLimited = errors.New("eipo: rate limited")
)

// Error: eIPO ki galti. Message me kabhi koi secret ya URL nahi hota.
type Error struct {
	Op   string // login, ipomaster, demand ...
	Msg  string
	Kind error // ErrAuth, ErrRateLimited ya nil

	local bool // NSE tak request gayi hi nahi (client ne khud roka)
}

func (e *Error) Error() string { return "eIPO " + e.Op + ": " + e.Msg }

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
	if runes := []rune(r); len(runes) > 100 {
		r = string(runes[:100])
	}
	if r == "" {
		return fallback
	}
	return r
}
