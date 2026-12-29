package cli_test

// What a plan prints of a pipeline that reads an ftp source (file sources
// spec #394, section 17; issue #424).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// Its data files are fetched, as those of an sftp source are.
func TestPlanOfAnFTPSource(t *testing.T) {
	result := filePlan()
	p := &result.Pipelines[0]
	p.Source, p.SourceType, p.Files.Fetched = "drop", "ftp", engine.PlanFetched{Files: 1, Bytes: 4096, Hashed: 1}
	r := planCommand(planEngine{result: result}, nil)
	if want := "1 data file (4,096 bytes) was fetched to see whether it changed: a plan reads no row"; !strings.Contains(r.stdout, want) {
		t.Errorf("the plan does not say %q:\n%s", want, r.stdout)
	}
	if !strings.Contains(r.stdout, "no row of a data file was read into a table") {
		t.Errorf("the plan lost a file pipeline's promise:\n%s", r.stdout)
	}
}
