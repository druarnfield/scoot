package project_test

import (
	"strings"
	"testing"
)

// The records keep a project's name in an nvarchar(128) column, which counts
// UTF-16 code units: a longer name stopped a run with SQL Server's own error.
// A character outside the basic plane, such as an emoji, counts as two.
func TestAProjectNameLongerThanTheRecordsHoldIsRefused(t *testing.T) {
	named := func(name string) files {
		return validProject().replace(t, projectPath, "name: finance_dw", "name: "+name)
	}
	for what, name := range map[string]string{
		"128 letters":                           strings.Repeat("n", 128),
		"128 letters of two bytes in UTF-8":     strings.Repeat("é", 128),
		"64 characters outside the plane":       strings.Repeat("😀", 64),
		"126 letters and one outside the plane": strings.Repeat("n", 126) + "😀",
	} {
		if loaded := load(t, named(name)); len(loaded.Problems) != 0 {
			t.Errorf("%s: problems:%s\nwant none", what, show(loaded.Problems))
		}
	}
	for name, found := range map[string]string{
		strings.Repeat("n", 129):       "129",
		strings.Repeat("😀", 65):        "130",
		strings.Repeat("n", 127) + "😀": "129",
	} {
		const rule = ":1: name: at most 128 characters are allowed, found "
		wantProblems(t, load(t, named(name)), projectPath+rule+found+" as SQL Server counts them")
	}
}
