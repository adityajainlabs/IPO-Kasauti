package config

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func eipoEnv(overrides map[string]string) map[string]string {
	env := map[string]string{
		"EIPO_ENV": "uat", "NSE_MEMBER": "M0001", "NSE_LOGIN_ID": "U0001", "NSE_PASSWORD": secret,
	}
	for k, v := range overrides {
		env[k] = v
	}
	return env
}

func eipoFromMap(env map[string]string) (*EIPOSettings, error) {
	return EIPOFromLookup(func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	})
}

func mustEIPO(t *testing.T, env map[string]string) *EIPOSettings {
	t.Helper()
	s, err := eipoFromMap(env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return s
}

func mustFailEIPO(t *testing.T, env map[string]string, contains string) error {
	t.Helper()
	_, err := eipoFromMap(env)
	if err == nil {
		t.Fatalf("expected an error for %v", env)
	}
	if !strings.Contains(err.Error(), contains) {
		t.Fatalf("error %q does not contain %q", err, contains)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaks the secret: %q", err)
	}
	return err
}

// API server (FromLookup) NSE_* ko dekhta hi nahi: adhura ya galat NSE config use nahi rokta.
func TestAPISettingsIgnoreEIPOVariables(t *testing.T) {
	for _, env := range []map[string]string{
		{"NSE_PASSWORD": secret},
		{"NSE_MEMBER": "M1", "EIPO_ENV": "nonsense"},
		{"EIPO_BASE_URL": "http://plain.example.com", "NSE_LOGIN_ID": "U1"},
		eipoEnv(nil),
	} {
		s := mustLoad(t, env)
		if strings.Contains(fmt.Sprintf("%+v", *s), "M0001") {
			t.Fatal("API settings me NSE data aa gaya")
		}
	}
	for _, n := range EIPONames {
		if slices.Contains(Names, n) {
			t.Fatalf("API Names me %s hai", n)
		}
	}
}

func TestEIPOAbsentMeansOff(t *testing.T) {
	for _, env := range []map[string]string{
		nil,
		{"EIPO_ENV": "production"},
		{"EIPO_BASE_URL": "https://x.example.com/eipo"},
		{"EIPO_ENV": "uat", "NSE_MEMBER": "  ", "NSE_PASSWORD": ""},
		{"APP_ENV": "production", "DATABASE_URL": "postgresql://ipo_api:x@h/db"},
	} {
		if s := mustEIPO(t, env); s != nil {
			t.Fatalf("%v: eIPO band hona chahiye tha", env)
		}
	}
}

func TestEIPOPartialNamesOnlyTheMissingVariables(t *testing.T) {
	err := mustFailEIPO(t, map[string]string{"EIPO_ENV": "uat", "NSE_PASSWORD": secret}, "NSE_MEMBER")
	if !strings.Contains(err.Error(), "NSE_LOGIN_ID") || strings.Contains(err.Error(), "NSE_PASSWORD") {
		t.Fatalf("error = %q", err)
	}
	mustFailEIPO(t, map[string]string{"NSE_MEMBER": "M1", "NSE_LOGIN_ID": "U1"}, "NSE_PASSWORD")
}

func TestEIPORequiresExplicitEnvironment(t *testing.T) {
	mustFailEIPO(t, eipoEnv(map[string]string{"EIPO_ENV": ""}), "EIPO_ENV")
	mustFailEIPO(t, eipoEnv(map[string]string{"EIPO_ENV": "prod"}), "EIPO_ENV")
	// galat EIPO_ENV base URL ke saath bhi galat hai
	mustFailEIPO(t, eipoEnv(map[string]string{"EIPO_ENV": "live", "EIPO_BASE_URL": "https://x.example.com"}), "EIPO_ENV")
}

func TestEIPOEnvironmentsPickTheirServer(t *testing.T) {
	cases := map[string]string{
		"uat":        "https://uat-ipo.nseindia.com/eipo",
		"UAT":        "https://uat-ipo.nseindia.com/eipo",
		"production": "https://eipo.nseindia.com/eipo",
	}
	for env, want := range cases {
		s := mustEIPO(t, eipoEnv(map[string]string{"EIPO_ENV": env}))
		if s.BaseURL != want || s.Env != strings.ToLower(env) {
			t.Fatalf("%s: %+v", env, s)
		}
	}
}

func TestEIPOCredentialsAreRead(t *testing.T) {
	c := mustEIPO(t, eipoEnv(map[string]string{"NSE_MEMBER": " M0001 "})).Credentials
	if c.Member != "M0001" || c.LoginID != "U0001" || c.Password.Reveal() != secret {
		t.Fatal("credentials theek nahi padhe")
	}
}

func TestEIPOBaseURLOverride(t *testing.T) {
	s := mustEIPO(t, eipoEnv(map[string]string{"EIPO_ENV": "", "EIPO_BASE_URL": "https://10.0.0.5/eipo/"}))
	if s.BaseURL != "https://10.0.0.5/eipo" || s.Env != "" {
		t.Fatalf("%+v", s)
	}
	for _, bad := range []string{
		"http://121.241.2.63/eipo", "https://u:" + secret + "@h.example.com/eipo",
		"https://h.example.com/eipo?x=1", "eipo.nseindia.com/eipo", "https://",
	} {
		mustFailEIPO(t, eipoEnv(map[string]string{"EIPO_BASE_URL": bad}), "EIPO_BASE_URL")
	}
}

func TestEIPOSettingsNeverPrintThePassword(t *testing.T) {
	s := mustEIPO(t, eipoEnv(nil))
	for _, printed := range []string{
		fmt.Sprint(s), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", s), fmt.Sprintf("%+v", *s),
		fmt.Sprintf("%v", s.Credentials), fmt.Sprintf("%#v", s.Credentials),
	} {
		if strings.Contains(printed, secret) {
			t.Fatalf("password chhap gaya: %s", printed)
		}
	}
	if got := fmt.Sprint(s.Credentials); got != "****" {
		t.Fatalf("String() = %q", got)
	}
}
