package config

import (
	"strings"
	"testing"
)

func liveEnv(t *testing.T) map[string]string {
	t.Helper()
	env := applyEnv(t)
	env["APPLY_DRY_RUN"] = "false"
	env["NSE_MEMBER"], env["NSE_LOGIN_ID"], env["NSE_PASSWORD"], env["EIPO_ENV"] = "90009", "user", secret, "uat"
	return env
}

func TestJobsOffByDefault(t *testing.T) {
	env := liveEnv(t)
	env["SYNC_DATABASE_URL"] = "postgresql://postgres:" + secret + "@localhost:5432/postgres" // band par padha nahi jaata
	s := mustLoad(t, env)
	if s.Jobs.Enabled || s.Jobs.SyncDatabaseURL != nil {
		t.Fatalf("%+v", s.Jobs)
	}
}

func TestJobsEnabled(t *testing.T) {
	env := liveEnv(t)
	env["JOBS_ENABLED"] = "true"
	env["SYNC_DATABASE_URL"] = "postgresql://postgres:" + secret + "@db.example.com:5432/postgres"
	s := mustLoad(t, env)
	if !s.Jobs.Enabled || !strings.Contains(s.Jobs.SyncDatabaseURL.Reveal(), "sslmode=require") {
		t.Fatalf("%+v", s.Jobs)
	}
	if strings.Contains(s.Jobs.SyncDatabaseURL.String(), secret) {
		t.Fatal("secret printable")
	}
}

func TestJobsRequirements(t *testing.T) {
	cases := map[string]struct {
		edit func(map[string]string)
		want string
	}{
		"bool":     {func(e map[string]string) { e["JOBS_ENABLED"] = "haan" }, "JOBS_ENABLED must be"},
		"no url":   {func(e map[string]string) { delete(e, "SYNC_DATABASE_URL") }, "SYNC_DATABASE_URL"},
		"dry run":  {func(e map[string]string) { e["APPLY_DRY_RUN"] = "true" }, "APPLY_DRY_RUN=false"},
		"no apply": {func(e map[string]string) { e["APPLY_ENABLED"] = "false" }, "APPLY_ENABLED=true"},
		"ssl off": {func(e map[string]string) {
			e["SYNC_DATABASE_URL"] = "postgresql://postgres:" + secret + "@db.example.com:5432/postgres?sslmode=disable"
		}, "sslmode"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			env := liveEnv(t)
			env["JOBS_ENABLED"] = "true"
			env["SYNC_DATABASE_URL"] = "postgresql://postgres:" + secret + "@db.example.com:5432/postgres"
			c.edit(env)
			mustFail(t, env, c.want)
		})
	}
}
