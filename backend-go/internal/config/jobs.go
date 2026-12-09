package config

import "errors"

// JobsSettings: NSE sync aur allotment, API process ke andar (ek hi eIPO session).
type JobsSettings struct {
	Enabled bool
	// SyncDatabaseURL: sync ka likhne wala DB (SYNC_DATABASE_URL, cmd/sync jaisa). Sirf Enabled par.
	SyncDatabaseURL *Secret
}

// loadJobs: JOBS_ENABLED=true ko API ka live eIPO client (APPLY_ENABLED=true, APPLY_DRY_RUN=false)
// aur SYNC_DATABASE_URL chahiye. Doosra client/login kabhi nahi banta.
func (s *Settings) loadJobs(get func(string) string) error {
	on, err := boolVar(get("JOBS_ENABLED"), false, "JOBS_ENABLED")
	if err != nil {
		return err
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
	s.Jobs = JobsSettings{Enabled: true, SyncDatabaseURL: &Secret{u}}
	return nil
}
