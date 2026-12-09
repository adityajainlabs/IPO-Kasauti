package server

import (
	"net/http"
	"slices"
	"strings"
)

// CORS for browser clients only (Flutter web, an admin page); native apps do not use it.
// No credentials (cookies): login is a Bearer token, so Authorization is allowed. PUT is for the
// admin dashboard (series, prefix). X-Request-ID exposed, preflight cached for 600s, and a
// disallowed preflight answered with 400.

var (
	corsAllowMethods = []string{"GET", "PUT", "POST"}
	corsAllowHeaders = []string{"Accept", "Accept-Language", "Authorization", "Content-Type", RequestIDHeader}
)

const corsMaxAge = "600"

// Always-safe request headers that need no explicit allowance.
var corsSafelisted = []string{"accept", "accept-language", "content-language", "content-type"}

func cors(next http.Handler, origins []string) http.Handler {
	allowAll := slices.Contains(origins, "*")
	allowed := func(origin string) bool { return allowAll || slices.Contains(origins, origin) }

	lowerAllowHeaders := make([]string, 0, len(corsAllowHeaders)+len(corsSafelisted))
	for _, h := range corsAllowHeaders {
		lowerAllowHeaders = append(lowerAllowHeaders, strings.ToLower(h))
	}
	lowerAllowHeaders = append(lowerAllowHeaders, corsSafelisted...)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			preflight(w, r, origin, allowed(origin), allowAll, lowerAllowHeaders)
			return
		}

		h := w.Header()
		if allowAll {
			h.Set("Access-Control-Allow-Origin", "*")
		} else {
			h.Add("Vary", "Origin")
			if allowed(origin) {
				h.Set("Access-Control-Allow-Origin", origin)
			}
		}
		if allowed(origin) {
			h.Set("Access-Control-Expose-Headers", RequestIDHeader)
		}
		next.ServeHTTP(w, r)
	})
}

func preflight(w http.ResponseWriter, r *http.Request, origin string, originOK, allowAll bool, allowHeaders []string) {
	h := w.Header()
	if !allowAll {
		h.Add("Vary", "Origin")
	}
	h.Set("Access-Control-Allow-Methods", strings.Join(corsAllowMethods, ", "))
	h.Set("Access-Control-Allow-Headers", strings.Join(corsAllowHeaders, ", "))
	h.Set("Access-Control-Max-Age", corsMaxAge)

	var failures []string
	if originOK {
		if allowAll {
			h.Set("Access-Control-Allow-Origin", "*")
		} else {
			h.Set("Access-Control-Allow-Origin", origin)
		}
	} else {
		failures = append(failures, "origin")
	}
	if !slices.Contains(corsAllowMethods, r.Header.Get("Access-Control-Request-Method")) {
		failures = append(failures, "method")
	}
	for _, name := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" && !slices.Contains(allowHeaders, name) {
			failures = append(failures, "headers")
			break
		}
	}

	h.Set("Content-Type", "text/plain; charset=utf-8")
	if len(failures) > 0 {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Disallowed CORS " + strings.Join(failures, ", ")))
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
