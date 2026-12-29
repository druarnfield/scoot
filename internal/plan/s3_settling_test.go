package plan_test

// A settling time on an s3 source (file sources spec #394, sections 5 and
// 17; issue #423): a listed object is finished, so the wait proves nothing
// and only delays the load. Plan and run say so.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

func TestASettlingTimeOnAnS3SourceOnlyDelaysTheLoad(t *testing.T) {
	warned := func(in plan.Input) []string {
		var out []string
		for _, w := range plan.Decide(in).Warnings {
			if w.Code == engine.WarnSettledForNoEffect {
				out = append(out, w.Message)
			}
		}
		return out
	}
	for name, tc := range map[string]struct {
		kind    string
		settles bool
		young   []int
		want    bool
	}{
		"an s3 source with a settling time":                          {project.SourceS3, true, nil, true},
		"and with every new file still settling, so nothing to read": {project.SourceS3, true, []int{3, 4}, true},
		"an s3 source with none":                                     {project.SourceS3, false, nil, false},
		"an sftp source with one, where a file may be half written":  {project.SourceSFTP, true, nil, false},
		"a local source with one":                                    {project.SourceLocal, true, nil, false},
	} {
		in := dailyOrders()
		in.Source.Type = tc.kind
		// No loaded file has changed, which would stop an append.
		in.Source.Files.Matching[2].Size, in.Source.Files.Matching[2].SHA256 = 300, "cc"
		if tc.settles {
			young(&in, tc.young...)
		}
		got := warned(in)
		switch {
		case tc.want && len(got) != 1:
			t.Errorf("%s: %d warnings of settled_for_no_effect, want 1: %v", name, len(got), got)
		case tc.want && !strings.Contains(got[0], "settled_for only delays the load: an object a bucket lists is finished"):
			t.Errorf("%s: the warning says %q", name, got[0])
		case !tc.want && len(got) != 0:
			t.Errorf("%s: warned %v, want no such warning", name, got)
		}
	}
}
