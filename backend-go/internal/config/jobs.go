package config

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// JobTime: IST me ek waqt (roz).
type JobTime struct{ Hour, Min int }

// JobsSettings: NSE sync aur allotment, API process ke andar (ek hi eIPO session).
type JobsSettings struct {
	Enabled bool
	// SyncDatabaseURL: sync ka likhne wala DB (SYNC_DATABASE_URL, cmd/sync jaisa). Sirf Enabled par.
	SyncDatabaseURL *Secret
	// SyncAt / AllotmentAt: JOBS_SYNC_AT / JOBS_ALLOTMENT_AT ("09:00,18:00", IST, roz). Khaali =
	// code ka default schedule (internal/jobs).
	SyncAt      []JobTime
	AllotmentAt []JobTime
	// ManualCooldown: JOBS_MANUAL_COOLDOWN (default 5m, 1m se 24h). Admin ke "Run now" ke do
	// runs ke beech, har job ke liye alag.
	ManualCooldown time.Duration
}

var jobTimeRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

// jobTimes: "09:00,18:00" -> kram me, bina dohrav. Khaali = nil.
func jobTimes(name, raw string) ([]JobTime, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	seen := map[JobTime]bool{}
	var out []JobTime
	for _, p := range strings.Split(raw, ",") {
		m := jobTimeRe.FindStringSubmatch(strings.TrimSpace(p))
		if m == nil {
			return nil, fmt.Errorf("%s must be IST times like 09:00,18:00 (HH:MM, 24 hour)", name)
		}
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		if t := (JobTime{h, mi}); !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if len(out) > 48 {
		return nil, fmt.Errorf("%s: at most 48 times", name)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hour*60+out[i].Min < out[j].Hour*60+out[j].Min })
	return out, nil
}

// loadJobs: JOBS_ENABLED=true ko API ka live eIPO client (APPLY_ENABLED=true, APPLY_DRY_RUN=false)
// aur SYNC_DATABASE_URL chahiye. Doosra client/login kabhi nahi banta.
func (s *Settings) loadJobs(get func(string) string) error {
	on, err := boolVar(get("JOBS_ENABLED"), false, "JOBS_ENABLED")
	if err != nil {
		return err
	}
	// Galat schedule jobs band hone par bhi pakda jaaye (baad me chalu karne par chaunkaye nahi).
	syncAt, err := jobTimes("JOBS_SYNC_AT", get("JOBS_SYNC_AT"))
	if err != nil {
		return err
	}
	allotAt, err := jobTimes("JOBS_ALLOTMENT_AT", get("JOBS_ALLOTMENT_AT"))
	if err != nil {
		return err
	}
	cooldown := 5 * time.Minute
	if v := strings.TrimSpace(get("JOBS_MANUAL_COOLDOWN")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute || d > 24*time.Hour {
			return errors.New("JOBS_MANUAL_COOLDOWN must be a duration like 5m (1m to 24h)")
		}
		cooldown = d
	}
	if !on {
		return nil
	}
	if !s.Apply.Enabled || s.Apply.DryRun || s.Apply.EIPO == nil {
		return errors.New("JOBS_ENABLED=true needs APPLY_ENABLED=true and APPLY_DRY_RUN=false (jobs use the API's eIPO session)")
	}
	raw := get("SYNC_DATABASE_URL")
	if raw == "" {
		return errors.New("JOBS_ENABLED=true needs SYNC_DATABASE_URL (sync's writer database)")
	}
	u, err := writerURL("SYNC_DATABASE_URL", raw)
	if err != nil {
		return err
	}
	s.Jobs = JobsSettings{Enabled: true, SyncDatabaseURL: &Secret{u}, SyncAt: syncAt, AllotmentAt: allotAt, ManualCooldown: cooldown}
	return nil
}
