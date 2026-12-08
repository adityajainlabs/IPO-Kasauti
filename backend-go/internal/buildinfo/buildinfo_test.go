package buildinfo

import "testing"

func TestDefaults(t *testing.T) {
	// Bina ldflags ke yahi; build.ps1 inhe badalta hai.
	if Version != "dev" || Commit != "unknown" {
		t.Fatalf("defaults: %q %q", Version, Commit)
	}
}
