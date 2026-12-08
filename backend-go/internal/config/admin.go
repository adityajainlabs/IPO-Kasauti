package config

import (
	"errors"
	"strings"
)

// AdminSettings: ADMIN_EMAILS. Khaali = admin endpoints sabko 403.
type AdminSettings struct {
	Emails map[string]bool // lowercase + trim
}

// Enabled: koi admin email set hai.
func (a *AdminSettings) Enabled() bool { return len(a.Emails) > 0 }

// IsAdmin: email pehle se normalised (auth se). Dev user tabhi admin jab AUTH_DEV_EMAIL list me ho.
func (a *AdminSettings) IsAdmin(email string) bool { return email != "" && a.Emails[email] }

func (s *Settings) loadAdmin(get func(string) string) error {
	raw := get("ADMIN_EMAILS")
	if raw == "" {
		return nil
	}
	emails := map[string]bool{}
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == "*" {
			return errors.New("ADMIN_EMAILS: * is not allowed, list each admin email")
		}
		e, ok := NormaliseEmail(p)
		if !ok {
			return errors.New("ADMIN_EMAILS: comma list of email addresses like a@gmail.com")
		}
		emails[e] = true
	}
	if len(emails) == 0 {
		return nil
	}
	// Admin ipo_settings ipo_app role se likhta hai (apply band ho tab bhi).
	if err := s.loadAppDBURL(get, "ADMIN_EMAILS is set"); err != nil {
		return err
	}
	s.Admin = AdminSettings{Emails: emails}
	return nil
}
