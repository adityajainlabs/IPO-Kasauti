package config

import (
	"errors"
	"net/url"
	"strings"
)

// SyncNames: LoadSync ke variables. API server (Load) inhe nahi padhta.
var SyncNames = []string{"SYNC_DATABASE_URL"}

// SyncSettings: cmd/sync ka likhne wala database. Sirf cmd/sync padhe.
type SyncSettings struct {
	// Likhne wala role (Supabase session pooler, postgres). postgresql:// URL, sslmode ke saath.
	DatabaseURL Secret
}

// LoadSync: process environment, phir ./.env.
func LoadSync() (*SyncSettings, error) {
	lookup, err := envLookup()
	if err != nil {
		return nil, err
	}
	return SyncFromLookup(lookup)
}

var localHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

// SyncFromLookup: SYNC_DATABASE_URL zaroori. sslmode na ho to require jodta hai; disable/allow/
// prefer sirf localhost par. Errors me URL ki value kabhi nahi.
func SyncFromLookup(lookup Lookup) (*SyncSettings, error) {
	raw, _ := lookup("SYNC_DATABASE_URL")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("SYNC_DATABASE_URL set karo (likhne wala database)")
	}
	normalised, err := NormaliseDatabaseURL(raw)
	if err != nil {
		return nil, errors.New("SYNC_DATABASE_URL galat hai: " + strings.TrimPrefix(err.Error(), "DATABASE_URL "))
	}
	u, err := url.Parse(normalised)
	if err != nil {
		return nil, errors.New("SYNC_DATABASE_URL galat hai")
	}
	q := u.Query()
	local := localHosts[strings.ToLower(u.Hostname())]
	switch q.Get("sslmode") {
	case "require", "verify-ca", "verify-full":
	case "":
		if !local {
			q.Set("sslmode", "require")
			u.RawQuery = q.Encode()
		}
	default:
		if !local {
			return nil, errors.New("SYNC_DATABASE_URL: sslmode require (ya verify-ca/verify-full) hona chahiye")
		}
	}
	return &SyncSettings{DatabaseURL: Secret{u.String()}}, nil
}
