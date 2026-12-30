package version

// Version is overridden at build time via:
//
//	-ldflags "-X github.com/jackofallops/poe2-trade/internal/version.Version=0.1.0"
var Version = "0.1.0-dev"

// UserAgent returns a GGG-friendly User-Agent string with the current version.
func UserAgent() string {
	return "poe2-trade/" + Version + " (https://github.com/jackofallops/poe2-trade)"
}
