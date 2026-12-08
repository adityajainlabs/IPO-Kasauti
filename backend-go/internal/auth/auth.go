// Package auth verifies Supabase Auth access tokens (phone OTP login) sent as
// "Authorization: Bearer" and puts the user in the request context. Only asymmetric JWT signing
// keys (RS256, ES256) from the project JWKS; HS256 (legacy shared secret) is refused. Tokens are
// never logged.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/golang-jwt/jwt/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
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
	Phone string // "phone" claim, E.164 me (+919876543210); "" agar nahi ya galat
}

// Config for a Verifier. HTTPClient nil = default; Now nil = time.Now (tests).
type Config struct {
	JWKSURL    string
	Issuer     string
	Audience   string
	HTTPClient *http.Client
	Now        func() time.Time
}

// Verifier checks tokens. Safe for concurrent use. Keys are fetched lazily on first use.
type Verifier struct {
	keys   *keySet
	parser *jwt.Parser
	now    func() time.Time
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
	return &Verifier{
		keys: newKeySet(cfg.JWKSURL, cfg.HTTPClient, now),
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

// ErrInvalidToken: koi bhi token galti. Wajah client ko nahi batate.
var ErrInvalidToken = errors.New("invalid token")

// Verify parses and checks a raw Supabase access token: RS256/ES256 with a JWKS key (kid), iss,
// aud, exp, iat (zaroori, bhavishya me nahi), sub (khaali nahi), role authenticated, anonymous
// user nahi.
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
	if anon, _ := claims["is_anonymous"].(bool); anon { // bina phone ka "anonymous sign-in"
		return User{}, ErrInvalidToken
	}
	sub, _ := claims.GetSubject()
	if strings.TrimSpace(sub) == "" || len(sub) > 128 {
		return User{}, ErrInvalidToken
	}
	phone, _ := claims["phone"].(string) // Supabase aksar bina "+" ke: 919876543210
	phone, _ = ParsePhone(phone)
	return User{ID: sub, Phone: phone}, nil
}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// ParsePhone: E.164 me badalta hai. "+919876543210" aur "919876543210" (Supabase) dono
// "+919876543210". Country code zaroori: 10 ank wala "9876543210" galat. Token claim aur
// APPLY_ALLOWED_PHONES dono isi se, taaki dono ek jaise milein.
func ParsePhone(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "+") {
		if len(s) == 10 {
			return "", false
		}
		s = "+" + s
	}
	if !e164.MatchString(s) {
		return "", false
	}
	return s, true
}

// MaskPhone: "+919876543210" -> "+91******3210".
func MaskPhone(p string) string {
	if len(p) < 8 {
		return "****"
	}
	return p[:3] + strings.Repeat("*", len(p)-7) + p[len(p)-4:]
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
		Description: "Supabase Auth access token (session.accessToken).",
	}
	g.UseModifier(func(o *huma.Operation, next func(*huma.Operation)) {
		o.Security = []map[string][]string{{SecurityScheme: {}}}
		o.Errors = append(o.Errors, http.StatusUnauthorized)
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
		if err != nil {
			writeErr(ctx, unauthorized())
			return
		}
		next(huma.WithContext(ctx, WithUser(ctx.Context(), u)))
	})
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
