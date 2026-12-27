package cli_test

// What plan prints of a pipeline of an s3 source (file sources spec #394,
// section 17; issue #423): its data files are fetched, as an sftp source's
// are, and a settling time is warned of with its code.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestPlanSaysAnS3SourcesFilesWereFetched(t *testing.T) {
	result := filePlan()
	p := &result.Pipelines[0]
	p.Source, p.SourceType, p.Files.Fetched = "archive", "s3", engine.PlanFetched{Files: 1, Bytes: 4096, Hashed: 1}
	p.Warnings = append(p.Warnings, engine.Warning{Code: engine.WarnSettledForNoEffect,
		Message: "on the s3 source archive, settled_for only delays the load: an object a bucket lists is finished"})
	r := planCommand(planEngine{result: result}, nil)
	header, _, _ := strings.Cut(r.stdout, "\n\n")
	if want := "1 data file (4,096 bytes) was fetched to see whether it changed"; !strings.Contains(header, want) {
		t.Errorf("the header of a plan of an s3 source does not say %q:\n%s", want, header)
	}
	if !strings.Contains(r.stdout, "no row of a data file was read into a table") {
		t.Errorf("the plan of an s3 source lost a file pipeline's promise:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "settled_for only delays the load") {
		t.Errorf("the plan does not show the warning of a settling time:\n%s", r.stdout)
	}
}
