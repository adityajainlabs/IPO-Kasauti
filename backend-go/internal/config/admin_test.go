package config

import "testing"

const appURL = "postgresql://ipo_app:" + secret + "@localhost:5432/postgres"

func TestAdminOffByDefault(t *testing.T) {
	s := mustLoad(t, map[string]string{})
	if s.Admin.Enabled() || s.Admin.IsAdmin("a@gmail.com") || s.AppDBURL != nil {
		t.Fatalf("%+v", s.Admin)
	}
}

func TestAdminEmails(t *testing.T) {
	s := mustLoad(t, map[string]string{"ADMIN_EMAILS": " Boss@Gmail.com , ops@example.in,", "DATABASE_APP_URL": appURL})
	if !s.Admin.Enabled() || !s.Admin.IsAdmin("boss@gmail.com") || !s.Admin.IsAdmin("ops@example.in") ||
		s.Admin.IsAdmin("other@gmail.com") || s.Admin.IsAdmin("") {
		t.Fatalf("%+v", s.Admin)
	}
	// Apply band par bhi ipo_app URL milta hai (admin ke liye).
	if s.Apply.Enabled || s.AppDBURL == nil || s.AppDBURL.String() == s.AppDBURL.Reveal() {
		t.Fatal("app db url")
	}
}

func TestAdminRequirements(t *testing.T) {
	mustFail(t, map[string]string{"ADMIN_EMAILS": "*", "DATABASE_APP_URL": appURL}, "ADMIN_EMAILS")
	mustFail(t, map[string]string{"ADMIN_EMAILS": "a@gmail.com, nahi", "DATABASE_APP_URL": appURL}, "ADMIN_EMAILS")
	mustFail(t, map[string]string{"ADMIN_EMAILS": "a@gmail.com"}, "DATABASE_APP_URL")
	if s := mustLoad(t, map[string]string{"ADMIN_EMAILS": " , "}); s.Admin.Enabled() {
		t.Fatal("khaali list")
	}
}

func TestAdminDeployedAppURL(t *testing.T) {
	env := map[string]string{
		"APP_ENV": "production", "ADMIN_EMAILS": "a@gmail.com",
		"DATABASE_URL":     "postgresql://ipo_api:" + secret + "@db.example.com:5432/postgres?sslmode=require",
		"DATABASE_APP_URL": "postgresql://postgres:" + secret + "@db.example.com:5432/postgres?sslmode=require",
	}
	mustFail(t, env, "privileged")
	env["DATABASE_APP_URL"] = "postgresql://ipo_app:" + secret + "@db.example.com:5432/postgres?sslmode=require"
	mustLoad(t, env)
}

// Apply aur admin dono: ek hi URL.
func TestAdminWithApplySharesURL(t *testing.T) {
	env := applyEnv(t)
	env["ADMIN_EMAILS"] = "dev@example.com"
	s := mustLoad(t, env)
	if s.Apply.AppDBURL != s.AppDBURL || !s.Admin.IsAdmin("dev@example.com") {
		t.Fatal("shared url")
	}
}
