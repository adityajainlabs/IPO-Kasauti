package config

import (
	"errors"
	"net/url"
	"strings"
)

// SyncNames: LoadSync ke variables. API (Load) SYNC_DATABASE_URL sirf JOBS_ENABLED=true par padhta hai.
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
	u, err := writerURL("SYNC_DATABASE_URL", raw)
	if err != nil {
		return nil, err
	}
	return &SyncSettings{DatabaseURL: Secret{u}}, nil
}

// writerURL: CLI ke likhne wale DB URL. sslmode na ho to require; disable/allow/prefer sirf
// localhost par. Errors me value kabhi nahi.
func writerURL(name, raw string) (string, error) {
	normalised, err := NormaliseDatabaseURL(raw)
	if err != nil {
		return "", errors.New(name + " galat hai: " + strings.TrimPrefix(err.Error(), "DATABASE_URL "))
	}
	u, err := url.Parse(normalised)
	if err != nil {
		return "", errors.New(name + " galat hai")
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
			return "", errors.New(name + ": sslmode require (ya verify-ca/verify-full) hona chahiye")
		}
	}
	return u.String(), nil
}

// LoadAppDB: cmd/allotment ka DB (role ipo_app, DATABASE_APP_URL). Process env, phir ./.env.
func LoadAppDB() (*Secret, error) {
	lookup, err := envLookup()
	if err != nil {
		return nil, err
	}
	return AppDBFromLookup(lookup)
}

// AppDBFromLookup: DATABASE_APP_URL zaroori; SYNC_DATABASE_URL jaise niyam.
func AppDBFromLookup(lookup Lookup) (*Secret, error) {
	raw, _ := lookup("DATABASE_APP_URL")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("DATABASE_APP_URL set karo (role ipo_app)")
	}
	u, err := writerURL("DATABASE_APP_URL", raw)
	if err != nil {
		return nil, err
	}
	if PrivilegedDBRoles[DBRoleName(u)] {
		return nil, errors.New("DATABASE_APP_URL me ipo_app role chahiye, privileged role nahi")
	}
	return &Secret{u}, nil
}
