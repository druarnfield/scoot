package engine_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestAnUnstampedBuildReportsDev(t *testing.T) {
	if got := engine.Version(); got != "dev" {
		t.Fatalf("Version() = %q, want %q", got, "dev")
	}
	if !engine.DevBuild() {
		t.Fatal("DevBuild() = false for an unstamped build")
	}
}
