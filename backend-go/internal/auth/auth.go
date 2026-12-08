// Package auth verifies Supabase Auth access tokens (Google Sign-In only) sent as
// "Authorization: Bearer" and puts the user in the request context. Only asymmetric JWT signing
// keys (RS256, ES256) from the project JWKS; HS256 (legacy shared secret) is refused. Tokens and
// full email addresses are never logged.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/golang-jwt/jwt/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
)

// Leeway: ghadi ke chhote antar ke liye exp/iat par chhoot.
const Leeway = 60 * time.Second

// Supabase access token ka aud.
const SupabaseAudience = "authenticated"

// Algorithms: sirf asymmetric. Key ki kism bhi milni chahiye (RS256 = RSA, ES256 = P-256).
var Algorithms = []string{"RS256", "ES256"}

// User is the verified caller.
type User struct {
	ID    string // token ka sub (Supabase user id)
	Email string // "email" claim, lowercase + trim; hamesha verified (warna Verify 403)
}

// DefaultProviders: ALLOWED_AUTH_PROVIDERS ka default.
var DefaultProviders = []string{"google"}

// Config for a Verifier. HTTPClient nil = default; Now nil = time.Now (tests).
// Providers: app_metadata.provider/providers me inme se ek zaroori; nil = DefaultProviders.
type Config struct {
	JWKSURL    string
	Issuer     string
	Audience   string
	Providers  []string
	HTTPClient *http.Client
	Now        func() time.Time
}

// Verifier checks tokens. Safe for concurrent use. Keys are fetched lazily on first use.
type Verifier struct {
	keys      *keySet
	parser    *jwt.Parser
	now       func() time.Time
	providers map[string]bool
}

// NewVerifier builds a verifier. It does no network call.
func NewVerifier(cfg Config) (*Verifier, error) {
	if cfg.JWKSURL == "" || cfg.Issuer == "" || cfg.Audience == "" {
		return nil, errors.New("auth: JWKS URL, issuer and audience are required")
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	ps := cfg.Providers
	if len(ps) == 0 {
		ps = DefaultProviders
	}
	providers := map[string]bool{}
	for _, p := range ps {
		providers[strings.ToLower(strings.TrimSpace(p))] = true
	}
	return &Verifier{
		providers: providers,
		keys:      newKeySet(cfg.JWKSURL, cfg.HTTPClient, now),
		parser: jwt.NewParser(
			jwt.WithValidMethods(Algorithms), // HS256/none mana
			jwt.WithIssuer(cfg.Issuer),
			jwt.WithAudience(cfg.Audience),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithLeeway(Leeway),
			jwt.WithTimeFunc(now),
		),
		now: now,
	}, nil
}

// ErrInvalidToken: koi bhi token galti (401). Wajah client ko nahi batate.
var ErrInvalidToken = errors.New("invalid token")

// ErrForbidden: token sahi hai, par is login ki ijazat nahi (403): provider allowed nahi,
// email nahi / galat, ya email_verified true nahi.
var ErrForbidden = errors.New("sign-in not allowed")

// Verify parses and checks a raw Supabase access token: RS256/ES256 with a JWKS key (kid), iss,
// aud, exp, iat (zaroori, bhavishya me nahi), sub (khaali nahi), role authenticated, anonymous
// user nahi (ye sab ErrInvalidToken). Phir login ke niyam (ErrForbidden): app_metadata.provider
// ya providers[] me allowed provider; top-level email_verified === true (Custom Access Token hook,
// migration 20261211000000; user_metadata par bharosa nahi, user use badal sakta hai); email
// claim sahi.
func (v *Verifier) Verify(ctx context.Context, raw string) (User, error) {
	claims := jwt.MapClaims{}
	tok, err := v.parser.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errNoKey
		}
		return v.keys.key(ctx, kid)
	})
	if err != nil || !tok.Valid {
		return User{}, ErrInvalidToken
	}
	if _, ok := claims["iat"]; !ok { // WithIssuedAt sirf maujood iat jaanchta hai
		return User{}, ErrInvalidToken
	}
	if role, ok := claims["role"].(string); ok && role != "authenticated" {
		return User{}, ErrInvalidToken
	}
	if anon, _ := claims["is_anonymous"].(bool); anon { // "anonymous sign-in" (bina login)
		return User{}, ErrInvalidToken
	}
	sub, _ := claims.GetSubject()
	if strings.TrimSpace(sub) == "" || len(sub) > 128 {
		return User{}, ErrInvalidToken
	}
	if !v.providerAllowed(claims["app_metadata"]) {
		return User{}, ErrForbidden
	}
	if verified, _ := claims["email_verified"].(bool); !verified {
		return User{}, ErrForbidden
	}
	rawEmail, _ := claims["email"].(string)
	email, ok := config.NormaliseEmail(rawEmail)
	if !ok {
		return User{}, ErrForbidden
	}
	return User{ID: sub, Email: email}, nil
}

// providerAllowed: app_metadata.provider (pehla provider) ya app_metadata.providers[] (saare
// linked) me koi allowed provider. app_metadata sirf server badal sakta hai.
func (v *Verifier) providerAllowed(meta any) bool {
	m, _ := meta.(map[string]any)
	if p, ok := m["provider"].(string); ok && v.providers[strings.ToLower(p)] {
		return true
	}
	list, _ := m["providers"].([]any)
	for _, x := range list {
		if p, ok := x.(string); ok && v.providers[strings.ToLower(p)] {
			return true
		}
	}
	return false
}

// MaskEmail: "asha@gmail.com" -> "a***@gmail.com". Galat ho to "***".
func MaskEmail(e string) string {
	local, domain, ok := strings.Cut(e, "@")
	if !ok || local == "" || domain == "" {
		return "***"
	}
	r := []rune(local)
	return string(r[0]) + "***@" + domain
}

type ctxKey struct{}

// WithUser puts u in ctx (middleware and tests).
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// FromContext returns the verified user, if any.
func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// SecurityScheme is the OpenAPI name of the bearer scheme.
const SecurityScheme = "bearer"

// Protect makes every operation registered on g require a valid Bearer token. verifier is read
// per request; nil = auth not configured (503 auth_not_configured).
// DevLogin: AUTH_DEV_TOKEN (sirf APP_ENV=development; config baaki jagah mana karta hai). Is token
// se User milta hai, JWKS ke bina.
type DevLogin struct {
	Token string
	User  User
}

func (DevLogin) String() string { return "****" }

// Protect: g par Bearer token zaroori. dev nil = dev login band.
func Protect(api huma.API, g *huma.Group, verifier func() *Verifier, dev *DevLogin) {
	oa := api.OpenAPI()
	if oa.Components.SecuritySchemes == nil {
		oa.Components.SecuritySchemes = map[string]*huma.SecurityScheme{}
	}
	oa.Components.SecuritySchemes[SecurityScheme] = &huma.SecurityScheme{
		Type: "http", Scheme: "bearer", BearerFormat: "JWT",
		Description: "Supabase Auth access token (session.accessToken) from Google Sign-In.",
	}
	g.UseModifier(func(o *huma.Operation, next func(*huma.Operation)) {
		o.Security = []map[string][]string{{SecurityScheme: {}}}
		o.Errors = append(o.Errors, http.StatusUnauthorized, http.StatusForbidden)
		next(o)
	})
	g.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		if dev != nil && dev.Token != "" {
			if raw, ok := bearer(ctx.Header("Authorization")); ok &&
				subtle.ConstantTimeCompare([]byte(raw), []byte(dev.Token)) == 1 {
				next(huma.WithContext(ctx, WithUser(ctx.Context(), dev.User)))
				return
			}
		}
		v := verifier()
		if v == nil {
			writeErr(ctx, apierr.New(http.StatusServiceUnavailable, "auth_not_configured", "Sign-in is not configured.", nil))
			return
		}
		raw, ok := bearer(ctx.Header("Authorization"))
		if !ok {
			writeErr(ctx, unauthorized())
			return
		}
		u, err := v.Verify(ctx.Context(), raw)
		if errors.Is(err, ErrForbidden) {
			writeErr(ctx, forbidden())
			return
		}
		if err != nil {
			writeErr(ctx, unauthorized())
			return
		}
		next(huma.WithContext(ctx, WithUser(ctx.Context(), u)))
	})
}

// forbidden: sahi token, par login ki ijazat nahi. Message me email/provider nahi.
func forbidden() *apierr.Error {
	return apierr.New(http.StatusForbidden, "sign_in_not_allowed",
		"Only Google Sign-In with a verified email is allowed.", nil)
}

func unauthorized() *apierr.Error {
	return apierr.New(http.StatusUnauthorized, "unauthorized", "A valid sign-in token is required.", nil)
}

func bearer(h string) (string, bool) {
	scheme, tok, ok := strings.Cut(strings.TrimSpace(h), " ")
	tok = strings.TrimSpace(tok)
	if !ok || !strings.EqualFold(scheme, "Bearer") || tok == "" || len(tok) > 8192 {
		return "", false
	}
	return tok, true
}

// writeErr: apierr envelope seedhe likhta hai (huma.WriteErr 5xx ko generic 500 bana deta).
func writeErr(ctx huma.Context, e *apierr.Error) {
	if e.GetStatus() == http.StatusUnauthorized {
		ctx.SetHeader("WWW-Authenticate", `Bearer`)
	}
	body, _ := json.Marshal(e.WithRequestID(logging.RequestID(ctx.Context())))
	ctx.SetHeader("Content-Type", "application/json")
	ctx.SetStatus(e.GetStatus())
	_, _ = ctx.BodyWriter().Write(body)
}
