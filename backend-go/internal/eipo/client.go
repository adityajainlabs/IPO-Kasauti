package eipo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

const (
	UserAgent                = "ipo-kasauti/0.1"
	DefaultMinInterval       = 600 * time.Millisecond // do calls ke beech kam se kam itna gap
	DefaultHeartbeatInterval = 20 * time.Minute       // token 1 ghante idle par expire hota hai
	DefaultTimeout           = 20 * time.Second
	apiVersion               = "v1"
	defaultMaxLogins         = 2 // CLI: ek client ki poori umar me; API WithLoginLimit se
	maxBodyBytes             = 32 << 20
	logoutTimeout            = 10 * time.Second
	// heartbeatCallTimeout: ek heartbeat call ki seema; stop() itni der tak ruk sakta hai.
	heartbeatCallTimeout = 10 * time.Second
)

// Clock: samay aur intezaar. Tests nakli clock dete hain.
type Clock interface {
	Now() time.Time
	// Sleep d tak ruke; ctx band ho to pehle laute (ctx.Err() ke saath).
	Sleep(ctx context.Context, d time.Duration) error
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Option: New ke liye.
type Option func(*Client)

// WithHTTPClient: apna http.Client (transport, timeout). Redirects phir bhi band rehte hain.
func WithHTTPClient(hc *http.Client) Option { return func(c *Client) { c.httpClient = hc } }

// WithClock: nakli clock (tests).
func WithClock(clock Clock) Option { return func(c *Client) { c.clock = clock } }

// WithMinInterval: calls ke beech ka kam se kam gap. 0 = koi gap nahi.
func WithMinInterval(d time.Duration) Option { return func(c *Client) { c.minInterval = d } }

// WithLogger: heartbeat ki galtiyon ke liye.
func WithLogger(l *slog.Logger) Option { return func(c *Client) { c.log = l } }

// WithLoginLimit: per ke andar zyada se zyada max login (per 0 = client ki poori umar). Default 2
// poori umar (CLI). Lambi chalne wali API jaisi process e.g. 6 per ghanta.
func WithLoginLimit(max int, per time.Duration) Option {
	return func(c *Client) { c.loginMax, c.loginPer = max, per }
}

// WithLoginGate: har login se pehle; error = login nahi (NSE tak request nahi). nseguard counter ke
// liye (24 ghante me 2 failed = band).
func WithLoginGate(f func() error) Option { return func(c *Client) { c.loginGate = f } }

// WithLoginObserver: har us login ke baad bulaya jaata hai jis par NSE ne credentials ka faisla
// diya: success true, ya auth fail (failed, passwordExpired, HTTP 401/403) par false. Network
// error, HTTP 5xx aur client ki apni 2-login seema par nahi. Re-login bhi isme aata hai.
func WithLoginObserver(f func(success bool)) Option {
	return func(c *Client) {
		prev := c.onLogin
		if prev == nil {
			c.onLogin = f
			return
		}
		c.onLogin = func(ok bool) { prev(ok); f(ok) }
	}
}

// Client: ek NSE member session. Concurrent use ke liye surakshit. Kaam khatam hone par Close.
type Client struct {
	baseURL     string
	creds       config.EIPOCredentials
	httpClient  *http.Client
	clock       Clock
	minInterval time.Duration
	log         *slog.Logger
	onLogin     func(success bool)
	loginGate   func() error
	loginMax    int
	loginPer    time.Duration
	spacers     map[string]*spacer

	throttleMu sync.Mutex // sleep ke dauraan bhi pakda rehta hai: calls line me chalti hain
	lastCall   time.Time
	called     bool

	authMu sync.Mutex // ek waqt me ek hi login

	mu         sync.Mutex // neeche ke fields
	token      string
	loginTimes []time.Time
	windowLast time.Time
	closed     bool
	heartbeats []func()
}

// New: client banata hai, network call nahi karta. Pehli call par login hota hai.
func New(cfg *config.EIPOSettings, opts ...Option) (*Client, error) {
	if cfg == nil || cfg.BaseURL == "" {
		return nil, errors.New("eipo: config nahi hai (NSE_* aur EIPO_ENV set karo)")
	}
	c := &Client{
		baseURL:     strings.TrimRight(cfg.BaseURL, "/"),
		creds:       cfg.Credentials,
		clock:       realClock{},
		minInterval: DefaultMinInterval,
		log:         slog.New(slog.DiscardHandler),
		loginMax:    defaultMaxLogins,
		spacers:     map[string]*spacer{},
	}
	for op, gap := range opSpacing {
		c.spacers[op] = &spacer{gap: gap}
	}
	for _, opt := range opts {
		opt(c)
	}
	hc := http.Client{Timeout: DefaultTimeout}
	if c.httpClient != nil {
		hc = *c.httpClient
	}
	// Redirect kabhi follow nahi: Go doosre host par Authorization hata deta hai, Access-Token nahi.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.httpClient = &hc
	return c, nil
}

// --- HTTP ---------------------------------------------------------------------

func (c *Client) throttle(ctx context.Context) error {
	c.throttleMu.Lock()
	defer c.throttleMu.Unlock()
	now := c.clock.Now()
	if c.called {
		if wait := c.minInterval - now.Sub(c.lastCall); wait > 0 {
			if err := c.clock.Sleep(ctx, wait); err != nil {
				return err
			}
			now = c.clock.Now()
		}
	}
	c.lastCall, c.called = now, true
	return nil
}

// do: ek request. 429 = ErrRateLimited. Baaki status code wapas, faisla bulane wala kare.
func (c *Client) do(ctx context.Context, method, rawURL, op string, header http.Header, body any) (int, []byte, error) {
	status, _, data, err := c.doResp(ctx, method, rawURL, op, header, body)
	return status, data, err
}

// doResp: do jaisa, saath me response headers (sirf jaanch ke liye).
func (c *Client) doResp(ctx context.Context, method, rawURL, op string, header http.Header, body any) (int, http.Header, []byte, error) {
	if err := c.throttle(ctx); err != nil {
		return 0, nil, nil, &Error{Op: op, Msg: "ruk gaye (context)", local: true, cause: err}
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, &Error{Op: op, Msg: "request body nahi bani", local: true}
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return 0, nil, nil, &Error{Op: op, Msg: "request nahi bani", local: true}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	for k, vs := range header {
		req.Header[k] = vs
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, nil, (&Error{Op: op, Msg: "context band (timeout?)", cause: ctx.Err()}).withTransport(ctx.Err())
		}
		return 0, nil, nil, networkError(op, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		// Status mil chuka tha, body padhte waqt toota.
		e := networkError(op, err)
		e.HTTPStatus = resp.StatusCode
		return 0, nil, nil, e
	}
	if len(data) > maxBodyBytes {
		return 0, nil, nil, &Error{Op: op, Msg: "jawab bahut bada hai", HTTPStatus: resp.StatusCode}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return 0, nil, nil, (&Error{Op: op, Msg: "rate limit (HTTP 429)", Kind: ErrRateLimited}).withBody(resp.StatusCode, data)
	}
	return resp.StatusCode, resp.Header, data, nil
}

// networkError: Error() me sirf error ki kism (url.Error ke message me URL hota hai); type aur
// message alag fields me (withTransport: URL hata kar, mask karke).
func networkError(op string, err error) *Error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	return (&Error{Op: op, Msg: fmt.Sprintf("network error (%T)", err)}).withTransport(err)
}

// scrub: bahar jaane se pehle error ke text fields se is client ke credentials aur token hatao
// (NSE apne message me login id lauta sakta hai).
func (c *Client) scrub(err error) error {
	var e *Error
	if errors.As(err, &e) {
		e.Body, e.NSEReason, e.TransportMsg = c.redact(e.Body), c.redact(e.NSEReason), c.redact(e.TransportMsg)
		e.Msg = c.redact(e.Msg)
	}
	return err
}

func decode[T any](op string, data []byte) (*T, error) {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, (&Error{Op: op, Msg: "jawab JSON object nahi tha"}).withBody(0, data)
	}
	return &v, nil
}

// rows: "data"/"demand" list. status=failed + "No Records Found" = khaali list.
func rows[T any](op string, status, reason Text, raw json.RawMessage) ([]T, error) {
	if !strings.EqualFold(string(status), "success") {
		if strings.HasPrefix(strings.ToLower(string(reason)), "no record") {
			return []T{}, nil
		}
		return nil, &Error{Op: op, Msg: fmt.Sprintf("status=%q %s", string(status), reasonText(string(reason), "kaaran nahi bataya")),
			NSEStatus: reasonText(string(status), ""), NSEReason: reasonText(string(reason), "")}
	}
	out := []T{}
	if t := bytes.TrimSpace(raw); len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, (&Error{Op: op, Msg: "list samajh nahi aayi"}).withBody(0, raw)
	}
	return out, nil
}

// --- WEB API: login / token ------------------------------------------------------

type webResponse struct {
	Status Text            `json:"status"`
	Reason Text            `json:"reason"`
	Token  Text            `json:"token"`
	Data   json.RawMessage `json:"data"`
}

// Login: naya token. Fail ho to ErrAuth; kabhi apne aap dobara try nahi.
func (c *Client) Login(ctx context.Context) error {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.loginLocked(ctx)
}

// EnsureSession: token ho to kuch nahi; na ho to ek login. API ke andar ke jobs ise Login ki
// jagah lete hain, taaki chalu session na toote (poore system me ek hi NSE session).
func (c *Client) EnsureSession(ctx context.Context) error {
	c.mu.Lock()
	had := c.token != ""
	c.mu.Unlock()
	_, err := c.ensureToken(ctx, "login")
	if err == nil && had {
		c.log.InfoContext(ctx, "nse session ok", "session", "reuse")
	}
	return err
}

func (c *Client) loginLocked(ctx context.Context) error {
	err := c.attemptLogin(ctx)
	if err == nil {
		// Din ke logins ginne ke liye. Token / login ID kabhi nahi.
		c.log.InfoContext(ctx, "nse login ok", "session", "new")
	}
	if c.onLogin != nil {
		var e *Error
		switch {
		case err == nil:
			c.onLogin(true)
		case errors.As(err, &e) && e.Kind == ErrAuth && !e.local:
			c.onLogin(false)
		}
	}
	return err
}

func (c *Client) attemptLogin(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errClosed("login")
	}
	c.mu.Unlock()
	if c.loginGate != nil {
		if err := c.loginGate(); err != nil {
			return &Error{Op: "login", Msg: "login guard ne roka: " + err.Error(), Kind: ErrAuth, local: true}
		}
	}
	c.mu.Lock()
	now := c.clock.Now()
	if c.loginPer > 0 {
		kept := c.loginTimes[:0]
		for _, t := range c.loginTimes {
			if now.Sub(t) < c.loginPer {
				kept = append(kept, t)
			}
		}
		c.loginTimes = kept
	}
	if len(c.loginTimes) >= c.loginMax {
		c.mu.Unlock()
		return &Error{Op: "login", Msg: fmt.Sprintf("login seema poori (%d), ruk rahe hain", c.loginMax), Kind: ErrAuth, local: true}
	}
	c.loginTimes = append(c.loginTimes, now)
	c.mu.Unlock()
	if err := c.limit(ctx, "login"); err != nil {
		return err
	}

	payload := map[string]string{
		"member": c.creds.Member, "loginId": c.creds.LoginID, "password": c.creds.Password.Reveal(),
	}
	status, data, err := c.do(ctx, http.MethodPost, c.webURL("login"), "login", nil, payload)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return &Error{Op: "login", Msg: fmt.Sprintf("HTTP %d (IP whitelist / credentials jaancho)", status), Kind: ErrAuth}
	}
	if status >= 300 {
		return &Error{Op: "login", Msg: fmt.Sprintf("HTTP %d", status)}
	}
	r, err := decode[webResponse]("login", data)
	if err != nil {
		return err
	}
	switch {
	case strings.EqualFold(string(r.Status), "success"):
		if r.Token == "" {
			return &Error{Op: "login", Msg: "success par token nahi mila", Kind: ErrAuth}
		}
		c.mu.Lock()
		c.token = string(r.Token)
		c.mu.Unlock()
		return nil
	case strings.EqualFold(string(r.Status), "passwordExpired"):
		return &Error{Op: "login", Msg: "password expire ho gaya, NSE portal par badlo", Kind: ErrAuth}
	}
	return &Error{Op: "login", Msg: "login fail: " + reasonText(string(r.Reason), "kaaran nahi bataya"), Kind: ErrAuth}
}

func errClosed(op string) error { return &Error{Op: op, Msg: "client band ho chuka (Close)"} }

func (c *Client) webURL(path string) string { return c.baseURL + "/" + apiVersion + "/" + path }

// ensureToken: token ho to wahi, warna ek login (kai goroutine ek saath aayein to bhi ek hi).
func (c *Client) ensureToken(ctx context.Context, op string) (string, error) {
	c.mu.Lock()
	tok, closed := c.token, c.closed
	c.mu.Unlock()
	if closed {
		return "", errClosed(op)
	}
	if tok != "" {
		return tok, nil
	}
	c.authMu.Lock()
	defer c.authMu.Unlock()
	c.mu.Lock()
	tok = c.token
	c.mu.Unlock()
	if tok != "" {
		return tok, nil // beech me kisi aur ne login kar diya
	}
	if err := c.loginLocked(ctx); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token, nil
}

// dropToken: sirf tab hatao jab abhi bhi wahi token ho, taaki ek saath aaye kai 401 ek hi
// re-login karein.
// emptyOK: HTTP 200 par khaali body = NSE ne session gira diya (koi JSON nahi aata).
func emptyOK(status int, data []byte) bool {
	return status == http.StatusOK && len(bytes.TrimSpace(data)) == 0
}

func (c *Client) dropToken(tok string) {
	c.mu.Lock()
	if c.token == tok {
		c.token = ""
	}
	c.mu.Unlock()
}

// web: Access-Token ke saath GET. 401 par ek re-login aur wahi call ek baar dobara.
func (c *Client) web(ctx context.Context, op, path string) (*webResponse, error) {
	data, err := c.webCall(ctx, op, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	return decode[webResponse](op, data)
}

// webCall: Access-Token ke saath koi bhi idempotent call (GET, ya fetch jaisa POST). 401 par ek
// re-login aur wahi call ek baar dobara. transactions/add isse KABHI nahi (AddTransaction dekho).
func (c *Client) webCall(ctx context.Context, op, method, path string, body any) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		tok, err := c.ensureToken(ctx, op)
		if err != nil {
			return nil, err
		}
		if err := c.limit(ctx, op); err != nil {
			return nil, err
		}
		h := http.Header{}
		h.Set("Access-Token", tok)
		status, data, err := c.do(ctx, method, c.webURL(path), op, h, body)
		if err != nil {
			return nil, err
		}
		// NSE gira hua session 401 se bhi batata hai aur khaali 200 se bhi.
		if empty := emptyOK(status, data); status == http.StatusUnauthorized || empty {
			c.dropToken(tok)
			if attempt == 0 {
				continue
			}
			if empty {
				return nil, (&Error{Op: op, Msg: "khaali jawab (naye login ke baad bhi)"}).withBody(status, data)
			}
			return nil, (&Error{Op: op, Msg: "HTTP 401 (naye login ke baad bhi)"}).withBody(status, data)
		}
		if status >= 300 {
			return nil, (&Error{Op: op, Msg: fmt.Sprintf("HTTP %d", status)}).withBody(status, data)
		}
		return data, nil
	}
}

// Heartbeat: session zinda rakhta hai (token na ho to login karta hai).
func (c *Client) Heartbeat(ctx context.Context) error {
	r, err := c.web(ctx, "heartbeat", "heartbeat")
	if err != nil {
		return err
	}
	if !strings.EqualFold(string(r.Status), "success") {
		return &Error{Op: "heartbeat", Msg: "fail: " + reasonText(string(r.Reason), "kaaran nahi bataya")}
	}
	return nil
}

// IPOMaster: NSE eIPO par set saare issues (EQUITY, DEBT, RIGHTS, REITS, INVIT ...).
func (c *Client) IPOMaster(ctx context.Context) ([]IPOMaster, error) {
	r, err := c.web(ctx, "ipomaster", "ipomaster")
	if err != nil {
		return nil, err
	}
	return rows[IPOMaster]("ipomaster", r.Status, r.Reason, r.Data)
}

// Holiday: holidaymaster ki ek chhutti. Segments = segmentEligibility (IPO = Equity, SME, FPO).
type Holiday struct {
	Date     Text   `json:"date"`
	Desc     Text   `json:"desc"`
	Segments []Text `json:"segmentEligibility"`
}

// HolidaySegmentIPO: equity/SME/FPO IPO wali chhutti.
const HolidaySegmentIPO = "IPO"

// AppliesToIPO: is chhutti me IPO segment band hai.
func (h Holiday) AppliesToIPO() bool {
	for _, s := range h.Segments {
		if strings.EqualFold(strings.TrimSpace(string(s)), HolidaySegmentIPO) {
			return true
		}
	}
	return false
}

// Holidays: GET holidaymaster/{from}/{to} (dd-MM-yyyy, IST). "No Records Found" = khaali list.
func (c *Client) Holidays(ctx context.Context, from, to time.Time) ([]Holiday, error) {
	path := "holidaymaster/" + from.In(IST).Format(DateLayout) + "/" + to.In(IST).Format(DateLayout)
	r, err := c.web(ctx, "holidaymaster", path)
	if err != nil {
		return nil, err
	}
	return rows[Holiday]("holidaymaster", r.Status, r.Reason, r.Data)
}

// StartHeartbeat: background me har interval par heartbeat (0 = 20 min). Sirf tab jab token ho:
// heartbeat ke liye naya login nahi. ctx ya lautaya gaya stop() band karta hai; Close bhi.
func (c *Client) StartHeartbeat(ctx context.Context, interval time.Duration) (stop func()) {
	if interval <= 0 {
		interval = DefaultHeartbeatInterval
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if c.clock.Sleep(ctx, interval) != nil {
				return
			}
			c.mu.Lock()
			hasToken := c.token != ""
			c.mu.Unlock()
			if !hasToken {
				continue
			}
			// Chalti call stop se cancel nahi hoti: stop() iske poora hone tak rukta hai, taaki stop
			// (aur Close ka logout) ke baad koi heartbeat NSE tak na pahunche.
			hctx, hcancel := context.WithTimeout(context.WithoutCancel(ctx), heartbeatCallTimeout)
			err := c.Heartbeat(hctx)
			hcancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				// hamari errors me secret nahi hota
				c.log.WarnContext(ctx, "eipo heartbeat fail", "error", err.Error())
				if errors.Is(err, ErrAuth) {
					return
				}
			}
		}
	}()
	var once sync.Once
	stop = func() { once.Do(func() { cancel(); <-done }) }
	c.mu.Lock()
	c.heartbeats = append(c.heartbeats, stop)
	c.mu.Unlock()
	return stop
}

// Close: heartbeat band, phir logout (token ho to). Logout fail ho to ignore: session waise bhi
// 1 ghante me khatam. Dobara bulana surakshit.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	stops := c.heartbeats
	c.heartbeats = nil
	c.mu.Unlock()
	for _, stop := range stops {
		stop()
	}

	c.mu.Lock()
	tok := c.token
	c.token = ""
	c.mu.Unlock()
	if tok != "" {
		ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
		defer cancel()
		h := http.Header{}
		h.Set("Access-Token", tok)
		_, _, _ = c.do(ctx, http.MethodGet, c.webURL("logout"), "logout", h, nil)
	}
	return nil
}

// --- Query server: subscription ---------------------------------------------------

type queryResponse struct {
	Symbol Text            `json:"symbol"`
	Status Text            `json:"status"`
	Reason Text            `json:"reason"`
	Demand json.RawMessage `json:"demand"`
}

// Segment: URL path ka ek hissa, poora percent-encoded ("&", "/", space sab).
// url.PathEscape "&" ko encode nahi karta, isliye ye.
func Segment(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// queryRaw: ek query server call (GET, symbol sirf path me); HTTP status, headers aur body.
// 401/403 = ErrAuth (dobara try nahi).
func (c *Client) queryRaw(ctx context.Context, kind, symbol string) (int, http.Header, []byte, error) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return 0, nil, nil, errClosed(kind)
	}
	if strings.TrimSpace(symbol) == "" {
		return 0, nil, nil, &Error{Op: kind, Msg: "symbol khaali hai"}
	}
	raw := c.creds.Member + "^" + c.creds.LoginID + ":" + c.creds.Password.Reveal()
	h := http.Header{}
	h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(raw)))
	u := c.baseURL + "/mktdata/" + apiVersion + "/" + kind + "/" + Segment(symbol)
	status, respHeader, data, err := c.doResp(ctx, http.MethodGet, u, kind, h, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		// Basic auth: re-login ka matlab nahi, dobara try nahi
		return status, respHeader, data, &Error{Op: kind, Msg: fmt.Sprintf("HTTP %d (query server credentials / IP whitelist jaancho)", status), Kind: ErrAuth}
	}
	return status, respHeader, data, nil
}

func (c *Client) query(ctx context.Context, kind, symbol string) (*queryResponse, error) {
	status, _, data, err := c.queryRaw(ctx, kind, symbol)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, &Error{Op: kind, Msg: fmt.Sprintf("HTTP %d", status)}
	}
	return decode[queryResponse](kind, data)
}

// QuerySample: jaanch ke liye query server ka jawab: method, HTTP status, Content-Type, body ki
// lambai, status, reason, kul rows, pehli 2 rows, aur JSON na ho to body ka shuruaati hissa
// (credentials/token chhupaye hue). Request headers kabhi nahi.
type QuerySample struct {
	Kind        string            `json:"kind"`
	Symbol      string            `json:"symbol"`
	Method      string            `json:"method"`
	HTTPStatus  int               `json:"http_status"`
	ContentType string            `json:"content_type"`
	BodyBytes   int               `json:"body_bytes"`
	JSON        bool              `json:"body_is_json"`
	BodyPreview string            `json:"body_preview,omitempty"`
	Status      string            `json:"status,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	Rows        int               `json:"rows"`
	FirstRows   []json.RawMessage `json:"first_rows"`
	BodyKeys    []string          `json:"body_keys,omitempty"`
}

// PreviewLimit: non-JSON body ke kitne characters sample me.
const PreviewLimit = 300

// SampleQuery: kind = "catwise" ya "demand". Ek hi GET call, dobara try nahi. NSE ka "error"
// status error nahi, sample me aata hai; sirf network / auth error lautata hai (401/403 par bhi
// sample milta hai).
func (c *Client) SampleQuery(ctx context.Context, kind, symbol string) (*QuerySample, error) {
	if kind != "catwise" && kind != "demand" {
		return nil, &Error{Op: kind, Msg: "kind catwise ya demand"}
	}
	s := &QuerySample{Kind: kind, Symbol: symbol, Method: http.MethodGet, FirstRows: []json.RawMessage{}}
	status, respHeader, data, err := c.queryRaw(ctx, kind, symbol)
	s.HTTPStatus = status
	s.BodyBytes = len(data)
	if respHeader != nil {
		s.ContentType = c.redact(respHeader.Get("Content-Type"))
	}
	var body map[string]json.RawMessage
	if len(data) == 0 || json.Unmarshal(data, &body) != nil {
		s.BodyPreview = c.preview(data)
		return s, err
	}
	s.JSON = true
	for k := range body {
		s.BodyKeys = append(s.BodyKeys, k)
	}
	sort.Strings(s.BodyKeys)
	var r queryResponse
	_ = json.Unmarshal(data, &r)
	s.Status, s.Reason = c.redact(string(r.Status)), c.redact(string(r.Reason))
	var list []json.RawMessage
	if json.Unmarshal(r.Demand, &list) == nil {
		s.Rows = len(list)
		s.FirstRows = append(s.FirstRows, list[:min(2, len(list))]...)
	}
	return s, err
}

// longToken: lambi base64/hex jaisi string (token, Basic auth) chhupane ke liye.
var longToken = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)

// redact: credentials, token aur lambi token-jaisi strings ko **** karta hai.
func (c *Client) redact(s string) string {
	c.mu.Lock()
	tok := c.token
	c.mu.Unlock()
	pass := c.creds.Password.Reveal()
	basic := base64.StdEncoding.EncodeToString([]byte(c.creds.Member + "^" + c.creds.LoginID + ":" + pass))
	for _, secret := range []string{basic, tok, pass, c.creds.LoginID} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "****")
		}
	}
	return longToken.ReplaceAllString(s, "****")
}

// preview: body ke pehle PreviewLimit characters, control characters ki jagah space, phir redact.
func (c *Client) preview(data []byte) string {
	r := []rune(strings.ToValidUTF8(string(data), "?"))
	if len(r) > PreviewLimit {
		r = r[:PreviewLimit]
	}
	for i, ch := range r {
		if ch < 0x20 || ch == 0x7f {
			r[i] = ' '
		}
	}
	return c.redact(string(r))
}

// Demand: har price point par bids (absolute aur cumulative).
func (c *Client) Demand(ctx context.Context, symbol string) ([]Demand, error) {
	r, err := c.query(ctx, "demand", symbol)
	if err != nil {
		return nil, err
	}
	return rows[Demand]("demand", r.Status, r.Reason, r.Demand)
}

// Catwise: category / sub-category wise kul demand.
func (c *Client) Catwise(ctx context.Context, symbol string) ([]Catwise, error) {
	r, err := c.query(ctx, "catwise", symbol)
	if err != nil {
		return nil, err
	}
	return rows[Catwise]("catwise", r.Status, r.Reason, r.Demand)
}
