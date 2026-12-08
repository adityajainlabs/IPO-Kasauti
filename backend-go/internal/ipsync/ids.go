// Package ipsync: NSE eIPO ka data Supabase (ipos, ipo_sources, ipo_subscription_snapshots) me.
// Logic yahan, wiring cmd/sync me. Sab kuch ek pgx.Tx par chalta hai.
package ipsync

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Namespace: is se saare canonical ids bante hain (purane, ab hataye gaye Python resolver jaisa: purane ids wahi rahein).
// Ise kabhi mat badalna.
var Namespace = mustUUID("6f1d3b1e-5c1b-4e0a-9d57-1b0c4f6a2e11")

func mustUUID(s string) [16]byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != 16 {
		panic("galat uuid: " + s)
	}
	var u [16]byte
	copy(u[:], b)
	return u
}

// UUIDv5: RFC 4122 v5 (SHA-1), Python ke uuid.uuid5 jaisa.
func UUIDv5(ns [16]byte, name string) string {
	h := sha1.New()
	h.Write(ns[:])
	h.Write([]byte(name))
	var u [16]byte
	copy(u[:], h.Sum(nil)[:16])
	u[6] = (u[6] & 0x0f) | 0x50
	u[8] = (u[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// IPOID: naye issue ka canonical id, "nse|SYMBOL|YYYY-MM-DD" se.
func IPOID(source, symbol string, openDate time.Time) string {
	return UUIDv5(Namespace, source+"|"+symbol+"|"+DateString(openDate))
}

// DateString: IST tareekh "YYYY-MM-DD".
func DateString(t time.Time) string { return t.In(eipo.IST).Format("2006-01-02") }

// --- naam ----------------------------------------------------------------------

var (
	formerlyRe   = regexp.MustCompile(`\([\s\v\p{Z}]*formerly.*?(?:\)|$)`)
	nonAlnumRe   = regexp.MustCompile(`[^a-z0-9 ]+`)
	nameSuffixes = map[string]bool{"limited": true, "ltd": true, "private": true, "pvt": true}
)

// NameKey: resolver.py ke normalize_name ka hubahu port.
// 'Foodlink F&B Holdings (India) Limited' -> 'foodlink f and b holdings india'.
func NameKey(name string) string {
	// Python 'İ'.lower() = 'i' + U+0307; Go ka ToLower sirf 'i' deta hai. Python jaisa rakho.
	s := strings.ToLower(strings.ReplaceAll(name, "İ", "i̇"))
	s = formerlyRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&", " and ")
	s = nonAlnumRe.ReplaceAllString(s, " ")
	tokens := strings.Fields(s)
	for len(tokens) > 1 && nameSuffixes[tokens[len(tokens)-1]] {
		tokens = tokens[:len(tokens)-1]
	}
	return strings.Join(tokens, " ")
}

// --- status --------------------------------------------------------------------

// ListingWaitDays: band hone ke itne din baad bhi koi listing date (asli ya anumaanit) na ho to
// 'archived'.
const ListingWaitDays = 30

// TodayIST: now ki IST tareekh (aadhi raat).
func TodayIST(now time.Time) time.Time {
	y, m, d := now.In(eipo.IST).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, eipo.IST)
}

func days(from, to time.Time) int {
	return int(TodayIST(to).Sub(TodayIST(from)).Hours() / 24)
}

// StatusNow: sync ke status refresh ka niyam (SQL: statusExpr). current = abhi ka status;
// listed ek baar laga to hamesha listed. Listing = asli, warna anumaanit (est) listing date:
// anumaan hai, jab tak asli listing date ka source nahi.
func StatusNow(current string, open, close, listing, estListing *time.Time, today time.Time) string {
	if current == "listed" {
		return "listed"
	}
	if listing == nil {
		listing = estListing
	}
	return Status(open, close, listing, today)
}

// Status: parse.py ke compute_status jaisa (naye row ke liye; refresh StatusNow se).

func Status(open, close, listing *time.Time, today time.Time) string {
	switch {
	case listing != nil && days(*listing, today) >= 0:
		return "listed"
	case open == nil || days(today, *open) > 0:
		return "upcoming"
	case close == nil || days(today, *close) >= 0:
		return "open"
	case days(*close, today) > ListingWaitDays:
		return "archived"
	}
	return "closed"
}
