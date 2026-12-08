package eipo

import (
	"strings"
	"time"
)

// IST: NSE ki saari tareekhein aur samay. FixedZone isliye ki Windows par tzdata na ho tab bhi chale
// (India me DST nahi hota).
var IST = time.FixedZone("IST", 5*60*60+30*60)

const (
	DateLayout     = "02-01-2006"          // dd-MM-yyyy
	TimeLayout     = "15:04:05"            // HH:mm:ss
	DateTimeLayout = "02-01-2006 15:04:05" // dd-MM-yyyy HH:mm:ss
)

// ParseDate: "dd-MM-yyyy" (aage samay ho to bhi chalega) -> us din ki IST aadhi raat.
func ParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) < len(DateLayout) || (len(s) > len(DateLayout) && s[len(DateLayout)] != ' ') {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(DateLayout, s[:len(DateLayout)], IST)
	return t, err == nil
}

// ParseDateTime: "dd-MM-yyyy HH:mm:ss" IST me.
func ParseDateTime(s string) (time.Time, bool) {
	t, err := time.ParseInLocation(DateTimeLayout, strings.TrimSpace(s), IST)
	return t, err == nil
}

// ParseTime: "HH:mm:ss" -> aadhi raat se kitna samay.
func ParseTime(s string) (time.Duration, bool) {
	t, err := time.Parse(TimeLayout, strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute +
		time.Duration(t.Second())*time.Second, true
}

// FormatDate: t ko IST me "dd-MM-yyyy".
func FormatDate(t time.Time) string { return t.In(IST).Format(DateLayout) }
