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

// releases is where every release is published; its tag is the engine
// version with a "v" in front.
const releases = "https://github.com/druarnfield/scoot/releases/tag/v"

// VersionsDiffer is why an engine refuses a project written for another
// version, and where the release that runs the project is. running is how the
// caller names this engine.
func VersionsDiffer(written, running string) string {
	return "the project is written for engine " + written + " and this is " + running +
		"; they must be equal exactly. Release " + written + ", as an image and as binaries, is at " + releases + written
}

// Versions is what `scoot --version` prints.
type Versions struct {
	Engine string `json:"engine"`
	DuckDB string `json:"duckdb"`
}
