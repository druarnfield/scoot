package internal_test

// What is pinned where (step 1 spec, section 16, "Pins" and "Moving to a new
// DuckDB version").

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The driver's require line, on its own or inside a require block: go mod
// tidy groups it with the module's other direct dependencies.
var driverLine = regexp.MustCompile(`(?m)^(?:require |\t)github\.com/duckdb/duckdb-go/v2 v2\.(\d+)\.\d+$`)

// TestDuckDBIsPinnedOnlyByTheDriverLine reads the DuckDB version out of the
// driver's version in go.mod (v2.20001.0 is DuckDB 2.0.1) and fails if
// anything a build reads spells it a second time. Documents and tests may
// name the version; they do not choose it.
func TestDuckDBIsPinnedOnlyByTheDriverLine(t *testing.T) {
	for _, problem := range secondDuckDBPins(t, "..") {
		t.Error(problem)
	}
}

// secondDuckDBPins says which lines of the checkout at root spell the DuckDB
// version its go.mod pins.
func secondDuckDBPins(t *testing.T, root string) (problems []string) {
	t.Helper()
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	m := driverLine.FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod has no require line for the DuckDB driver")
	}
	encoded, _ := strconv.Atoi(string(m[1]))
	version := fmt.Sprintf("%d.%d.%d", encoded/10000, encoded/100%100, encoded%100)
	pins := []string{version, string(m[1])}

	for _, rel := range trackedFiles(t, root) {
		// docs are documents; testdata is the tests', whose recorded values may
		// hold the digits of a version by chance; and third_party is the changed
		// drivers, other people's code whose tables hold them too. harness is
		// skipped by the owner's ruling of 2 January 2027: its module imports
		// nothing of scoot's and cannot pin DuckDB, and one of its numbers ends in
		// the version's digits.
		if strings.HasPrefix(rel, "harness/") {
			continue
		}
		if strings.HasPrefix(rel, "docs/") || strings.HasPrefix(rel, "third_party/") || strings.Contains("/"+rel, "/testdata/") {
			continue
		}
		if rel == "go.mod" || rel == "go.sum" || strings.HasSuffix(rel, ".md") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		file := filepath.Join(root, filepath.FromSlash(rel))
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for n, line := range strings.Split(string(data), "\n") {
			for _, pin := range pins {
				if strings.Contains(line, pin) {
					problems = append(problems, fmt.Sprintf("%s:%d names DuckDB %s (%q); the driver line in go.mod is the only pin", rel, n+1, version, strings.TrimSpace(line)))
				}
			}
		}
	}
	return problems
}

// The harness's folder alone is skipped: its module imports nothing of scoot's
// and cannot pin DuckDB, and a number in it may hold the version's digits by
// chance. A file outside it is read, whatever its name.
func TestASecondDuckDBPinIsNotLookedForInTheHarness(t *testing.T) {
	const byChance, pin = "const ticks = 25920001\n", "duckdb 2.0.1\n"
	root := madeUpCheckout(t, map[string]string{
		"go.mod":                            "require github.com/duckdb/duckdb-go/v2 v2.20001.0\n",
		"harness/ssas-documents/values.go":  byChance,
		"harness/ssas-documents/version.go": pin,
		"harness.go":                        pin,
		"harness-tools/run.sh":              pin,
		"internal/harness/values.go":        byChance,
		"internal/xmla/values.go":           byChance,
	}, nil)

	var got []string
	for _, problem := range secondDuckDBPins(t, root) {
		where, _, _ := strings.Cut(problem, " ")
		got = append(got, where)
	}
	want := []string{"harness-tools/run.sh:1", "harness.go:1", "internal/harness/values.go:1", "internal/xmla/values.go:1"}
	if !slices.Equal(got, want) {
		t.Errorf("the second pins:\n got %q\nwant %q", got, want)
	}
}

// TestDependabotCoversEverythingButTheDuckDBDriver reads .github/dependabot.yml
// as text: the three things it must watch, and the one it must leave alone.
func TestDependabotCoversEverythingButTheDuckDBDriver(t *testing.T) {
	data, err := os.ReadFile("../.github/dependabot.yml")
	if err != nil {
		t.Fatal(err)
	}
	// Each "- package-ecosystem:" entry, keyed by ecosystem.
	entries := map[string]string{}
	for _, entry := range strings.Split(string(data), "- package-ecosystem:")[1:] {
		name, rest, _ := strings.Cut(entry, "\n")
		entries[strings.Trim(strings.TrimSpace(name), `"`)] = rest
	}
	// The docker entry reads the Dockerfile's two FROM lines: the builder and
	// the runtime base.
	for _, ecosystem := range []string{"gomod", "docker"} {
		entry, ok := entries[ecosystem]
		if !ok {
			t.Errorf("no %s entry", ecosystem)
		} else if !strings.Contains(entry, `directory: "/"`) {
			t.Errorf("the %s entry does not watch the repository root", ecosystem)
		}
	}
	ignored := regexp.MustCompile(`(?s)ignore:.*- dependency-name: "github\.com/duckdb/duckdb-go/v2"`)
	if !ignored.MatchString(entries["gomod"]) {
		t.Error("the gomod entry does not ignore the DuckDB driver")
	}
	// go-ora is held in third_party/ with scoot's changes and moves by hand
	// (Go drivers spec #209, section 6).
	if !regexp.MustCompile(`(?s)ignore:.*- dependency-name: "github\.com/sijms/go-ora/v3"`).MatchString(entries["gomod"]) {
		t.Error("the gomod entry does not ignore go-ora")
	}
	// go-mssqldb is held there too.
	if !regexp.MustCompile(`(?s)ignore:.*- dependency-name: "github\.com/microsoft/go-mssqldb"`).MatchString(entries["gomod"]) {
		t.Error("the gomod entry does not ignore go-mssqldb")
	}
	dockerfile, err := os.ReadFile("../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"FROM almalinux:9@sha256:", "FROM gcr.io/distroless/cc-debian12:nonroot@sha256:"} {
		if !strings.Contains(string(dockerfile), from) {
			t.Errorf("the Dockerfile has no %q line for Dependabot to update", from)
		}
	}
	// A newer Enterprise Linux would raise the Linux binary's floor (ADR 0013).
	if !regexp.MustCompile(`(?s)ignore:.*- dependency-name: "almalinux"\s+update-types: \["version-update:semver-major"\]`).MatchString(entries["docker"]) {
		t.Error("the docker entry does not hold the builder at Enterprise Linux 9")
	}
}

// TestGoIsPinnedByVersionAndHash holds the Go that builds both binaries: the
// Dockerfile names its version and the hash of its Linux archive, and the
// Windows build takes the version from there (Go drivers spec #209, change R).
func TestGoIsPinnedByVersionAndHash(t *testing.T) {
	dockerfile, err := os.ReadFile(filepath.Join("..", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^ARG GO_VERSION=(\d+\.\d+)\.\d+$`).FindSubmatch(dockerfile)
	if version == nil {
		t.Fatal("the Dockerfile pins no Go version")
	}
	if !regexp.MustCompile(`(?m)^ARG GO_SHA256=[0-9a-f]{64}$`).Match(dockerfile) {
		t.Error("the Dockerfile pins no hash of the Go archive")
	}
	mod, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^go ` + regexp.QuoteMeta(string(version[1])) + `(\.\d+)?$`).Match(mod) {
		t.Errorf("go.mod is not of the Go %s that the Dockerfile pins", version[1])
	}
	action, err := os.ReadFile(filepath.Join("..", ".github", "actions", "windows", "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(action), "s/^ARG GO_VERSION=//p' Dockerfile") {
		t.Error("the Windows build does not take its Go version from the Dockerfile")
	}
}

// ntlmLine is the require line of the one module the XMLA client imports.
var ntlmLine = regexp.MustCompile(`(?m)^(?:require |\t)github\.com/Azure/go-ntlmssp (\S+)$`)

// TestTheNTLMModuleIsPinnedToTheCommitThatExportsTheSessionKey holds
// Azure/go-ntlmssp at the commit on its untagged main where
// AuthenticateMessageOptions.ExportedSessionKey lives: the seal is keyed from
// it (SSAS source spec #123, section 14, "Dependency"). Moving the pin is a
// deliberate edit here; a tagged release that has the field would replace it.
func TestTheNTLMModuleIsPinnedToTheCommitThatExportsTheSessionKey(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	m := ntlmLine.FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod has no direct require line for github.com/Azure/go-ntlmssp")
	}
	const commit = "5846b35b583b"
	if got := string(m[1]); !strings.HasSuffix(got, "-"+commit) {
		t.Errorf("go.mod requires go-ntlmssp %s; it is pinned to commit %s", got, commit)
	}
}

// TestGoMSSQLDBIsScootsChangedCopyOfTheRelease holds go-mssqldb at the release
// scoot's changes are made to, and the build to the directory that carries
// them (ADR 0019). What the directory holds is the rebuild check's to say.
func TestGoMSSQLDBIsScootsChangedCopyOfTheRelease(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^(?:require |\t)github\.com/microsoft/go-mssqldb v1\.12\.0$`).Match(mod) {
		t.Error("go.mod has no direct require line for github.com/microsoft/go-mssqldb v1.12.0")
	}
	if !regexp.MustCompile(`(?m)^(?:replace |\t)github\.com/microsoft/go-mssqldb => \./third_party/go-mssqldb$`).Match(mod) {
		t.Error("go.mod does not replace github.com/microsoft/go-mssqldb with ./third_party/go-mssqldb")
	}
	manifest, err := os.ReadFile(filepath.Join("..", "third_party", "go-mssqldb.manifest"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^version v1\.12\.0$`).Match(manifest) {
		t.Error("third_party/go-mssqldb.manifest is not of the version go.mod requires, v1.12.0")
	}
}

// TestTheChangedDriversAreCheckedOutByteForByte asks git how it treats the
// files of third_party/: never as text, so no checkout, on Windows or
// anywhere, converts a line ending and the rebuild check sees upstream's
// bytes (ADR 0019). A later .gitattributes line can override an earlier
// one, so git is asked rather than the file read.
func TestTheChangedDriversAreCheckedOutByteForByte(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	files := []string{"third_party/go-ora/driver.go", "third_party/go-ora/README.md", "third_party/go-ora.manifest",
		"third_party/go-ora.patches/0001-build-the-string-coder-error-only-when-it-is-returned.patch",
		"third_party/go-mssqldb/token.go", "third_party/go-mssqldb/README.md", "third_party/go-mssqldb.manifest",
		"third_party/go-mssqldb.patches/0001-a-raw-row-sink.patch"}
	out, err := exec.Command("git", append([]string{"-C", "..", "check-attr", "text", "--"}, files...)...).Output()
	if err != nil {
		t.Skipf("not a git checkout: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if !strings.HasSuffix(line, ": text: unset") {
			t.Errorf("git check-attr: %q; every file of third_party/ is -text in .gitattributes", line)
		}
	}
}
