package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipsync"
)

// Session: API ka eIPO client, jobs ke liye. Login = EnsureSession: chalu token ho to naya
// login nahi (ipsync.Run har run me Login bulata hai).
type Session struct{ C *eipo.Client }

func (s Session) Login(ctx context.Context) error { return s.C.EnsureSession(ctx) }
func (s Session) IPOMaster(ctx context.Context) ([]eipo.IPOMaster, error) {
	return s.C.IPOMaster(ctx)
}
func (s Session) Catwise(ctx context.Context, symbol string) ([]eipo.Catwise, error) {
	return s.C.Catwise(ctx, symbol)
}
func (s Session) Holidays(ctx context.Context, from, to time.Time) ([]eipo.Holiday, error) {
	return s.C.Holidays(ctx, from, to)
}
func (s Session) AllotmentWindow(ctx context.Context, from, to time.Time) ([]eipo.Allotment, error) {
	return s.C.AllotmentWindow(ctx, from, to)
}

// errFields: log ke liye. *eipo.Error ka text (secret kabhi nahi), warna DB jaisi galti ka
// secret-free varnan.
func errFields(err error) []any {
	var e *eipo.Error
	if errors.As(err, &e) {
		return []any{"nse_error", e.Error(), "not_sent", eipo.NotSent(err)}
	}
	return []any{"error", db.DescribeError(err)}
}

// Session dono interfaces poore karta hai (compile time jaanch).
var (
	_ ipsync.NSE          = Session{}
	_ apply.WindowFetcher = Session{}
)
