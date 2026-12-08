package eipo

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// NSE Appendix C ki seemayein per session hain; hum unse kam par chalte hain.
var opSpacing = map[string]time.Duration{
	"login":           500 * time.Millisecond, // NSE 2/s
	"add":             100 * time.Millisecond, // NSE 1000/s; hum 10/s
	"fetch":           50 * time.Millisecond,  // NSE 25/s; hum 20/s
	"allotment-fetch": 125 * time.Millisecond, // NSE 10/s; hum 8/s
}

// WindowInterval: allotment/{from}/{to} ek session me 15 min me ek baar (NSE).
const WindowInterval = 15 * time.Minute

// spacer: ek op ki do calls ke beech kam se kam gap. Intezaar ke dauraan mutex pakda rehta hai,
// isliye ek op ki calls line me chalti hain.
type spacer struct {
	mu     sync.Mutex
	gap    time.Duration
	last   time.Time
	called bool
}

func (s *spacer) wait(ctx context.Context, clock Clock) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := clock.Now()
	if s.called {
		if d := s.gap - now.Sub(s.last); d > 0 {
			if err := clock.Sleep(ctx, d); err != nil {
				return err
			}
			now = clock.Now()
		}
	}
	s.last, s.called = now, true
	return nil
}

// limit: op ka spacer (na ho to kuch nahi).
func (c *Client) limit(ctx context.Context, op string) error {
	s := c.spacers[op]
	if s == nil {
		return nil
	}
	if err := s.wait(ctx, c.clock); err != nil {
		return &Error{Op: op, Msg: "ruk gaye (context)", local: true, cause: err}
	}
	return nil
}

// reserveWindow: allotment window call ki jagah. 15 min me doosri = ErrRateLimited (NSE tak nahi).
func (c *Client) reserveWindow() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock.Now()
	if !c.windowLast.IsZero() && now.Sub(c.windowLast) < WindowInterval {
		wait := WindowInterval - now.Sub(c.windowLast)
		return &Error{Op: "allotment-window", Msg: fmt.Sprintf("15 min me ek hi call; %s baad", wait.Round(time.Second)),
			Kind: ErrRateLimited, local: true}
	}
	c.windowLast = now
	return nil
}
