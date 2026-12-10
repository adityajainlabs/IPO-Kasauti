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

func TestJobsScheduleFromEnv(t *testing.T) {
	env := liveEnv(t)
	env["JOBS_ENABLED"] = "true"
	env["SYNC_DATABASE_URL"] = "postgresql://postgres:" + secret + "@db.example.com:5432/postgres"
	// Khaali = default (nil).
	if s := mustLoad(t, env); s.Jobs.SyncAt != nil || s.Jobs.AllotmentAt != nil {
		t.Fatalf("%+v", s.Jobs)
	}
	env["JOBS_SYNC_AT"], env["JOBS_ALLOTMENT_AT"] = " 18:00, 09:00 ,09:00", "09:00,20:00"
	s := mustLoad(t, env)
	if len(s.Jobs.SyncAt) != 2 || s.Jobs.SyncAt[0] != (JobTime{9, 0}) || s.Jobs.SyncAt[1] != (JobTime{18, 0}) ||
		len(s.Jobs.AllotmentAt) != 2 || s.Jobs.AllotmentAt[1] != (JobTime{20, 0}) {
		t.Fatalf("%+v", s.Jobs)
	}
	for _, bad := range []string{"9:00", "24:00", "09:60", "09:00;18:00", "nine", "09:00,"} {
		for _, name := range []string{"JOBS_SYNC_AT", "JOBS_ALLOTMENT_AT"} {
			e := liveEnv(t)
			e[name] = bad // jobs band hon tab bhi galat schedule = start nahi
			mustFail(t, e, name+" must be")
		}
	}
}

// JOBS_MANUAL_COOLDOWN: default 5m; 1m se 24h; galat value jobs band hone par bhi start rokti hai.
func TestJobsManualCooldown(t *testing.T) {
	env := liveEnv(t)
	env["JOBS_ENABLED"] = "true"
	env["SYNC_DATABASE_URL"] = "postgresql://postgres:" + secret + "@db.example.com:5432/postgres"
	if s := mustLoad(t, env); s.Jobs.ManualCooldown.String() != "5m0s" {
		t.Fatalf("default %s", s.Jobs.ManualCooldown)
	}
	env["JOBS_MANUAL_COOLDOWN"] = "90s"
	if s := mustLoad(t, env); s.Jobs.ManualCooldown.String() != "1m30s" {
		t.Fatalf("%s", s.Jobs.ManualCooldown)
	}
	for _, bad := range []string{"30s", "25h", "paanch", "5"} {
		e := liveEnv(t)
		e["JOBS_MANUAL_COOLDOWN"] = bad
		mustFail(t, e, "JOBS_MANUAL_COOLDOWN must be")
	}
}
