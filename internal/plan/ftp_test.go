package plan_test

// A settling time on a source whose listing does not say how old a file is
// (file sources spec #394, sections 5, 17 and 24; issue #424): an ftp source
// whose server has no MLSD.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
)

func TestASettlingTimeBlocksWhereTheAgeOfAFileCannotBeTold(t *testing.T) {
	const why = "the server lists no time zone"
	for name, change := range map[string]func(*plan.Input){
		"a run that would read new files": func(*plan.Input) {},
		"no matching file":                func(in *plan.Input) { in.Source.Files.Matching, in.Source.Files.Matched = nil, 0 },
		"a full refresh":                  func(in *plan.Input) { in.FullRefresh = true },
		"no_files: ok and no file": func(in *plan.Input) {
			in.Source.Files.Matching, in.Source.Files.Matched, in.Source.Files.NoFilesOK = nil, 0, true
		},
	} {
		in := dailyOrders()
		in.Source.Files.SettledBy, in.Source.Files.AgeUnknown = settledBy, why
		change(&in)
		d := plan.Decide(in)
		if d.Block == nil || d.Block.Code != engine.BlockSettlingTimeUnknown || !strings.Contains(d.Block.Message, "the age of a data file on the source "+in.Source.Name+" cannot be told: "+why) {
			t.Errorf("%s: the block is %+v, want settling_time_unknown with why", name, d.Block)
		}
		// No file is fetched for an answer nothing would use.
		if places := in.FilesToHash(); len(places) != 0 {
			t.Errorf("%s: the files to hash are at %v, want none", name, places)
		}
	}
	// Without a settling time the ages do not matter.
	in := dailyOrders()
	in.Source.Files.AgeUnknown = why
	if d := plan.Decide(in); d.Block != nil && d.Block.Code == engine.BlockSettlingTimeUnknown {
		t.Errorf("a pipeline with no settling time is blocked: %+v", d.Block)
	}
}
