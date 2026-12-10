package config

import (
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DevUserID: AUTH_DEV_TOKEN wala nakli user (sirf development).
const DevUserID = "00000000-0000-4000-8000-00000000dead"

// ApplySettings: IPO apply. Enabled false = baaki sab khaali, NSE kabhi nahi.
type ApplySettings struct {
	Enabled bool
	// DryRun (default true): NSE ko ek bhi call nahi. transactions/add ka jawab nakli, ipomaster
	// MasterFile se. False par hi NSE (EIPO) chahiye.
	DryRun bool
	// AllowedEmails: lowercase + trim. AllowAll = "*" ya APPLY_ALLOW_ALL=true. Khaali = koi nahi.
	AllowedEmails map[string]bool
	AllowAll      bool
	// OpenToAll: APPLY_ALLOW_ALL=true. Har logged-in Google user (email_verified, auth jaanchta hai);
	// APPLY_ALLOWED_EMAILS tab ignore.
	OpenToAll bool
	// MaxAmountPaise: ek application (sabse badi bid) ki upper seema, paise me.
	MaxAmountPaise int64
	// NumberPrefix: application number ka shuru ([A-Z]{1,4}); baaki sequence, kul 16.
	NumberPrefix  string
	EncryptionKey *Secret // base64 32 byte
	AppDBURL      *Secret // ipo_app role
	CancelEnabled bool
	// CancelOnlySimple: CANCEL_ONLY_SIMPLE (default true). Sirf ek cut-off bid wali application cancel.
	CancelOnlySimple bool
	// Queue: bidding samay ke bahar ki applications "queued", sender agle bidding din bhejta hai.
	// QueueBatch: ek DB query me kitni; QueueTickMax: ek tick ki kul seema (bachi agli tick me).
	QueueEnabled bool
	QueueBatch   int
	QueueTickMax time.Duration
	// MasterFile: dry run me ipomaster JSON (NSE ka saved jawab, list ya {"data": [...]}).
	MasterFile string
	// EIPO: sirf DryRun=false par (NSE_* + EIPO_ENV).
	EIPO *EIPOSettings
	// CallbackPassword: NSE callbacks (/eipo/callback/v1/*). Nil = routes 404.
	CallbackPassword *Secret
}

// DevAuth: sirf APP_ENV=development. Is token se DevUserID login hota hai.
type DevAuth struct {
	Token Secret
	Email string // lowercase, khaali ho sakta hai
}

var prefixRe = regexp.MustCompile(`^[A-Z]{1,4}$`)

// emailRe: saadhaaran jaanch (ek @, dono taraf kuch, domain me dot, koi space nahi).
var emailRe = regexp.MustCompile(`^[^@\s]{1,64}@[^@\s]+\.[^@\s]+$`)

// NormaliseEmail: lowercase + trim; galat ho to ok false. Token claim aur allowlist dono isi se.
func NormaliseEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 || !emailRe.MatchString(s) {
		return "", false
	}
	return s, true
}

// maxApplyRupees: individual UPI bid ki NSE/SEBI seema (5 lakh) se zyada kabhi nahi.
const maxApplyRupees = 500000

func (s *Settings) loadApply(get func(string) string, lookup Lookup) error {
	if tok := get("AUTH_DEV_TOKEN"); tok != "" {
		if s.AppEnv != Development {
			return errors.New("AUTH_DEV_TOKEN is allowed only with APP_ENV=development")
		}
		if len(tok) < 32 || strings.ContainsAny(tok, " <>") {
			return errors.New("AUTH_DEV_TOKEN must be at least 32 characters, no spaces or placeholders")
		}
		email := get("AUTH_DEV_EMAIL")
		if email != "" {
			var ok bool
			if email, ok = NormaliseEmail(email); !ok {
				return errors.New("AUTH_DEV_EMAIL must be an email address like dev@example.com")
			}
		}
		s.DevAuth = &DevAuth{Token: Secret{tok}, Email: email}
	}

	a := ApplySettings{DryRun: true}
	var err error
	if a.Enabled, err = boolVar(get("APPLY_ENABLED"), false, "APPLY_ENABLED"); err != nil {
		return err
	}
	if a.DryRun, err = boolVar(get("APPLY_DRY_RUN"), true, "APPLY_DRY_RUN"); err != nil {
		return err
	}
	if a.OpenToAll, err = boolVar(get("APPLY_ALLOW_ALL"), false, "APPLY_ALLOW_ALL"); err != nil {
		return err
	}
	if a.CancelOnlySimple, err = boolVar(get("CANCEL_ONLY_SIMPLE"), true, "CANCEL_ONLY_SIMPLE"); err != nil {
		return err
	}
	if a.CancelEnabled, err = boolVar(get("CANCEL_ENABLED"), false, "CANCEL_ENABLED"); err != nil {
		return err
	}
	if a.QueueEnabled, err = boolVar(get("QUEUE_ENABLED"), false, "QUEUE_ENABLED"); err != nil {
		return err
	}
	if a.QueueBatch, err = intIn(get("QUEUE_BATCH"), 100, 1, 1000, "QUEUE_BATCH"); err != nil {
		return err
	}
	a.QueueTickMax = 10 * time.Minute
	if v := get("QUEUE_TICK_MAX"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			secs, err2 := strconv.Atoi(v)
			if err2 != nil {
				return errors.New("QUEUE_TICK_MAX must be a duration like 10m (1m to 60m)")
			}
			d = time.Duration(secs) * time.Second
		}
		if d < time.Minute || d > time.Hour {
			return errors.New("QUEUE_TICK_MAX must be a duration like 10m (1m to 60m)")
		}
		a.QueueTickMax = d
	}
	if !a.Enabled {
		if get("EIPO_CALLBACK_PASSWORD") != "" {
			return errors.New("EIPO_CALLBACK_PASSWORD needs APPLY_ENABLED=true (callbacks write applications)")
		}
		s.Apply = a
		return nil
	}

	a.AllowedEmails = map[string]bool{}
	allowlist := get("APPLY_ALLOWED_EMAILS")
	if a.OpenToAll {
		a.AllowAll, allowlist = true, "" // sabke liye khula: allowlist ignore
	}
	for _, p := range strings.Split(allowlist, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == "*" {
			a.AllowAll = true
			continue
		}
		e, ok := NormaliseEmail(p)
		if !ok {
			return errors.New("APPLY_ALLOWED_EMAILS: comma list of email addresses like a@gmail.com (or *)")
		}
		a.AllowedEmails[e] = true
	}
	// "*" galti se na lage: staging/production me asli orders sabke liye sirf APPLY_ALLOW_ALL=true se.
	if a.AllowAll && !a.OpenToAll && s.IsDeployed() && !a.DryRun {
		return errors.New("APPLY_ALLOWED_EMAILS=* with real NSE orders is not allowed in staging/production; use APPLY_ALLOW_ALL=true")
	}

	max := get("APPLY_MAX_AMOUNT")
	rupees, err := strconv.Atoi(max)
	if max == "" || err != nil || rupees < 1 || rupees > maxApplyRupees {
		return errors.New("APPLY_MAX_AMOUNT (rupees, 1 to 500000) is required when APPLY_ENABLED=true")
	}
	a.MaxAmountPaise = int64(rupees) * 100

	a.NumberPrefix = get("APPLICATION_NUMBER_PREFIX")
	if !prefixRe.MatchString(a.NumberPrefix) {
		return errors.New("APPLICATION_NUMBER_PREFIX (1-4 capital letters) is required when APPLY_ENABLED=true")
	}

	key := get("APP_ENCRYPTION_KEY")
	raw, err := base64.StdEncoding.DecodeString(key)
	if key == "" || err != nil || len(raw) != 32 {
		return errors.New("APP_ENCRYPTION_KEY (base64 of 32 random bytes) is required when APPLY_ENABLED=true")
	}
	a.EncryptionKey = &Secret{key}

	if err := s.loadAppDBURL(get, "APPLY_ENABLED=true"); err != nil {
		return err
	}
	a.AppDBURL = s.AppDBURL

	if a.DryRun {
		a.MasterFile = get("APPLY_IPOMASTER_FILE")
		if a.MasterFile == "" {
			return errors.New("APPLY_IPOMASTER_FILE (saved ipomaster JSON) is required with APPLY_DRY_RUN=true: dry run never calls NSE")
		}
		if _, err := os.Stat(a.MasterFile); err != nil {
			return errors.New("APPLY_IPOMASTER_FILE could not be read")
		}
	} else {
		eipo, err := EIPOFromLookup(lookup)
		if err != nil {
			return err
		}
		if eipo == nil {
			return errors.New("APPLY_DRY_RUN=false needs NSE_MEMBER, NSE_LOGIN_ID, NSE_PASSWORD and EIPO_ENV")
		}
		// Sabke liye khula + asli orders: sirf EIPO_BASE_URL kaafi nahi, EIPO_ENV saaf likha ho.
		if a.OpenToAll && eipo.Env == "" {
			return errors.New("APPLY_ALLOW_ALL=true with APPLY_DRY_RUN=false needs EIPO_ENV (uat or production)")
		}
		a.EIPO = eipo
	}
	if pw := get("EIPO_CALLBACK_PASSWORD"); pw != "" {
		if len(pw) < 8 || strings.ContainsAny(pw, " <>") {
			return errors.New("EIPO_CALLBACK_PASSWORD must be at least 8 characters, no spaces or placeholders")
		}
		a.CallbackPassword = &Secret{pw}
	}
	s.Apply = a
	return nil
}

// loadAppDBURL: DATABASE_APP_URL (role ipo_app), apply aur admin dono ke liye ek hi baar.
func (s *Settings) loadAppDBURL(get func(string) string, why string) error {
	if s.AppDBURL != nil {
		return nil
	}
	dbURL := get("DATABASE_APP_URL")
	if dbURL == "" {
		return errors.New("DATABASE_APP_URL (role ipo_app) is required when " + why)
	}
	normalised, err := NormaliseDatabaseURL(dbURL)
	if err != nil {
		return errors.New(strings.Replace(err.Error(), "DATABASE_URL", "DATABASE_APP_URL", 1))
	}
	if s.IsDeployed() {
		if PrivilegedDBRoles[DBRoleName(normalised)] {
			return errors.New("DATABASE_APP_URL must use the ipo_app role, not a privileged role")
		}
		u, _ := url.Parse(normalised)
		if !secureSSLModes[u.Query().Get("sslmode")] {
			return errors.New("DATABASE_APP_URL must set sslmode=require (or verify-ca/verify-full)")
		}
	}
	s.AppDBURL = &Secret{normalised}
	return nil
}

func boolVar(v string, def bool, name string) (bool, error) {
	if v == "" {
		return def, nil
	}
	b, err := parseBool(v)
	if err != nil {
		return false, errors.New(name + " must be true or false")
	}
	return b, nil
}

// EmailAllowed: apply ki ijazat (Enabled + allowlist). email pehle se normalised (auth se).
func (a *ApplySettings) EmailAllowed(email string) bool {
	if !a.Enabled || email == "" {
		return false
	}
	return a.AllowAll || a.AllowedEmails[email]
}
