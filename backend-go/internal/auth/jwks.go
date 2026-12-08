package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// JWKS cache ke niyam.
const (
	defaultKeyTTL    = time.Hour        // Cache-Control na ho to
	minKeyTTL        = time.Minute      // bahut chhota max-age bhi isse kam nahi
	maxKeyTTL        = 24 * time.Hour   // bahut bada max-age isse zyada nahi
	unknownKIDWait   = time.Minute      // anjaan kid par refresh isse jaldi dobara nahi
	jwksFetchTimeout = 10 * time.Second //
	jwksMaxBytes     = 1 << 20
	minRSABits       = 2048
)

var errNoKey = errors.New("signing key not found")

// keySet: JWKS ki RSA keys, Cache-Control max-age tak cache. Anjaan kid par ek refresh (minute me
// ek baar se zyada nahi). Refresh fail ho to purani keys chalti rehti hain.
type keySet struct {
	url    string
	client *http.Client
	now    func() time.Time

	mu        sync.Mutex
	keys      map[string]crypto.PublicKey
	expires   time.Time // is ke baad dobara laana hai
	lastFetch time.Time // aakhri koshish (kamyaab ya nahi)
}

func newKeySet(url string, client *http.Client, now func() time.Time) *keySet {
	if client == nil {
		client = &http.Client{Timeout: jwksFetchTimeout}
	}
	return &keySet{url: url, client: client, now: now}
}

// key returns the public key for kid, fetching the JWKS when needed.
func (k *keySet) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	stale := k.keys == nil || !now.Before(k.expires)
	_, known := k.keys[kid]
	// Minute me ek se zyada fetch nahi: JWKS down ho ya nakli kid aayein to bhi Google par bojh nahi.
	recent := !k.lastFetch.IsZero() && now.Sub(k.lastFetch) < unknownKIDWait
	if (stale || !known) && !recent {
		k.refresh(ctx, now)
	}
	if pk, ok := k.keys[kid]; ok {
		return pk, nil
	}
	return nil, errNoKey
}

// refresh: mutex pakad kar bulaayein. Fail par purani keys rehti hain.
func (k *keySet) refresh(ctx context.Context, now time.Time) {
	k.lastFetch = now
	keys, ttl, err := k.fetch(ctx)
	if err != nil {
		return
	}
	k.keys = keys
	k.expires = now.Add(ttl)
}

func (k *keySet) fetch(ctx context.Context) (map[string]crypto.PublicKey, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jwksFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, errors.New("jwks: unexpected status")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, jwksMaxBytes+1))
	if err != nil || len(body) > jwksMaxBytes {
		return nil, 0, errors.New("jwks: unreadable body")
	}
	keys, err := parseJWKS(body)
	if err != nil {
		return nil, 0, err
	}
	return keys, cacheTTL(resp.Header.Get("Cache-Control")), nil
}

// cacheTTL: Cache-Control ka max-age, [minKeyTTL, maxKeyTTL] me. no-store/no-cache = minKeyTTL.
func cacheTTL(h string) time.Duration {
	ttl := defaultKeyTTL
	for _, part := range strings.Split(strings.ToLower(h), ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "no-store" || part == "no-cache":
			return minKeyTTL
		case strings.HasPrefix(part, "max-age="):
			if n, err := strconv.Atoi(strings.Trim(part[len("max-age="):], `"`)); err == nil && n >= 0 {
				ttl = time.Duration(n) * time.Second
			}
		}
	}
	return min(max(ttl, minKeyTTL), maxKeyTTL)
}

// parseJWKS: signing keys: RSA (RS256, ≥2048 bit) aur EC P-256 (ES256). kid zaroori, use khaali
// ya sig. Baaki (HS256 "oct", EdDSA, dusre curves) chhod diye jaate hain.
func parseJWKS(body []byte) (map[string]crypto.PublicKey, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Alg string `json:"alg"`
			Use string `json:"use"`
			N   string `json:"n"`
			E   string `json:"e"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, errors.New("jwks: invalid JSON")
	}
	b64 := func(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "=")) }
	out := map[string]crypto.PublicKey{}
	for _, jk := range set.Keys {
		if jk.Kid == "" || (jk.Use != "" && jk.Use != "sig") {
			continue
		}
		switch {
		case jk.Kty == "RSA" && (jk.Alg == "" || jk.Alg == "RS256"):
			n, err1 := b64(jk.N)
			e, err2 := b64(jk.E)
			if err1 != nil || err2 != nil || len(e) == 0 || len(e) > 4 {
				continue
			}
			pk := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
			if pk.N.BitLen() < minRSABits || pk.E < 3 || pk.E%2 == 0 {
				continue
			}
			out[jk.Kid] = pk
		case jk.Kty == "EC" && jk.Crv == "P-256" && (jk.Alg == "" || jk.Alg == "ES256"):
			x, err1 := b64(jk.X)
			y, err2 := b64(jk.Y)
			if err1 != nil || err2 != nil || len(x) != 32 || len(y) != 32 {
				continue
			}
			// Uncompressed point; ParseUncompressedPublicKey curve par hone ki jaanch karta hai.
			pk, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
			if err != nil {
				continue
			}
			out[jk.Kid] = pk
		}
	}
	if len(out) == 0 {
		return nil, errors.New("jwks: no usable signing keys")
	}
	return out, nil
}
