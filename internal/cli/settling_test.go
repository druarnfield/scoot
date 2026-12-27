package cli_test

// What plan prints of data files still within their settling time (file
// sources spec #394, section 17; issue #411).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestPlanTextCountsTheFilesStillSettling(t *testing.T) {
	result := appendPlan()
	p := &result.Pipelines[0]
	p.Files.Matched, p.Files.Settling = 7, 2
	if r, want := planCommand(planEngine{result: result}, nil), "\n    files: 6 names listed, 7 matched, 3 left out as loaded, 2 left as still settling\n"; !strings.Contains(r.stdout, want) {
		t.Errorf("the plan lacks %q:\n%s", want, r.stdout)
	}

	// With nothing to review the note says it, and so it does where a run
	// would read nothing.
	action := engine.ActionInsert
	p.Action, p.FirstRun, p.CreatesSchema, p.Definition, p.Warnings = &action, false, false, nil, nil
	none := []engine.PlanFile{}
	for _, tc := range []struct {
		files engine.PlanFiles
		want  string
	}{
		{*p.Files, "2 of 7 matching files: 1 changed, 1 new; 3 left out as loaded; 2 left as still settling; 6 names listed\n"},
		{engine.PlanFiles{Listed: 6, Matched: 5, Loaded: 4, Settling: 1, FileSet: none}, "no new data file: of the 5 matching files 4 are loaded and 1 is still settling, and a run changes nothing; 6 names listed\n"},
		{engine.PlanFiles{Listed: 6, Matched: 3, Loaded: 1, Settling: 2, FileSet: none}, "no new data file: of the 3 matching files 1 is loaded and 2 are still settling, and a run changes nothing; 6 names listed\n"},
		{engine.PlanFiles{Listed: 6, Matched: 1, Settling: 1, FileSet: none}, "no settled data file: the 1 matching file is still settling, and a run changes nothing; 6 names listed\n"},
		{engine.PlanFiles{Listed: 6, Matched: 2, Settling: 2, FileSet: none}, "no settled data file: the 2 matching files are still settling, and a run changes nothing; 6 names listed\n"},
	} {
		p.Files = &tc.files
		if len(tc.files.FileSet) == 0 {
			p.Action = nil
		}
		if r := planCommand(planEngine{result: result}, nil); !strings.Contains(r.stdout, tc.want) || r.code != 0 {
			t.Errorf("exit %d, and the row lacks the note %q:\n%s", r.code, tc.want, r.stdout)
		}
	}
}
