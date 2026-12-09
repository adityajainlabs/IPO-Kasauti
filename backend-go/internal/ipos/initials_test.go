package ipos_test

import (
	"testing"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipos"
)

func TestInitials(t *testing.T) {
	for name, want := range map[string]string{
		"Gujarat Vidyut Limited":                "GV",
		"Guj Victory Ltd.":                      "GV",
		"Foodlink F&B Holdings (India) Limited": "FF",
		"Zomato Limited":                        "ZO",
		"zomato":                                "ZO",
		"X Ltd":                                 "X",
		"Limited":                               "LI", // sirf suffix: wahi shabd
		"Acme Private Limited":                  "AC",
		"Acme Tools Pvt Ltd":                    "AT",
		"New Co Limited (Formerly known as Old Name Pvt Ltd)": "NC",
		"3M India Limited":      "3I",
		"  spaced   out  name ": "SO",
		"भारत उद्योग लिमिटेड": "भउ",
		"":        "?",
		"(&) ---": "?",
	} {
		if got := ipos.Initials(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}
