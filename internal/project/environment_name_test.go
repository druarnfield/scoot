package project_test

import (
	"strings"
	"testing"
)

// The records keep an environment's name in an nvarchar(128) column, as they
// keep a project's: a longer name stopped a run with SQL Server's own error.
// A character outside the basic plane, such as an emoji, counts as two.
func TestAnEnvironmentNameLongerThanTheRecordsHoldIsRefused(t *testing.T) {
	named := func(name string) files {
		return validProject().
			replace(t, projectPath, "default_environment: dev", "default_environment: "+name).
			replace(t, projectPath, "  dev:\n", "  "+name+":\n")
	}
	for what, name := range map[string]string{
		"128 letters":                           strings.Repeat("e", 128),
		"128 letters of two bytes in UTF-8":     strings.Repeat("é", 128),
		"64 characters outside the plane":       strings.Repeat("😀", 64),
		"126 letters and one outside the plane": strings.Repeat("e", 126) + "😀",
	} {
		if loaded := load(t, named(name)); len(loaded.Problems) != 0 {
			t.Errorf("%s: problems:%s\nwant none", what, show(loaded.Problems))
		}
	}
	for name, found := range map[string]string{
		strings.Repeat("e", 129):       "129",
		strings.Repeat("😀", 65):        "130",
		strings.Repeat("e", 127) + "😀": "129",
	} {
		const rule = ":5: an environment's name: at most 128 characters are allowed, found "
		wantProblems(t, load(t, named(name)), projectPath+rule+found+" as SQL Server counts them")
	}
}
