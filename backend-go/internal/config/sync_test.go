package config

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func syncFromMap(env map[string]string) (*SyncSettings, error) {
	return SyncFromLookup(func(n string) (string, bool) { v, ok := env[n]; return v, ok })
}

func TestSyncRequiresURL(t *testing.T) {
	for _, env := range []map[string]string{nil, {"SYNC_DATABASE_URL": "  "}, {"DATABASE_URL": "postgresql://u:p@h/db"}} {
		if _, err := syncFromMap(env); err == nil || !strings.Contains(err.Error(), "SYNC_DATABASE_URL") {
			t.Fatalf("%v: err = %v", env, err)
		}
	}
}

func TestSyncURLGetsSSLAndKeepsPassword(t *testing.T) {
	s, err := syncFromMap(map[string]string{
		"SYNC_DATABASE_URL": "postgres://postgres.ref:" + secret + "@aws-1.pooler.supabase.com:5432/postgres",
	})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(s.DatabaseURL.Reveal())
	pw, _ := u.User.Password()
	if u.Scheme != "postgresql" || u.Query().Get("sslmode") != "require" || pw != secret || u.User.Username() != "postgres.ref" {
		t.Fatalf("url theek nahi bana")
	}
	for _, p := range []string{fmt.Sprint(s), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", *s)} {
		if strings.Contains(p, secret) || strings.Contains(p, "pooler") {
			t.Fatalf("print me secret: %s", p)
		}
	}
}

func TestSyncSSLRules(t *testing.T) {
	ok := []string{
		"postgresql://u:" + secret + "@h.example.com/db?sslmode=verify-full",
		"postgresql://u:" + secret + "@127.0.0.1:5432/db?sslmode=disable",
		"postgresql://u:" + secret + "@localhost/db",
	}
	for _, raw := range ok {
		s, err := syncFromMap(map[string]string{"SYNC_DATABASE_URL": raw})
		if err != nil {
			t.Fatalf("%v", err)
		}
		if strings.Contains(raw, "localhost/db") && strings.Contains(s.DatabaseURL.Reveal(), "sslmode") {
			t.Fatal("localhost par sslmode nahi jodna")
		}
	}
	for _, mode := range []string{"disable", "prefer", "allow"} {
		_, err := syncFromMap(map[string]string{"SYNC_DATABASE_URL": "postgresql://u:" + secret + "@h.example.com/db?sslmode=" + mode})
		if err == nil || !strings.Contains(err.Error(), "sslmode") || strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: err = %v", mode, err)
		}
	}
}

func TestPlaceholderHostRejected(t *testing.T) {
	for _, host := range []string{"<pooler_host>", "<pooler-host>", "<host>"} {
		raw := "postgresql://postgres.ref:" + secret + "@" + host + ":5432/postgres"
		_, err := syncFromMap(map[string]string{"SYNC_DATABASE_URL": raw})
		if err == nil || !strings.Contains(err.Error(), "placeholder") || strings.Contains(err.Error(), secret) {
			t.Fatalf("sync %s: %v", host, err)
		}
		mustFail(t, map[string]string{"DATABASE_URL": strings.Replace(raw, "postgres.ref", "ipo_api.ref", 1)}, "placeholder")
	}
}

func TestSyncInvalidURLNeverEchoed(t *testing.T) {
	for _, bad := range []string{"mysql://u:" + secret + "@h/db", "postgresql://u:" + secret + "@h", "not a url " + secret} {
		_, err := syncFromMap(map[string]string{"SYNC_DATABASE_URL": bad})
		if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "SYNC_DATABASE_URL") {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestAPISettingsIgnoreSyncURL(t *testing.T) {
	// JOBS_ENABLED ke bina API ise nahi padhta (jobs_test.go: chalu par hi).
	s := mustLoad(t, map[string]string{"SYNC_DATABASE_URL": "postgresql://postgres:" + secret + "@h/db"})
	if s.DatabaseURL != nil || s.Jobs.SyncDatabaseURL != nil {
		t.Fatal("API ne SYNC_DATABASE_URL padha")
	}
}
