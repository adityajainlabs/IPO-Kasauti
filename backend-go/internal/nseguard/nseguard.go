// Package nseguard: NSE login se pehle ki hifazat, jo har NSE command (eipo-probe, sync) use karta
// hai. NSE 5 galat password par account lock karta hai; hum local counter se 2 par hi ruk jaate hain.
//
//   - Counter file (.eipo_login_failures, git-ignored): har failed login ka waqt (RFC 3339).
//     Pichhle 24 ghante me 2 ya zyada = login mat karo. Successful login = file khaali.
//   - Login se pehle target dikhao (server, environment, member, masked login id).
//   - "yes" maango; bina terminal ke --yes zaroori.
package nseguard

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

const (
	FailuresFile      = ".eipo_login_failures"
	FailureWindow     = 24 * time.Hour
	MaxRecentFailures = 2
	fileMode          = 0o600
)

// RecentFailures: pichhle 24 ghante ke failed logins. Na padhi jaane wali line bhi failure maani
// jaati hai (shak ho to login mat karo). File na ho = 0.
func RecentFailures(path string, now time.Time) (int, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, line)
		if err != nil || t.After(now.Add(-FailureWindow)) {
			n++
		}
	}
	return n, sc.Err()
}

// RecordFailure: ek failed login ka waqt jodo.
func RecordFailure(path string, now time.Time) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(now.In(eipo.IST).Format(time.RFC3339) + "\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ClearFailures: file khaali (successful login ya --reset-failures).
func ClearFailures(path string) error { return os.WriteFile(path, nil, fileMode) }

// Observer: eipo client ke har login faisle par counter update. Update fail ho to chetavani.
func Observer(path string, now func() time.Time, stderr io.Writer) eipo.Option {
	return eipo.WithLoginObserver(func(ok bool) {
		var err error
		if ok {
			err = ClearFailures(path)
		} else {
			err = RecordFailure(path, now())
		}
		if err != nil {
			fmt.Fprintf(stderr, "CHETAVANI: %s update nahi hua (%v). Agla login soch-samajh kar.\n", path, err)
		}
	})
}

// AllowLogin: counter dekh kar batao ki login karna surakshit hai ya nahi. Mana ho to wajah stderr
// par. recent = pichhle 24 ghante ke failures.
func AllowLogin(path string, now time.Time, stderr io.Writer) (recent int, ok bool) {
	n, err := RecentFailures(path, now)
	if err != nil {
		fmt.Fprintf(stderr, "%s padh nahi paaye (%v): login nahi kiya\n", path, err)
		return 0, false
	}
	if n >= MaxRecentFailures {
		fmt.Fprintf(stderr, "Pichhle 24 ghante me %d failed login (%s). 5 galat login par NSE account lock "+
			"karta hai, isliye login NAHI kiya.\nCredentials NSE se pakka karo, phir --reset-failures chalao.\n",
			n, path)
		return n, false
	}
	return n, true
}

// PrintTarget: login se pehle kahan aur kis naam se. Password ya uski lambai kabhi nahi.
func PrintTarget(w io.Writer, s *config.EIPOSettings, recent int) {
	env := strings.ToUpper(s.Env)
	if env == "" {
		env = "CUSTOM (EIPO_BASE_URL)"
	}
	fmt.Fprintln(w, "NSE eIPO login:")
	fmt.Fprintf(w, "  server      %s\n", s.BaseURL)
	fmt.Fprintf(w, "  environment %s\n", env)
	fmt.Fprintf(w, "  member      %s\n", s.Credentials.Member)
	fmt.Fprintf(w, "  login id    %s\n", MaskID(s.Credentials.LoginID))
	fmt.Fprintf(w, "  pichhle 24 ghante me failed login: %d (seema %d)\n", recent, MaxRecentFailures)
}

// MaskID: pehla aur aakhri akshar, beech me ****.
func MaskID(s string) string {
	r := []rune(s)
	switch len(r) {
	case 0:
		return "****"
	case 1:
		return string(r[0]) + "****"
	}
	return string(r[0]) + "****" + string(r[len(r)-1])
}

// Confirm: --yes ho to haan. Warna terminal par "yes" maango; terminal na ho to mana.
func Confirm(stdin io.Reader, interactive, yes bool, stdout, stderr io.Writer) bool {
	if yes {
		return true
	}
	if !interactive {
		fmt.Fprintln(stderr, "Terminal interactive nahi hai: login ke liye --yes do. Login nahi kiya.")
		return false
	}
	fmt.Fprint(stdout, "Login karein? (yes/no): ")
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(line), "yes") {
		fmt.Fprintln(stdout, "Login nahi kiya.")
		return false
	}
	return true
}

// IsTerminal: f ek interactive terminal hai?
func IsTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Gate: lambi chalne wali process (API) ke liye: har eipo login se pehle counter jaancho, prompt
// nahi. 24 ghante me 2 failed = login nahi.
func Gate(path string, now func() time.Time) eipo.Option {
	return eipo.WithLoginGate(func() error {
		n, err := RecentFailures(path, now())
		if err != nil {
			return errors.New("failure counter padh nahi paaye")
		}
		if n >= MaxRecentFailures {
			return fmt.Errorf("pichhle 24 ghante me %d failed login", n)
		}
		return nil
	})
}
