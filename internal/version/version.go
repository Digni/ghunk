// Package version exposes the CLI version, overridable at build time via
// -ldflags "-X github.com/digni/ghunk/internal/version.Version=x.y.z".
package version

// Version is the semantic version reported by `hunk --version`.
var Version = "0.1.0-dev"

// SessionAPIVersion and SessionDaemonVersion gate broker compatibility.
const (
	SessionAPIVersion    = 1
	SessionDaemonVersion = 3
	RegistrationVersion  = 2
)

// Resolve returns the active CLI version string.
func Resolve() string { return Version }
