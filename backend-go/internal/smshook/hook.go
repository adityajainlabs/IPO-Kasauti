// Package smshook is the Supabase Auth "Send SMS" HTTP hook: it verifies the Standard Webhooks
// signature, applies per-phone and overall limits, and sends the OTP through MSG91.
//
// OTP, phone number aur MSG91 auth key kabhi log nahi hote (phone sirf aakhri 4 ank).
package smshook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Path is where Supabase calls the hook.
const Path = "/hooks/supabase/send-sms"

const (
	// TimestampTolerance: webhook-timestamp itna purana ya aage ho to 401 (replay se bachav).
	TimestampTolerance = 5 * time.Minute
	maxBody            = 64 << 10 // Supabase 20KB tak bhejta hai
	maxWebhookID       = 256
)

// Limits on OTP SMS.
type Limits struct {
	PerPhone10Min int // ek phone par 10 min me
	PerPhoneDay   int // ek phone par 24 ghante me
	PerHourTotal  int // saare phone mila kar ek ghante me
}

// DefaultLimits: user ke niyam (3 / 10 min, 10 / din) aur kul chhat.
var DefaultLimits = Limits{PerPhone10Min: 3, PerPhoneDay: 10, PerHourTotal: 300}

// Handler serves POST Path.
type Handler struct {
	keys   [][]byte
	sender Sender
	limits Limits
	now    func() time.Time
	log    *slog.Logger

	mu       sync.Mutex
	byPhone  map[string][]time.Time // phone -> pichhle 24 ghante ke SMS
	total    []time.Time            // pichhle ek ghante ke saare SMS
	seenIDs  map[string]time.Time   // kamyaab webhook-id (Supabase dobara bheje to SMS dobara nahi)
	lastSwep time.Time
}

// New builds the handler. keys = HMAC keys (config.HookSecretKeys). now nil = time.Now.
func New(keys [][]byte, sender Sender, limits Limits, log *slog.Logger, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Handler{keys: keys, sender: sender, limits: limits, now: now, log: log,
		byPhone: map[string][]time.Time{}, seenIDs: map[string]time.Time{}}
}

type payload struct {
	User struct {
		Phone string `json:"phone"`
	} `json:"user"`
	SMS struct {
		OTP string `json:"otp"`
	} `json:"sms"`
}

var otpRe = regexp.MustCompile(`^[0-9]{4,10}$`)

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	id := r.Header.Get("webhook-id")
	if !h.verify(id, r.Header.Get("webhook-timestamp"), r.Header.Get("webhook-signature"), body) {
		h.log.WarnContext(r.Context(), "sms hook: signature check failed")
		writeError(w, http.StatusUnauthorized, "Invalid signature.")
		return
	}
	var p payload
	if err := json.Unmarshal(body, &p); err != nil || !otpRe.MatchString(p.SMS.OTP) {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	mobile, ok := IndianMobile(p.User.Phone)
	if !ok {
		h.log.InfoContext(r.Context(), "sms hook: non-Indian or invalid number refused")
		writeError(w, http.StatusBadRequest, "Only Indian (+91) mobile numbers are supported.")
		return
	}
	last4 := mobile[len(mobile)-4:]

	if h.alreadySent(id) {
		writeOK(w) // Supabase ne wahi request dobara bheji: SMS dobara nahi
		return
	}
	if msg, ok := h.reserve(mobile); !ok {
		h.log.WarnContext(r.Context(), "sms hook: rate limited", "phone_last4", last4)
		writeError(w, http.StatusTooManyRequests, msg)
		return
	}
	if err := h.sender.SendOTP(r.Context(), mobile, p.SMS.OTP); err != nil {
		// err me URL/OTP/key nahi hota (ErrSend).
		h.log.ErrorContext(r.Context(), "sms hook: msg91 send failed", "phone_last4", last4, "error", err.Error())
		writeError(w, http.StatusInternalServerError, "The SMS could not be sent. Please try again.")
		return
	}
	h.markSent(id)
	h.log.InfoContext(r.Context(), "sms hook: otp sms sent", "phone_last4", last4)
	writeOK(w)
}

// verify: Standard Webhooks v1: base64(HMAC-SHA256(key, id.timestamp.body)), header
// "v1,<sig> v1,<sig2>", timestamp ±5 min, constant-time compare.
func (h *Handler) verify(id, ts, sigHeader string, body []byte) bool {
	if id == "" || len(id) > maxWebhookID || ts == "" || sigHeader == "" || len(h.keys) == 0 {
		return false
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	if d := h.now().Sub(time.Unix(sec, 0)); d > TimestampTolerance || d < -TimestampTolerance {
		return false
	}
	msg := make([]byte, 0, len(id)+len(ts)+len(body)+2)
	msg = append(append(append(append(append(msg, id...), '.'), ts...), '.'), body...)
	for _, key := range h.keys {
		mac := hmac.New(sha256.New, key)
		mac.Write(msg)
		want := []byte(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		for _, part := range strings.Fields(sigHeader) {
			v, sig, ok := strings.Cut(part, ",")
			if ok && v == "v1" && hmac.Equal([]byte(sig), want) {
				return true
			}
		}
	}
	return false
}

// IndianMobile: "+919876543210" ya "919876543210" -> "919876543210" (MSG91 format). Sirf +91 aur
// 6-9 se shuru hone wale 10 ank.
func IndianMobile(phone string) (string, bool) {
	d := strings.TrimPrefix(strings.TrimSpace(phone), "+")
	if len(d) != 12 || !strings.HasPrefix(d, "91") || d[2] < '6' || d[2] > '9' {
		return "", false
	}
	for _, c := range d {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return d, true
}

// reserve: seema me ho to gin lo. Mana ho to user ke liye message.
func (h *Handler) reserve(mobile string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	h.sweep(now)
	h.total = within(h.total, now, time.Hour)
	times := within(h.byPhone[mobile], now, 24*time.Hour)
	recent := 0
	for _, t := range times {
		if now.Sub(t) < 10*time.Minute {
			recent++
		}
	}
	switch {
	case recent >= h.limits.PerPhone10Min:
		h.byPhone[mobile] = times
		return "Too many OTP requests for this number. Please try again after 10 minutes.", false
	case len(times) >= h.limits.PerPhoneDay:
		h.byPhone[mobile] = times
		return "Too many OTP requests for this number today. Please try again tomorrow.", false
	case len(h.total) >= h.limits.PerHourTotal:
		h.byPhone[mobile] = times
		return "OTP service is busy. Please try again later.", false
	}
	h.byPhone[mobile] = append(times, now)
	h.total = append(h.total, now)
	return "", true
}

func (h *Handler) alreadySent(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.seenIDs[id]
	return ok && h.now().Sub(t) < 2*TimestampTolerance
}

func (h *Handler) markSent(id string) {
	h.mu.Lock()
	h.seenIDs[id] = h.now()
	h.mu.Unlock()
}

// sweep: purani entries hatao taaki memory na badhe (har 10 min me ek baar).
func (h *Handler) sweep(now time.Time) {
	if now.Sub(h.lastSwep) < 10*time.Minute {
		return
	}
	h.lastSwep = now
	for k, v := range h.byPhone {
		if v = within(v, now, 24*time.Hour); len(v) == 0 {
			delete(h.byPhone, k)
		} else {
			h.byPhone[k] = v
		}
	}
	for k, t := range h.seenIDs {
		if now.Sub(t) >= 2*TimestampTolerance {
			delete(h.seenIDs, k)
		}
	}
}

func within(ts []time.Time, now time.Time, d time.Duration) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if now.Sub(t) < d {
			out = append(out, t)
		}
	}
	return out
}

func writeOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("{}"))
}

// writeError: Supabase hook error format {"error":{"http_code":N,"message":"..."}}. Content-Type
// application/json zaroori. retry-after kabhi nahi: Supabase dobara na bheje (SMS dobara na jaaye).
func writeError(w http.ResponseWriter, status int, msg string) {
	body, _ := json.Marshal(map[string]any{"error": map[string]any{"http_code": status, "message": msg}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
