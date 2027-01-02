package internal_test

import (
	"encoding/json"
	"regexp"
	"testing"
)

// Two things of the SSAS runner use ADOMD.NET, Microsoft's .NET driver: the
// live suite, which is compared with it, and the read floor, which is timed
// beside it. Both are to be the one version, so that what the one establishes
// of the driver is true of what the other times.
func TestTheSSASRunnerHasOneVersionOfTheDotNETDriver(t *testing.T) {
	first := func(file, pattern string) string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(readDoc(t, file))
		if m == nil {
			t.Fatalf("%s: no version is pinned as %s", file, pattern)
		}
		return m[1]
	}
	const program = "internal/tools/ssasfloor/adomdread/"
	suite := first("scripts/ssas-runner/setup.ps1", `(?m)^\$version = '([0-9.]+)'$`)
	floor := first(program+"adomdread.csproj", `Include="Microsoft\.AnalysisServices\.AdomdClient" Version="\[([0-9.]+)\]"`)
	if floor != suite {
		t.Errorf("the floor's driver is ADOMD.NET %s and the live suite's %s: move adomdread.csproj and setup.ps1 together", floor, suite)
	}

	var lock struct {
		Dependencies map[string]map[string]struct {
			Resolved string `json:"resolved"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(readDoc(t, program+"packages.lock.json")), &lock); err != nil {
		t.Fatal(err)
	}
	if got := lock.Dependencies["net8.0"]["Microsoft.AnalysisServices.AdomdClient"].Resolved; got != floor {
		t.Errorf("packages.lock.json has ADOMD.NET %q, and adomdread.csproj %s", got, floor)
	}
}
