//go:build !scoot_stagepoints

package engine_test

import (
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// A build without the tag scoot_stagepoints, which is every released build,
// has no stage point: the option holds nothing a caller could set.
func TestAReleasedBuildHasNoStagePoints(t *testing.T) {
	if n := reflect.TypeOf(engine.Options{}.StagePoints).NumField(); n != 0 {
		t.Errorf("the stage points option has %d fields in a build without the tag, want none", n)
	}
}
