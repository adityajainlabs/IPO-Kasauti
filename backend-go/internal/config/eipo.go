package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// EIPOBaseURLs: NSE eIPO ke dono servers. WEB API aur query server ka base URL ek hi hai.
var EIPOBaseURLs = map[string]string{
	"uat":        "https://uat-ipo.nseindia.com/eipo",
	"production": "https://eipo.nseindia.com/eipo",
}

// eipoCredentialNames: inme se ek bhi set ho to eIPO chalu maana jaata hai.
var eipoCredentialNames = []string{"NSE_MEMBER", "NSE_LOGIN_ID", "NSE_PASSWORD"}

// EIPONames: LoadEIPO ke saare variables. API server (Load) inme se koi nahi padhta.
var EIPONames = []string{"EIPO_ENV", "EIPO_BASE_URL", "NSE_MEMBER", "NSE_LOGIN_ID", "NSE_PASSWORD"}

// LoadEIPO: sirf NSE se judne wale commands (eipo-probe, sync) ke liye. Process environment,
// phir ./.env. Nil = eIPO band.
func LoadEIPO() (*EIPOSettings, error) {
	lookup, err := envLookup()
	if err != nil {
		return nil, err
	}
	return EIPOFromLookup(lookup)
}

// EIPOFromLookup: kisi bhi source se EIPOSettings. Nil = koi NSE_* credential set nahi.
func EIPOFromLookup(lookup Lookup) (*EIPOSettings, error) {
	return parseEIPO(func(name string) string {
		v, _ := lookup(name)
		return strings.TrimSpace(v)
	})
}

// EIPOCredentials: NSE member login. WEB API aur query server dono isi se chalte hain.
// Print karne par kabhi value nahi dikhti.
type EIPOCredentials struct {
	Member   string
	LoginID  string
	Password Secret
}

func (EIPOCredentials) String() string   { return "****" }
func (EIPOCredentials) GoString() string { return "****" }

// EIPOSettings: eIPO client ki config. Settings.EIPO nil = eIPO band.
type EIPOSettings struct {
	// Env "uat" | "production"; EIPO_BASE_URL diya ho to khaali ho sakta hai.
	Env         string
	BaseURL     string // https, bina aakhri "/"
	Credentials EIPOCredentials
}

// parseEIPO: koi credential set nahi = nil (band). Adhura = error, jisme sirf variable ka naam.
func parseEIPO(get func(string) string) (*EIPOSettings, error) {
	var missing []string
	for _, name := range eipoCredentialNames {
		if get(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == len(eipoCredentialNames) {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("eIPO ke liye ye variables bhi chahiye: %s", strings.Join(missing, ", "))
	}

	env := strings.ToLower(get("EIPO_ENV"))
	if env != "" && EIPOBaseURLs[env] == "" {
		return nil, errors.New("EIPO_ENV 'uat' ya 'production' hona chahiye")
	}
	baseURL := get("EIPO_BASE_URL")
	if baseURL != "" {
		u, err := url.Parse(baseURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("EIPO_BASE_URL https://host/path jaisa hona chahiye (bina user, query)")
		}
	} else {
		// production galti se na lage: koi default nahi, server saaf-saaf batana hai
		if env == "" {
			return nil, errors.New("EIPO_ENV 'uat' ya 'production' hona chahiye (ya EIPO_BASE_URL do)")
		}
		baseURL = EIPOBaseURLs[env]
	}

	return &EIPOSettings{
		Env:     env,
		BaseURL: strings.TrimRight(baseURL, "/"),
		Credentials: EIPOCredentials{
			Member:   get("NSE_MEMBER"),
			LoginID:  get("NSE_LOGIN_ID"),
			Password: Secret{get("NSE_PASSWORD")},
		},
	}, nil
}
