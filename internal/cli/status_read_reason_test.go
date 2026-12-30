package cli_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// A merge over data files that found no list of loaded files shows that as
// the reason for its read, in the text and in the JSON (#463).
func TestStatusShowsThatAMergeFoundNoListOfLoadedFiles(t *testing.T) {
	h := oneRun()
	p := &h.Pipelines[1]
	p.ReadFrom, p.ReadTo, p.ReadReason, p.NotRecorded = nil, nil, ptr(engine.ReadLoadedFilesMissing), []string{}
	text := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
	if want := "\n    read from: every row\n    reason for the read: loaded_files_missing\n"; !strings.Contains(text.stdout, want) {
		t.Errorf("no lines %q in:\n%s", want, text.stdout)
	}
	json := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID, "--format", "json")
	if want := `"read_reason":"loaded_files_missing"`; !strings.Contains(strings.ReplaceAll(json.stdout, `": "`, `":"`), want) {
		t.Errorf("no %s in:\n%s", want, json.stdout)
	}
}
