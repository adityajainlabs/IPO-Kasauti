package apply

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// NSE eIPO callbacks (WEB API v1.20.7, chapter "Callback APIs"). NSE hamare server ko POST karta hai:
//
//	/eipo/callback/v1/appdpstatus   DP verification status
//	/eipo/callback/v1/apppaystatus  UPI payment status
//	/eipo/callback/v1/notification  IPO/category notification
//
// Authorization header = base64(hex(SHA256(hex(SHA1(password))))) (lowercase hex; doc ka
// "Pass@123" example isi se milta hai). Jawab NSE format: {"status":"success"} ya
// {"status":"failed","reason":"..."}.

// CallbackPrefix: chi route.
const CallbackPrefix = "/eipo/callback/v1"

const callbackMaxBody = 64 << 10

// CallbackAuthHeader: password se NSE ka Authorization value.
func CallbackAuthHeader(password string) string {
	s1 := sha1.Sum([]byte(password))
	s2 := sha256.Sum256([]byte(hex.EncodeToString(s1[:])))
	return base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(s2[:])))
}

// CallbackStore: callbacks ka DB (role ipo_app).
type CallbackStore interface {
	// FindByNumber: asli (dry run nahi) application ka id. Nahi = ErrNotFound.
	FindByNumber(ctx context.Context, symbol, number string) (string, error)
	UpdateDP(ctx context.Context, id string, flag string, failCode, reason *string) error
	UpdatePay(ctx context.Context, id string, status *int32, blockedPaise *int64, reason *string) error
	AddEvent(ctx context.Context, appID, kind string, httpStatus int, payload map[string]any) error
}

// Callbacks: http.Handler (chi par CallbackPrefix + "/{kind}").
type Callbacks struct {
	expected []byte
	store    CallbackStore
	log      *slog.Logger
	now      func() time.Time
}

// NewCallbacks: password khaali = nil (route 404).
func NewCallbacks(password string, store CallbackStore, log *slog.Logger) *Callbacks {
	if password == "" || store == nil {
		return nil
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Callbacks{expected: []byte(CallbackAuthHeader(password)), store: store, log: log, now: time.Now}
}

type cbReply struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func reply(w http.ResponseWriter, code int, status, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(cbReply{Status: status, Reason: reason})
}

const notExist = "Application no does not exist"

var (
	cbSymbolRe = regexp.MustCompile(`^[A-Z0-9&_-]{1,12}$`)
	cbAppNoRe  = regexp.MustCompile(`^[A-Z0-9]{1,16}$`)
)

func (c *Callbacks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimPrefix(r.URL.Path, CallbackPrefix+"/")
	if kind != "appdpstatus" && kind != "apppaystatus" && kind != "notification" {
		reply(w, http.StatusNotFound, "failed", "Not found")
		return
	}
	if r.Method != http.MethodPost {
		reply(w, http.StatusMethodNotAllowed, "failed", "Method not allowed")
		return
	}
	got := []byte(strings.TrimSpace(r.Header.Get("Authorization")))
	if subtle.ConstantTimeCompare(got, c.expected) != 1 {
		c.log.WarnContext(r.Context(), "eipo callback unauthorized", "kind", kind)
		reply(w, http.StatusUnauthorized, "failed", "Unauthorized")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, callbackMaxBody))
	if err != nil {
		reply(w, http.StatusRequestEntityTooLarge, "failed", "Request too large")
		return
	}
	ctx := context.WithoutCancel(r.Context())
	switch kind {
	case "appdpstatus":
		c.dpStatus(ctx, w, body)
	case "apppaystatus":
		c.payStatus(ctx, w, body)
	default:
		c.notification(ctx, w, body)
	}
}

type dpBody struct {
	Symbol            eipo.Text `json:"symbol"`
	ApplicationNumber eipo.Text `json:"applicationNumber"`
	DPVerStatusFlag   eipo.Text `json:"dpVerStatusFlag"`
	DPVerFailCode     eipo.Text `json:"dpVerFailCode"`
	DPVerReason       eipo.Text `json:"dpVerReason"`
}

type payBody struct {
	Symbol               eipo.Text   `json:"symbol"`
	ApplicationNumber    eipo.Text   `json:"applicationNumber"`
	UPIPaymentStatusFlag eipo.Number `json:"upiPaymentStatusFlag"`
	UPIAmtBlocked        eipo.Number `json:"upiAmtBlocked"`
	UPIPayReason         eipo.Text   `json:"upiPayReason"`
}

type notificationBody struct {
	Type      eipo.Number     `json:"type"`
	Symbol    eipo.Text       `json:"symbol"`
	Data      json.RawMessage `json:"data"`
	Timestamp eipo.Text       `json:"timestamp"`
}

// find: hamari application. false = jawab likh diya gaya.
func (c *Callbacks) find(ctx context.Context, w http.ResponseWriter, kind string, symbol, number eipo.Text) (string, bool) {
	sym, num := strings.TrimSpace(string(symbol)), strings.TrimSpace(string(number))
	if !cbSymbolRe.MatchString(sym) || !cbAppNoRe.MatchString(num) {
		reply(w, http.StatusOK, "failed", notExist)
		return "", false
	}
	id, err := c.store.FindByNumber(ctx, sym, num)
	switch {
	case errors.Is(err, ErrNotFound):
		c.event(ctx, "", "callback.unknown", map[string]any{"callback": kind, "symbol": sym})
		reply(w, http.StatusOK, "failed", notExist)
		return "", false
	case err != nil:
		c.log.ErrorContext(ctx, "eipo callback db error", "kind", kind, "error_type", errType(err))
		reply(w, http.StatusServiceUnavailable, "failed", "Temporarily unavailable")
		return "", false
	}
	return id, true
}

func (c *Callbacks) dpStatus(ctx context.Context, w http.ResponseWriter, raw []byte) {
	var b dpBody
	if json.Unmarshal(raw, &b) != nil {
		reply(w, http.StatusBadRequest, "failed", "Invalid request")
		return
	}
	flag := strings.ToUpper(strings.TrimSpace(string(b.DPVerStatusFlag)))
	if flag != "P" && flag != "S" && flag != "F" {
		reply(w, http.StatusBadRequest, "failed", "Invalid dpVerStatusFlag")
		return
	}
	id, ok := c.find(ctx, w, "appdpstatus", b.Symbol, b.ApplicationNumber)
	if !ok {
		return
	}
	failCode := clip(strings.TrimSpace(string(b.DPVerFailCode)), 20)
	reason := reasonOf(string(b.DPVerReason))
	if err := c.store.UpdateDP(ctx, id, flag, failCode, reason); err != nil {
		c.log.ErrorContext(ctx, "eipo callback save failed", "kind", "appdpstatus", "error_type", errType(err))
		reply(w, http.StatusServiceUnavailable, "failed", "Temporarily unavailable")
		return
	}
	c.event(ctx, id, "callback.dpstatus", map[string]any{"dp_ver_status": flag, "dp_ver_fail_code": failCode})
	reply(w, http.StatusOK, "success", "")
}

func (c *Callbacks) payStatus(ctx context.Context, w http.ResponseWriter, raw []byte) {
	var b payBody
	if json.Unmarshal(raw, &b) != nil {
		reply(w, http.StatusBadRequest, "failed", "Invalid request")
		return
	}
	status := int32Of(b.UPIPaymentStatusFlag)
	if status == nil {
		reply(w, http.StatusBadRequest, "failed", "Invalid upiPaymentStatusFlag")
		return
	}
	id, ok := c.find(ctx, w, "apppaystatus", b.Symbol, b.ApplicationNumber)
	if !ok {
		return
	}
	var blocked *int64
	if p, ok := numberPaise(b.UPIAmtBlocked); ok {
		blocked = &p
	}
	reason := reasonOf(string(b.UPIPayReason))
	if err := c.store.UpdatePay(ctx, id, status, blocked, reason); err != nil {
		c.log.ErrorContext(ctx, "eipo callback save failed", "kind", "apppaystatus", "error_type", errType(err))
		reply(w, http.StatusServiceUnavailable, "failed", "Temporarily unavailable")
		return
	}
	c.event(ctx, id, "callback.paystatus", map[string]any{"upi_payment_status": *status, "upi_amt_blocked": b.UPIAmtBlocked.Raw()})
	reply(w, http.StatusOK, "success", "")
}

func (c *Callbacks) notification(ctx context.Context, w http.ResponseWriter, raw []byte) {
	var b notificationBody
	if json.Unmarshal(raw, &b) != nil {
		reply(w, http.StatusBadRequest, "failed", "Invalid request")
		return
	}
	var data struct {
		Category eipo.Text `json:"category"`
	}
	_ = json.Unmarshal(b.Data, &data)
	c.event(ctx, "", "callback.notification", map[string]any{"type": b.Type.Raw(),
		"symbol": *clipOr(string(b.Symbol), 12), "category": *clipOr(string(data.Category), 14),
		"timestamp": *clipOr(string(b.Timestamp), 32)})
	reply(w, http.StatusOK, "success", "")
}

func clipOr(s string, n int) *string {
	if p := clip(strings.TrimSpace(s), n); p != nil {
		return p
	}
	empty := ""
	return &empty
}

func (c *Callbacks) event(ctx context.Context, appID, kind string, payload map[string]any) {
	if err := c.store.AddEvent(ctx, appID, kind, 0, payload); err != nil {
		c.log.ErrorContext(ctx, "callback event insert failed", "kind", kind, "error_type", errType(err))
	}
}
