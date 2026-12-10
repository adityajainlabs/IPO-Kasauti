package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

// deploy/ ki files ki static jaanch: env examples me sirf sahi naam, secrets khaali, har service ko
// sirf uske naam; units/nginx/scripts LF aur zaroori niyam. Server par kuch nahi chalta.

const deployDir = "../../../deploy"

func readDeploy(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(deployDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func parseEnvExample(t *testing.T, name string) map[string]string {
	t.Helper()
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(readDeploy(t, name)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s: %q me = nahi", name, line)
		}
		if _, dup := out[k]; dup {
			t.Fatalf("%s: %s do baar", name, k)
		}
		out[k] = v
	}
	return out
}

// Ye values example me bhari reh sakti hain (secret nahi); baaki sab khaali.
var fixedValues = map[string]string{
	"APP_ENV": "production", "LOG_FORMAT": "json", "LOG_LEVEL": "INFO", "HOST": "127.0.0.1", "PORT": "8000",
	"ALLOWED_AUTH_PROVIDERS": "google", "APPLY_ENABLED": "false", "APPLY_DRY_RUN": "true",
	"APPLY_ALLOW_ALL": "false", "CANCEL_ENABLED": "false", "CANCEL_ONLY_SIMPLE": "true", "JOBS_MANUAL_COOLDOWN": "5m", "QUEUE_ENABLED": "false", "APPLICATION_NUMBER_PREFIX": "AK", "QUEUE_BATCH": "100", "QUEUE_TICK_MAX": "10m",
	"JOBS_ENABLED": "false",
}

func TestDeployEnvExamples(t *testing.T) {
	eipoNames := config.EIPONames
	cases := []struct {
		file     string
		allowed  []string
		required []string
	}{
		{"api.env.example", append(slices.Clone(config.Names), eipoNames...),
			[]string{"APP_ENV", "LOG_FORMAT", "DATABASE_URL", "DATABASE_APP_URL", "AUTH_JWKS_URL", "AUTH_ISSUER",
				"AUTH_AUDIENCE", "ALLOWED_AUTH_PROVIDERS", "ADMIN_EMAILS", "APP_ENCRYPTION_KEY", "APPLY_ENABLED",
				"APPLY_DRY_RUN", "APPLY_ALLOW_ALL", "APPLY_ALLOWED_EMAILS", "APPLY_MAX_AMOUNT", "APPLICATION_NUMBER_PREFIX",
				"CANCEL_ENABLED", "QUEUE_ENABLED", "QUEUE_BATCH", "QUEUE_TICK_MAX", "EIPO_ENV", "NSE_MEMBER",
				"NSE_LOGIN_ID", "NSE_PASSWORD", "EIPO_CALLBACK_PASSWORD", "CORS_ALLOW_ORIGINS", "HOST", "PORT",
				"JOBS_ENABLED", "SYNC_DATABASE_URL"}},
		{"sync.env.example", append(slices.Clone(config.SyncNames), eipoNames...),
			[]string{"SYNC_DATABASE_URL", "EIPO_ENV", "NSE_MEMBER", "NSE_LOGIN_ID", "NSE_PASSWORD"}},
		{"allotment.env.example", append([]string{"DATABASE_APP_URL"}, eipoNames...),
			[]string{"DATABASE_APP_URL", "EIPO_ENV", "NSE_MEMBER", "NSE_LOGIN_ID", "NSE_PASSWORD"}},
	}
	for _, c := range cases {
		env := parseEnvExample(t, c.file)
		for k, v := range env {
			if !slices.Contains(c.allowed, k) {
				t.Errorf("%s: %s is service ka naam nahi (typo, ya doosri service ka secret)", c.file, k)
			}
			if strings.HasPrefix(k, "AUTH_DEV_") {
				t.Errorf("%s: %s production me kabhi nahi", c.file, k)
			}
			if want, fixed := fixedValues[k]; fixed {
				if v != want {
					t.Errorf("%s: %s=%q, chahiye %q", c.file, k, v, want)
				}
			} else if v != "" {
				t.Errorf("%s: %s khaali hona chahiye (secret/URL aap server par bharte hain)", c.file, k)
			}
		}
		for _, k := range c.required {
			if _, ok := env[k]; !ok {
				t.Errorf("%s: %s gayab", c.file, k)
			}
		}
	}
}

// Example jaisa ka taisa production config: switches theek parse hon, aur khaali DATABASE_URL par
// server start na ho (khaali example galti se chal na jaaye).
func TestDeployAPIEnvExampleNeedsSecrets(t *testing.T) {
	env := parseEnvExample(t, "api.env.example")
	_, err := config.FromLookup(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("khaali example par DATABASE_URL wali error chahiye, mili: %v", err)
	}
}

func TestDeployFiles(t *testing.T) {
	lf := []string{"install.sh", "rollback.sh", "probe.sh", "smoke-test.sh", "api.env.example",
		"sync.env.example", "allotment.env.example", "nginx/ipolagao-api.conf", "nginx/ipolagao-api.http.conf",
		"systemd/ipo-api.service", "systemd/ipo-sync.service", "systemd/ipo-sync.timer",
		"systemd/ipo-allotment.service", "systemd/ipo-allotment.timer"}
	for _, f := range lf {
		if strings.Contains(readDeploy(t, f), "\r") {
			t.Errorf("%s me CRLF: Linux par tootega (.gitattributes)", f)
		}
	}

	for _, u := range []string{"ipo-api.service", "ipo-sync.service", "ipo-allotment.service"} {
		s := readDeploy(t, "systemd/"+u)
		for _, want := range []string{"User=ipokasauti", "NoNewPrivileges=true", "ProtectSystem=strict",
			"ProtectHome=true", "PrivateTmp=true", "ReadWritePaths=/var/lib/ipo-kasauti",
			"WorkingDirectory=/var/lib/ipo-kasauti", "EnvironmentFile=/etc/ipo-kasauti/"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: %q nahi", u, want)
			}
		}
	}
	if s := readDeploy(t, "systemd/ipo-sync.service"); !strings.Contains(s, "sync --yes --skip-subscription") ||
		!strings.Contains(s, "Type=oneshot") {
		t.Error("ipo-sync.service: oneshot + --yes --skip-subscription chahiye")
	}
	for _, tm := range []string{"ipo-sync.timer", "ipo-allotment.timer"} {
		s := readDeploy(t, "systemd/"+tm)
		if !strings.Contains(s, "Persistent=true") {
			t.Errorf("%s: Persistent=true nahi", tm)
		}
		for _, line := range strings.Split(s, "\n") {
			if strings.HasPrefix(line, "OnCalendar=") && !strings.HasSuffix(line, " Asia/Kolkata") {
				t.Errorf("%s: %q IST me nahi", tm, line)
			}
		}
	}
	if s := readDeploy(t, "systemd/ipo-api.service"); !strings.Contains(s, "TimeoutStopSec=90") {
		t.Error("ipo-api.service: TimeoutStopSec=90 (queue sender ki chalti NSE call)")
	}

	// Nginx: sirf hamara host, 8000 par, log me query string nahi.
	queryVars := regexp.MustCompile(`\$(request|request_uri|args|query_string|arg_\w+|http_authorization|http_cookie)\b`)
	for _, f := range []string{"nginx/ipolagao-api.conf", "nginx/ipolagao-api.http.conf"} {
		s := readDeploy(t, f)
		for _, want := range []string{"server_name api.ipolagao.com;", "proxy_pass http://127.0.0.1:8000;",
			"client_max_body_size", "X-Forwarded-For", "X-Forwarded-Proto", "access_log /var/log/nginx/ipolagao-api.access.log ipolagao_api;",
			"X-Content-Type-Options"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: %q nahi", f, want)
			}
		}
		for _, line := range strings.Split(s, "\n") {
			l := strings.TrimSpace(line)
			if strings.HasPrefix(l, "log_format") || strings.HasPrefix(l, "'") {
				if m := queryVars.FindString(l); m != "" {
					t.Errorf("%s: log_format me %s (query string/token log hoga)", f, m)
				}
			}
			if strings.HasPrefix(l, "listen") && strings.Contains(l, "http2") {
				t.Errorf("%s: http2 doosri sites ke 443 socket par bhi lag jaata", f)
			}
		}
	}

	// install.sh: ufw/caddy nahi, nginx restart nahi, reload se pehle nginx -t, confirm.
	inst := readDeploy(t, "install.sh")
	for _, bad := range []string{"ufw ", "caddy", "restart nginx", "nginx -s", "enable --now ipo-sync.timer >", "enable --now ipo-allotment.timer >"} {
		if strings.Contains(strings.ToLower(inst), bad) {
			t.Errorf("install.sh me %q", bad)
		}
	}
	test, reload := strings.Index(inst, "if nginx -t; then"), strings.Index(inst, "systemctl reload nginx")
	if test < 0 || reload < test {
		t.Error("install.sh: reload se pehle nginx -t chahiye")
	}
	// Har badlaav (systemctl/install/ln/useradd) kisi confirm ke baad hi: badlaav wale hisse me har
	// "if need_...; then" block ki pehli line confirm ho.
	apply := inst[strings.Index(inst, "# ---------------------------------------------------------------- badlaav"):]
	for _, line := range strings.Split(apply, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "if [ \"$need_") || strings.HasPrefix(l, "if [ \"$NGINX_TOUCH\"") {
			next := strings.TrimSpace(strings.SplitN(apply[strings.Index(apply, line)+len(line)+1:], "\n", 2)[0])
			if !strings.HasPrefix(next, "confirm ") {
				t.Errorf("install.sh: %q ke baad confirm nahi", l)
			}
		}
	}
	// rollback.sh: --yes (update.ps1 ka apne-aap rollback), bina --yes par sawaal.
	rb := readDeploy(t, "rollback.sh")
	for _, want := range []string{"--yes) YES=1", `if [ "$YES" -eq 0 ]; then`, "</dev/tty", "systemctl restart ipo-api.service"} {
		if !strings.Contains(rb, want) {
			t.Errorf("rollback.sh: %q nahi", want)
		}
	}

	// update.ps1: kram (git -> migration sawaal -> build -> scp -> install -> smoke -> rollback); NSE,
	// env files aur force kuch nahi.
	up := readDeploy(t, "update.ps1")
	// Help comment me bhi ye shabd hain: isliye code ki asli lines se milao.
	order := []string{"git status --porcelain", "git rev-parse origin/main", "Read-Host \"Nayi migration",
		`(Join-Path $PSScriptRoot "build.ps1")`, "scp -q", "sha256sum --quiet", "sudo bash deploy/install.sh",
		"if (Invoke-Smoke)", "rollback.sh $($prev.Version) --yes"}
	if !strings.Contains(up, "smoke-test.sh $BaseUrl") {
		t.Error("update.ps1: smoke-test.sh $BaseUrl nahi")
	}
	last := -1
	for _, want := range order {
		i := strings.Index(up, want)
		if i < 0 || i < last {
			t.Errorf("update.ps1: %q nahi ya galat kram me", want)
		}
		last = i
	}
	for _, bad := range []string{"eipo-probe", "probe.sh", "enable --now", "api.env", "--force"} {
		if strings.Contains(up, bad) {
			t.Errorf("update.ps1 me %q (NSE / env / git push update ka kaam nahi)", bad)
		}
	}

	for _, want := range []string{"--dry-run", "'yes'", "sport = :$API_PORT", "/etc/nginx/sites-available/", "install -m 600",
		`[ -f "$ETC/$e.env" ] || install -m 600`, `die "bundle linux/${ARCH:-amd64} ka hai`} {
		if !strings.Contains(inst, want) {
			t.Errorf("install.sh: %q nahi", want)
		}
	}
}
