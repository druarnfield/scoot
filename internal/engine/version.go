package engine

// version is stamped at build from the git tag:
//
//	-ldflags "-X github.com/druarnfield/scoot/internal/engine.version=1.2.3"
var version = DevVersion

// DevVersion is what a build with no stamped version reports.
const DevVersion = "dev"

// Version is the engine version: semver, or "dev" for an unstamped build.
func Version() string { return version }

// DevBuild reports whether the build has no stamped version.
func DevBuild() bool { return version == DevVersion }

// Versions is what `scoot --version` prints.
type Versions struct {
	Engine     string             `json:"engine"`
	DuckDB     string             `json:"duckdb"`
	Extensions []ExtensionVersion `json:"extensions"`
}

// ExtensionVersion is one extension and its version.
type ExtensionVersion struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
