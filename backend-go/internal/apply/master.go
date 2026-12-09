package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// ErrMasterUnavailable: ipomaster nahi mila (NSE/file). API 503 deta hai.
var ErrMasterUnavailable = errors.New("ipo master unavailable")

// Masters: symbol -> ipomaster row. Nahi mila = (nil, nil).
type Masters interface {
	Get(ctx context.Context, symbol string) (*eipo.IPOMaster, error)
}

// FileMasters: dry run. NSE ka saved ipomaster JSON (list ya {"data": [...]}), shuru me ek baar.
type FileMasters struct{ rows map[string]eipo.IPOMaster }

func LoadFileMasters(path string) (*FileMasters, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("APPLY_IPOMASTER_FILE could not be read")
	}
	rows, err := parseMasters(b)
	if err != nil {
		return nil, errors.New("APPLY_IPOMASTER_FILE is not an ipomaster JSON list")
	}
	return &FileMasters{rows: rows}, nil
}

func parseMasters(b []byte) (map[string]eipo.IPOMaster, error) {
	var list []eipo.IPOMaster
	if err := json.Unmarshal(b, &list); err != nil {
		var wrapped struct {
			Data []eipo.IPOMaster `json:"data"`
		}
		if err2 := json.Unmarshal(b, &wrapped); err2 != nil || wrapped.Data == nil {
			return nil, err
		}
		list = wrapped.Data
	}
	rows := make(map[string]eipo.IPOMaster, len(list))
	for _, m := range list {
		rows[strings.ToUpper(string(m.Symbol))] = m
	}
	return rows, nil
}

func (f *FileMasters) Get(_ context.Context, symbol string) (*eipo.IPOMaster, error) {
	if m, ok := f.rows[strings.ToUpper(symbol)]; ok {
		return &m, nil
	}
	return nil, nil
}

// MasterFetcher: *eipo.Client.
type MasterFetcher interface {
	IPOMaster(ctx context.Context) ([]eipo.IPOMaster, error)
}

// LiveMasters: NSE ipomaster, 5 min cache. Ek waqt me ek hi fetch (mutex).
type LiveMasters struct {
	Fetch MasterFetcher
	TTL   time.Duration
	Now   func() time.Time

	mu   sync.Mutex
	at   time.Time
	rows map[string]eipo.IPOMaster
}

func (l *LiveMasters) Get(ctx context.Context, symbol string) (*eipo.IPOMaster, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now
	if l.Now != nil {
		now = l.Now
	}
	ttl := l.TTL
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if l.rows == nil || now().Sub(l.at) >= ttl {
		list, err := l.Fetch.IPOMaster(ctx)
		if err != nil {
			// Asli wajah saath rahe (log ke liye, nseErr dekho); errors.Is dono par chalta hai.
			return nil, fmt.Errorf("%w: %w", ErrMasterUnavailable, err)
		}
		rows := make(map[string]eipo.IPOMaster, len(list))
		for _, m := range list {
			rows[strings.ToUpper(string(m.Symbol))] = m
		}
		l.rows, l.at = rows, now()
	}
	if m, ok := l.rows[strings.ToUpper(symbol)]; ok {
		return &m, nil
	}
	return nil, nil
}

// nseErr: NSE galti ke log fields. Sirf *eipo.Error ka text (usme kabhi password/token/URL nahi);
// koi aur error ho to sirf uska type, text nahi.
func nseErr(err error) []any {
	var e *eipo.Error
	if errors.As(err, &e) {
		return e.LogFields()
	}
	var inner error = err
	if u, ok := err.(interface{ Unwrap() []error }); ok && errors.Is(err, ErrMasterUnavailable) {
		for _, x := range u.Unwrap() {
			if x != ErrMasterUnavailable {
				inner = x
			}
		}
	}
	return []any{"error_type", errType(inner)}
}

// Refresher: Masters jo cache tod kar NSE se taaza la sake (queue sender, tick me ek baar).
type Refresher interface {
	Refresh(ctx context.Context) error
}

// Refresh: cache chahe taaza ho, NSE se dobara.
func (l *LiveMasters) Refresh(ctx context.Context) error {
	l.mu.Lock()
	l.rows = nil
	l.mu.Unlock()
	_, err := l.Get(ctx, "")
	return err
}

// nseDiag: event payload ke liye wahi jaankari (nseErr jaisa niyam: anjaan error ka sirf type).
func nseDiag(err error) map[string]any {
	var e *eipo.Error
	if errors.As(err, &e) {
		return e.Diag()
	}
	return map[string]any{"error_type": errType(err)}
}

// nseHTTP: NSE ka HTTP status (application_events.http_status). 0 = HTTP jawab mila hi nahi.
func nseHTTP(err error) int {
	var e *eipo.Error
	if errors.As(err, &e) {
		return e.HTTPStatus
	}
	return 0
}
