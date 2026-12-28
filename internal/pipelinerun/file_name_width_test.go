package pipelinerun_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/state"
)

// The plan refuses a name longer than the list of loaded files holds, so the
// two must be the one width.
func TestThePlanRefusesANameAtTheWidthTheListHolds(t *testing.T) {
	if plan.MaxFileName != state.MaxFileName {
		t.Errorf("the plan refuses a name over %d characters and the list holds %d", plan.MaxFileName, state.MaxFileName)
	}
}
