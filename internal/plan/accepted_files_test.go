package plan_test

// Accepted files as a decision treats them (file sources spec #394, sections
// 15, 17 and 21; issue #409).

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

func TestAnAcceptedFileIsLeftOutAsALoadedFileIsAndCountedWhereEveryFileIsRead(t *testing.T) {
	accepting := func() plan.Input {
		in := dailyOrders()
		in.Source.Files.Matching[2].SHA256 = "cc" // no file changed
		for _, name := range []string{"in/day-1.csv", "in/day-2.csv"} {
			file := in.Source.Files.List[name]
			file.Accepted, file.Rows = true, 0
			in.Source.Files.List[name] = file
		}
		return in
	}
	d := plan.Decide(accepting())
	if got, want := set(d.Files), "reads [day-4.csv new, day-5.csv new]; 3 loaded, relisted [day-2.csv, day-3.csv]; hashed 2 (533 bytes); replaces false"; got != want {
		t.Errorf("the file set of an append is\n  %s\nwant\n  %s", got, want)
	}
	if len(d.Warnings) != 0 {
		t.Errorf("an append that reads no accepted file warns %+v", d.Warnings)
	}
	changed := accepting()
	changed.Source.Files.Matching[1].SHA256 = "bb-corrected"
	if d := plan.Decide(changed); d.Block == nil || d.Block.Code != engine.BlockChangedFile || !strings.Contains(d.Block.Message, "in/day-2.csv") {
		t.Errorf("an accepted file with other bytes: %+v; want it to block an append as a changed file", d.Block)
	}

	full, refresh := accepting(), accepting()
	full.Strategy, full.Target.Strategy = project.StrategyFull, project.StrategyFull
	refresh.FullRefresh = true
	for name, in := range map[string]plan.Input{"full": full, "a full refresh": refresh} {
		for i := range in.Source.Files.Matching {
			in.Source.Files.Matching[i].SHA256 = "" // none was hashed
		}
		delete(in.Source.Files.List, "in/day-0.csv") // which is gone, and warned of
		d := plan.Decide(in)
		if got, want := set(d.Files), "reads [day-1.csv accepted, day-2.csv accepted, day-3.csv new, day-4.csv new, day-5.csv new]; 0 loaded, relisted []; hashed 0 (0 bytes); replaces true"; got != want {
			t.Errorf("%s: the file set is\n  %s\nwant\n  %s", name, got, want)
		}
		if said := fmt.Sprint(d.Warnings); len(d.Warnings) != 1 || d.Warnings[0].Code != engine.WarnAcceptedFilesRead || !strings.Contains(said, "2 accepted files") || !strings.Contains(said, "in/day-1.csv, in/day-2.csv") {
			t.Errorf("%s warns %s; want accepted_files_read, with the two counted and named", name, said)
		}
	}
	// A protected pipeline is skipped, and so reads none.
	refresh.Protected = true
	if d := plan.Decide(refresh); d.Skip == nil || len(d.Warnings) != 0 {
		t.Errorf("a full refresh of a protected pipeline: skip %+v, warnings %+v; want it skipped with no warning", d.Skip, d.Warnings)
	}
}
