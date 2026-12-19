package internal_test

// What is pinned where (step 1 spec, section 16, "Pins" and "Moving to a new
// DuckDB version").

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
	root := ".."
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

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		name := d.Name()
		if d.IsDir() {
			// .cache holds installed extensions; docs are documents; and
			// testdata is the tests', whose recorded values may hold the
			// digits of a version by chance.
			if rel == ".git" || rel == ".cache" || rel == "docs" || name == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "go.mod" || rel == "go.sum" || strings.HasSuffix(name, ".md") || strings.HasSuffix(name, "_test.go") || !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(data), "\n") {
			for _, pin := range pins {
				if strings.Contains(line, pin) {
					t.Errorf("%s:%d names DuckDB %s (%q); the driver line in go.mod is the only pin", rel, n+1, version, strings.TrimSpace(line))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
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
	// The docker entry reads the Dockerfile's two FROM lines: the Go
	// toolchain image and the runtime base.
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
	dockerfile, err := os.ReadFile("../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"FROM golang:", "FROM gcr.io/distroless/cc-debian12:nonroot@sha256:"} {
		if !strings.Contains(string(dockerfile), from) {
			t.Errorf("the Dockerfile has no %q line for Dependabot to update", from)
		}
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
