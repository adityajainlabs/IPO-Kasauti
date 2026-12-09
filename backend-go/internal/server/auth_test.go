package server

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
)

// authApp: app with a verifier backed by a fake JWKS server; returns a token signer.
func authApp(t *testing.T) (testApp, func(claims jwt.MapClaims) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	a := newApp(t, nil)
	v, err := auth.NewVerifier(auth.Config{JWKSURL: jwks.URL, Issuer: "https://ref.supabase.co/auth/v1",
		Audience: "authenticated", HTTPClient: jwks.Client()})
	if err != nil {
		t.Fatal(err)
	}
	a.Auth = v
	sign := func(c jwt.MapClaims) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
		tok.Header["kid"] = "k1"
		s, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	return a, sign
}

func claims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{"iss": "https://ref.supabase.co/auth/v1", "aud": "authenticated", "sub": "uid-1",
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "role": "authenticated",
		"email": "asha@gmail.com", "email_verified": true,
		"app_metadata": map[string]any{"provider": "google", "providers": []any{"google"}}}
}

func TestMeWithValidToken(t *testing.T) {
	a, sign := authApp(t)
	rec := a.do(t, http.MethodGet, "/api/v1/me", map[string]string{"Authorization": "Bearer " + sign(claims())})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	jsonEqual(t, rec.Body.Bytes(), `{"data":{"user_id":"uid-1","email_masked":"a***@gmail.com","can_apply":false,"is_admin":false}}`)
	if rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(rec.Header())
	}
	if strings.Contains(a.logs.String(), "asha@gmail.com") {
		t.Fatal("full email in logs")
	}
	a.CanApply = func(u auth.User) bool { return u.Email == "asha@gmail.com" }
	rec = a.do(t, http.MethodGet, "/api/v1/me", map[string]string{"Authorization": "Bearer " + sign(claims())})
	if !strings.Contains(rec.Body.String(), `"can_apply":true`) {
		t.Fatal(rec.Body.String())
	}
}

func TestMeRejectsMissingAndBadTokens(t *testing.T) {
	a, sign := authApp(t)
	expired := claims()
	expired["exp"] = time.Now().Add(-time.Hour).Unix()
	tok := sign(claims())
	for name, h := range map[string]string{
		"missing": "", "basic": "Basic abc", "garbage": "Bearer abc.def.ghi",
		"expired": "Bearer " + sign(expired), "tampered": "Bearer " + tok[:len(tok)-4] + "AAAA",
	} {
		hdr := map[string]string{}
		if h != "" {
			hdr["Authorization"] = h
		}
		rec := a.do(t, http.MethodGet, "/api/v1/me", hdr)
		if rec.Code != 401 || decodeError(t, rec).Error.Code != "unauthorized" || rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if strings.Contains(a.logs.String(), "eyJ") {
			t.Fatalf("%s: token in logs", name)
		}
	}
}

func TestMeWithoutAuthConfigIs503(t *testing.T) {
	a := newApp(t, nil)
	rec := a.get(t, "/api/v1/me")
	if rec.Code != 503 || decodeError(t, rec).Error.Code != "auth_not_configured" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestPublicRoutesNeedNoToken(t *testing.T) {
	a, _ := authApp(t)
	// DB nahi: 503 database_not_configured, 401 nahi.
	rec := a.get(t, "/api/v1/ipos")
	if rec.Code != 503 || decodeError(t, rec).Error.Code != "database_not_configured" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := a.get(t, "/health"); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
}

func TestOpenAPIMarksMeAsBearer(t *testing.T) {
	a, _ := authApp(t)
	rec := a.get(t, "/openapi.json")
	var doc struct {
		Paths map[string]map[string]struct {
			Security []map[string][]string `json:"security"`
		} `json:"paths"`
		Components struct {
			SecuritySchemes map[string]map[string]any `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Paths["/api/v1/me"]["get"].Security) != 1 || doc.Components.SecuritySchemes["bearer"]["scheme"] != "bearer" {
		t.Fatal("me not marked as bearer")
	}
	if len(doc.Paths["/api/v1/ipos"]["get"].Security) != 0 {
		t.Fatal("ipos must stay public")
	}
}

// Sahi token, par Google/verified email nahi: 403 sign_in_not_allowed (401 nahi).
func TestMeForbiddenForNonGoogleOrUnverified(t *testing.T) {
	a, sign := authApp(t)
	for name, mut := range map[string]func(jwt.MapClaims){
		"email provider": func(c jwt.MapClaims) {
			c["app_metadata"] = map[string]any{"provider": "email", "providers": []any{"email"}}
		},
		"phone provider": func(c jwt.MapClaims) {
			c["app_metadata"] = map[string]any{"provider": "phone", "providers": []any{"phone"}}
		},
		"email_verified false": func(c jwt.MapClaims) { c["email_verified"] = false },
		"no email_verified":    func(c jwt.MapClaims) { delete(c, "email_verified") },
	} {
		c := claims()
		mut(c)
		rec := a.do(t, http.MethodGet, "/api/v1/me", map[string]string{"Authorization": "Bearer " + sign(c)})
		if rec.Code != 403 || decodeError(t, rec).Error.Code != "sign_in_not_allowed" {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "asha") || strings.Contains(a.logs.String(), "asha@gmail.com") {
			t.Fatalf("%s: email leaked", name)
		}
	}
}

func TestSMSHookRouteGone(t *testing.T) {
	a := newApp(t, nil)
	if rec := a.do(t, http.MethodPost, "/hooks/supabase/send-sms", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
}
