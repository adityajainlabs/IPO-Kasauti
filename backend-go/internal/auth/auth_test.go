package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer   = "https://abcdefghijklmnopqrst.supabase.co/auth/v1"
	testAudience = "authenticated"
)

var (
	keyOnce sync.Once
	rsaKey  *rsa.PrivateKey
	rsaKey2 *rsa.PrivateKey
)

func keys(t *testing.T) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	keyOnce.Do(func() {
		rsaKey, _ = rsa.GenerateKey(rand.Reader, 2048)
		rsaKey2, _ = rsa.GenerateKey(rand.Reader, 2048)
	})
	return rsaKey, rsaKey2
}

// fakeJWKS: nakli Supabase JWKS. keys map kid -> public key; hits gine jaate hain.
type fakeJWKS struct {
	mu           sync.Mutex
	keys         map[string]*rsa.PublicKey
	ec           map[string]*ecdsa.PublicKey
	cacheControl string
	status       int
	hits         atomic.Int32
	srv          *httptest.Server
}

func newFakeJWKS(t *testing.T, keys map[string]*rsa.PublicKey) *fakeJWKS {
	f := &fakeJWKS{keys: keys, cacheControl: "public, max-age=3600", status: 200}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.hits.Add(1)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.status != 200 {
			w.WriteHeader(f.status)
			return
		}
		var out struct {
			Keys []map[string]string `json:"keys"`
		}
		for kid, pk := range f.keys {
			out.Keys = append(out.Keys, map[string]string{
				"kty": "RSA", "alg": "RS256", "use": "sig", "kid": kid,
				"n": base64.RawURLEncoding.EncodeToString(pk.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pk.E)).Bytes()),
			})
		}
		for kid, pk := range f.ec {
			b, _ := pk.Bytes() // 0x04 || X || Y
			out.Keys = append(out.Keys, map[string]string{
				"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": kid,
				"x": base64.RawURLEncoding.EncodeToString(b[1:33]),
				"y": base64.RawURLEncoding.EncodeToString(b[33:]),
			})
		}
		w.Header().Set("Cache-Control", f.cacheControl)
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeJWKS) set(fn func(f *fakeJWKS)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

var base = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func newVerifier(t *testing.T, f *fakeJWKS, c *clock) *Verifier {
	t.Helper()
	v, err := NewVerifier(Config{JWKSURL: f.srv.URL, Issuer: testIssuer, Audience: testAudience,
		HTTPClient: f.srv.Client(), Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func goodClaims(now time.Time) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": testIssuer, "aud": testAudience, "sub": "uid-123",
		"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(59 * time.Minute).Unix(),
		"role": "authenticated", "is_anonymous": false,
		// Google Sign-In: email_verified top-level (Custom Access Token hook se).
		"email": "Asha.Rao@Gmail.com ", "email_verified": true,
		"app_metadata": map[string]any{"provider": "google", "providers": []any{"google"}},
	}
}

func sign(t *testing.T, key *rsa.PrivateKey, kid string, c jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	if kid != "" {
		tok.Header["kid"] = kid
	}
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyValidSupabaseToken(t *testing.T) {
	k1, _ := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	c := &clock{base}
	v := newVerifier(t, f, c)
	u, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t)))
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != "uid-123" || u.Email != "asha.rao@gmail.com" {
		t.Fatalf("user %+v", u)
	}
	// Doosri baar: cache se, JWKS dobara nahi.
	if _, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t))); err != nil {
		t.Fatal(err)
	}
	if f.hits.Load() != 1 {
		t.Fatalf("jwks hits %d, want 1", f.hits.Load())
	}
}

func TestVerifyRejects(t *testing.T) {
	k1, k2 := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	c := &clock{base}
	now := c.t
	with := func(mut func(jwt.MapClaims)) jwt.MapClaims {
		cl := goodClaims(now)
		mut(cl)
		return cl
	}
	hs, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, goodClaims(now)).SignedString([]byte("secret"))
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	esTok := jwt.NewWithClaims(jwt.SigningMethodES256, goodClaims(now))
	esTok.Header["kid"] = "k1"
	es, _ := esTok.SignedString(ecKey)
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, goodClaims(now)).SignedString(jwt.UnsafeAllowNoneSignatureType)

	cases := map[string]string{
		"expired":             sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["exp"] = now.Add(-2 * time.Minute).Unix() })),
		"no exp":              sign(t, k1, "k1", with(func(c jwt.MapClaims) { delete(c, "exp") })),
		"iat future":          sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["iat"] = now.Add(5 * time.Minute).Unix() })),
		"no iat":              sign(t, k1, "k1", with(func(c jwt.MapClaims) { delete(c, "iat") })),
		"anonymous user":      sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["is_anonymous"] = true })),
		"role anon":           sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["role"] = "anon" })),
		"aud anon":            sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["aud"] = "anon" })),
		"wrong issuer":        sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["iss"] = "https://zzzz.supabase.co/auth/v1" })),
		"wrong audience":      sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["aud"] = "other" })),
		"empty sub":           sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["sub"] = "" })),
		"blank sub":           sign(t, k1, "k1", with(func(c jwt.MapClaims) { c["sub"] = "   " })),
		"no kid":              sign(t, k1, "", goodClaims(now)),
		"unknown kid":         sign(t, k1, "nope", goodClaims(now)),
		"wrong key, same kid": sign(t, k2, "k1", goodClaims(now)),
		"HS256":               hs,
		"ES256 on an RSA kid": es,
		"none":                none,
		"malformed":           "not.a.jwt",
	}
	v := newVerifier(t, f, c)
	for name, tok := range cases {
		if _, err := v.Verify(context.Background(), tok); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestClockSkewLeeway(t *testing.T) {
	k1, _ := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	c := &clock{base}
	v := newVerifier(t, f, c)
	cl := goodClaims(c.t)
	cl["exp"] = c.t.Add(-30 * time.Second).Unix() // 60s ke andar
	cl["iat"] = c.t.Add(30 * time.Second).Unix()
	if _, err := v.Verify(context.Background(), sign(t, k1, "k1", cl)); err != nil {
		t.Fatalf("within leeway: %v", err)
	}
}

// Login ke niyam: sahi token par bhi 403 (ErrForbidden), 401 (ErrInvalidToken) nahi.
func TestGoogleOnlyVerifiedEmail(t *testing.T) {
	k1, _ := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	c := &clock{base}
	v := newVerifier(t, f, c)
	with := func(mut func(jwt.MapClaims)) string {
		cl := goodClaims(c.t)
		mut(cl)
		return sign(t, k1, "k1", cl)
	}
	meta := func(provider string, providers ...any) map[string]any {
		m := map[string]any{"providers": providers}
		if provider != "" {
			m["provider"] = provider
		}
		return m
	}
	ok := map[string]string{
		"google":                  with(func(jwt.MapClaims) {}),
		"email first, google too": with(func(c jwt.MapClaims) { c["app_metadata"] = meta("email", "email", "google") }),
		"only providers list":     with(func(c jwt.MapClaims) { c["app_metadata"] = meta("", "google") }),
		"provider case":           with(func(c jwt.MapClaims) { c["app_metadata"] = meta("Google") }),
	}
	for name, tok := range ok {
		if u, err := v.Verify(context.Background(), tok); err != nil || u.Email != "asha.rao@gmail.com" {
			t.Errorf("%s: %+v %v", name, u, err)
		}
	}
	forbidden := map[string]string{
		"email provider":      with(func(c jwt.MapClaims) { c["app_metadata"] = meta("email", "email") }),
		"phone provider":      with(func(c jwt.MapClaims) { c["app_metadata"] = meta("phone", "phone") }),
		"no app_metadata":     with(func(c jwt.MapClaims) { delete(c, "app_metadata") }),
		"app_metadata string": with(func(c jwt.MapClaims) { c["app_metadata"] = "google" }),
		"google only in user_metadata": with(func(c jwt.MapClaims) {
			c["app_metadata"] = meta("email", "email")
			c["user_metadata"] = map[string]any{"provider": "google"}
		}),
		"email_verified false":  with(func(c jwt.MapClaims) { c["email_verified"] = false }),
		"email_verified string": with(func(c jwt.MapClaims) { c["email_verified"] = "true" }),
		"no email_verified":     with(func(c jwt.MapClaims) { delete(c, "email_verified") }),
		"verified only in user_metadata": with(func(c jwt.MapClaims) {
			delete(c, "email_verified")
			c["user_metadata"] = map[string]any{"email_verified": true}
		}),
		"no email":   with(func(c jwt.MapClaims) { delete(c, "email") }),
		"bad email":  with(func(c jwt.MapClaims) { c["email"] = "not-an-email" }),
		"phone only": with(func(c jwt.MapClaims) { delete(c, "email"); c["phone"] = "919876543210" }),
	}
	for name, tok := range forbidden {
		if _, err := v.Verify(context.Background(), tok); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: %v, want ErrForbidden", name, err)
		}
	}
	// Bura token pehle 401 hi rahe, chahe provider bhi galat ho.
	bad := with(func(c jwt.MapClaims) { c["app_metadata"] = meta("email"); c["exp"] = c["iat"] })
	if _, err := v.Verify(context.Background(), bad); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired: %v", err)
	}
}

func TestProvidersConfigurable(t *testing.T) {
	k1, _ := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	c := &clock{base}
	v, _ := NewVerifier(Config{JWKSURL: f.srv.URL, Issuer: testIssuer, Audience: testAudience,
		Providers: []string{"apple"}, HTTPClient: f.srv.Client(), Now: c.now})
	if _, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t))); !errors.Is(err, ErrForbidden) {
		t.Fatalf("google with apple-only: %v", err)
	}
}

func TestES256TokenAccepted(t *testing.T) {
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	f := newFakeJWKS(t, nil)
	f.ec = map[string]*ecdsa.PublicKey{"e1": &ecKey.PublicKey}
	c := &clock{base}
	v := newVerifier(t, f, c)
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, goodClaims(c.t))
	tok.Header["kid"] = "e1"
	s, _ := tok.SignedString(ecKey)
	u, err := v.Verify(context.Background(), s)
	if err != nil || u.ID != "uid-123" || u.Email != "asha.rao@gmail.com" {
		t.Fatalf("%+v %v", u, err)
	}
	// RS256 header par EC kid: key ki kism nahi milti.
	k1, _ := keys(t)
	if _, err := v.Verify(context.Background(), sign(t, k1, "e1", goodClaims(c.t))); err == nil {
		t.Fatal("RS256 with an EC key accepted")
	}
}

func TestKeyRotationRefreshesOnceForUnknownKID(t *testing.T) {
	k1, k2 := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	c := &clock{base}
	v := newVerifier(t, f, c)
	if _, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t))); err != nil {
		t.Fatal(err)
	}
	// Google ne nayi key daali.
	f.set(func(f *fakeJWKS) { f.keys["k2"] = &k2.PublicKey })
	c.t = c.t.Add(2 * time.Minute)
	if _, err := v.Verify(context.Background(), sign(t, k2, "k2", goodClaims(c.t))); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	if f.hits.Load() != 2 {
		t.Fatalf("hits %d, want 2", f.hits.Load())
	}
	// Nakli kid turant: abhi fetch hua tha, isliye nahi.
	_, _ = v.Verify(context.Background(), sign(t, k1, "bogus", goodClaims(c.t)))
	if f.hits.Load() != 2 {
		t.Fatalf("hits %d, want 2", f.hits.Load())
	}
	// Minute baad nakli kid baar-baar: sirf ek fetch.
	c.t = c.t.Add(2 * time.Minute)
	for range 5 {
		_, _ = v.Verify(context.Background(), sign(t, k1, "bogus", goodClaims(c.t)))
	}
	if f.hits.Load() != 3 {
		t.Fatalf("hits %d, want 3 (one refresh for unknown kid)", f.hits.Load())
	}
}

func TestCacheControlMaxAgeDecidesRefresh(t *testing.T) {
	k1, _ := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	f.set(func(f *fakeJWKS) { f.cacheControl = "public, max-age=600, must-revalidate" })
	c := &clock{base}
	v := newVerifier(t, f, c)
	ok := func() {
		t.Helper()
		if _, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t))); err != nil {
			t.Fatal(err)
		}
	}
	ok()
	c.t = c.t.Add(9 * time.Minute)
	ok()
	if f.hits.Load() != 1 {
		t.Fatalf("hits %d within max-age", f.hits.Load())
	}
	c.t = c.t.Add(2 * time.Minute) // 11 min > 600s
	ok()
	if f.hits.Load() != 2 {
		t.Fatalf("hits %d after max-age", f.hits.Load())
	}
	// Refresh fail ho to purani keys chalti rahein.
	f.set(func(f *fakeJWKS) { f.status = 500 })
	c.t = c.t.Add(11 * time.Minute)
	ok()
}

func TestJWKSDownMeansReject(t *testing.T) {
	k1, _ := keys(t)
	f := newFakeJWKS(t, map[string]*rsa.PublicKey{"k1": &k1.PublicKey})
	f.set(func(f *fakeJWKS) { f.status = 503 })
	c := &clock{base}
	v := newVerifier(t, f, c)
	for range 3 {
		if _, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t))); err == nil {
			t.Fatal("accepted without keys")
		}
	}
	if f.hits.Load() != 1 {
		t.Fatalf("hits %d, want 1 (no hammering)", f.hits.Load())
	}
	f.set(func(f *fakeJWKS) { f.status = 200 })
	c.t = c.t.Add(61 * time.Second)
	if _, err := v.Verify(context.Background(), sign(t, k1, "k1", goodClaims(c.t))); err != nil {
		t.Fatal(err)
	}
}

func TestCacheTTL(t *testing.T) {
	cases := map[string]time.Duration{
		"":                           time.Hour,
		"public, max-age=19858":      19858 * time.Second,
		"max-age=5":                  time.Minute,
		"max-age=9999999":            24 * time.Hour,
		"no-cache":                   time.Minute,
		"public, max-age=abc":        time.Hour,
		"public, must-revalidate":    time.Hour,
		`public, max-age="600", x=1`: 10 * time.Minute,
	}
	for h, want := range cases {
		if got := cacheTTL(h); got != want {
			t.Errorf("%q: %v want %v", h, got, want)
		}
	}
}

func TestParseJWKSSkipsWeakAndForeignKeys(t *testing.T) {
	small, _ := rsa.GenerateKey(rand.Reader, 1024)
	enc := func(pk *rsa.PublicKey) (string, string) {
		return base64.RawURLEncoding.EncodeToString(pk.N.Bytes()), base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pk.E)).Bytes())
	}
	k1, _ := keys(t)
	n1, e1 := enc(&k1.PublicKey)
	ns, es := enc(&small.PublicKey)
	body, _ := json.Marshal(map[string]any{"keys": []map[string]string{
		{"kty": "RSA", "kid": "good", "n": n1, "e": e1},
		{"kty": "RSA", "kid": "small", "n": ns, "e": es},
		{"kty": "RSA", "kid": "enc", "use": "enc", "n": n1, "e": e1},
		{"kty": "RSA", "kid": "ps", "alg": "PS256", "n": n1, "e": e1},
		{"kty": "EC", "kid": "ec"},
		{"kty": "RSA", "n": n1, "e": e1},
	}})
	got, err := parseJWKS(body)
	if err != nil || len(got) != 1 || got["good"] == nil {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := parseJWKS([]byte(`{"keys":[]}`)); err == nil {
		t.Fatal("empty set accepted")
	}
}

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{
		"asha@gmail.com": "a***@gmail.com", "a@x.in": "a***@x.in", "ödön@x.de": "ö***@x.de",
		"": "***", "nope": "***", "@x.in": "***",
	} {
		if got := MaskEmail(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}

func TestBearer(t *testing.T) {
	for h, ok := range map[string]bool{
		"Bearer abc": true, "bearer abc": true, "Bearer  abc ": true,
		"": false, "Bearer": false, "Bearer ": false, "Basic abc": false, "abc": false,
	} {
		if _, got := bearer(h); got != ok {
			t.Errorf("%q: %v", h, got)
		}
	}
}
