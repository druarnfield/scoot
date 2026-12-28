package plan_test

// What a plan and a run say of loaded files that hold no row now, under a
// group replace that also groups by a column of the data (file sources spec
// #394, section 15).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
)

func TestAPlanLooksForARowInTheChangedFilesThatGaveOne(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*plan.Input)
		want   string
	}{
		"a changed file":                      {func(*plan.Input) {}, "in/day-3.csv"},
		"one that never gave a row is not":    {func(in *plan.Input) { gave(in, "in/day-3.csv", 0, false) }, ""},
		"an accepted one may stand for rows":  {func(in *plan.Input) { gave(in, "in/day-3.csv", 0, true) }, "in/day-3.csv"},
		"not under a full refresh":            {func(in *plan.Input) { in.FullRefresh = true }, ""},
		"not where a file could not be read":  {func(in *plan.Input) { in.Source.Files.Unhashed = "it is locked" }, ""},
		"not where the target has no list":    {func(in *plan.Input) { in.Source.Files.List = nil }, ""},
		"nor under any other strategy: merge": {func(in *plan.Input) { in.Strategy = "merge" }, ""},
	} {
		in := weeklyOrders()
		tc.change(&in)
		if got := strings.Join(in.MayBeEmptied(), " "); got != tc.want {
			t.Errorf("%s: it looks into %q, want %q", name, got, tc.want)
		}
	}
}

func gave(in *plan.Input, name string, rows int64, accepted bool) {
	file := in.Source.Files.List[name]
	file.Rows, file.Accepted = rows, accepted
	in.Source.Files.List[name] = file
}

func TestTheWarningOfLoadedFilesThatHoldNoRowNow(t *testing.T) {
	in := weeklyOrders()
	in.Source.Files.Empty = []string{"in/day-3.csv"}
	const one = "1 loaded file holds no row now: in/day-3.csv; orders groups by order_no, and not every one of those comes from the file's name, " +
		"so scoot cannot tell which groups the rows of its old bytes are in: they may remain in dw.stg.orders, and --full-refresh takes them out where a matching file still holds a row, and fails on an empty extract where none does"
	if d := plan.Decide(in); len(d.Warnings) != 1 || d.Warnings[0].Code != engine.WarnLoadedFilesEmpty || d.Warnings[0].Message != one {
		t.Errorf("the warning is\n  %+v\nwant\n  %s", d.Warnings, one)
	}
	in.Protected = true
	w := in.LoadedFilesEmpty([]string{"in/day-3.csv", "in/day-4.csv"})
	if len(w) != 1 || !strings.HasPrefix(w[0].Message, "2 loaded files hold no row now: in/day-3.csv, in/day-4.csv; ") ||
		!strings.Contains(w[0].Message, "their old bytes") || !strings.HasSuffix(w[0].Message, "once protected is taken out of the pipeline, where a matching file still holds a row: it fails on an empty extract where none does") {
		t.Errorf("the warning of two files of a protected pipeline is %+v", w)
	}
}
