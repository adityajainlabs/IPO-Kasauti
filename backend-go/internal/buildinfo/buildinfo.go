// Package buildinfo: binary ka version aur git commit. deploy/build.ps1 ldflags se bharta hai:
//
//	-X github.com/adityajainlabs/ipo-kasauti/backend-go/internal/buildinfo.Version=<v>
//	-X github.com/adityajainlabs/ipo-kasauti/backend-go/internal/buildinfo.Commit=<sha>
package buildinfo

var (
	// Version: release ka naam (jaise 20261208-1530-719393b). go run / go test me "dev".
	Version = "dev"
	// Commit: poora git commit hash. Bina ldflags "unknown".
	Commit = "unknown"
)
