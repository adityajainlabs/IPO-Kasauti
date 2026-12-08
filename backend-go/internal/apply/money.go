package apply

import (
	"fmt"
	"math"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Saara hisaab paise (int64) me: float ki galti nahi.

// rupeesToPaise: app ka number (2 decimal tak) paise me. Zyada decimal ya galat = false.
func rupeesToPaise(f float64) (int64, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 || f > 1e10 {
		return 0, false
	}
	p := math.Round(f * 100)
	if math.Abs(f*100-p) > 1e-6 {
		return 0, false
	}
	return int64(p), true
}

// numberPaise: NSE ka Number (rupee) paise me. Na ho ya galat = false.
func numberPaise(n eipo.Number) (int64, bool) {
	f, ok := n.Float()
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1e13 {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

// formatPaise: NSE ke liye "106" ya "105.50".
func formatPaise(p int64) string {
	if p%100 == 0 {
		return fmt.Sprintf("%d", p/100)
	}
	return fmt.Sprintf("%d.%02d", p/100, p%100)
}

// paiseRupees: JSON jawab ke liye.
func paiseRupees(p int64) float64 { return float64(p) / 100 }
