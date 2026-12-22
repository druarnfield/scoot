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

// The pins are those of the step 1 spec, section 1.
func TestTheLockNamesEachExtensionItsVersionAndItsHash(t *testing.T) {
	want := []engine.Extension{
		{Name: "mssql", Version: "v0.3.0", SHA256: "c07b3b12782c7302aa0b8ef46c327b7f44ad1aabf6725216e66e26b5ad73b9a1"},
		{Name: "oracle_scanner", Version: "0.9.1", SHA256: "4ac112ed09942c48623325042f94abb86079c6bc1f1457ecd305353a009cf704"},
	}
	got := engine.Extensions()
	if len(got) != len(want) {
		t.Fatalf("Extensions() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Extensions()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestParseLockRefusesAMalformedLine(t *testing.T) {
	for _, text := range []string{
		"mssql v0.3.0\n",
		"mssql v0.3.0 nothex\n",
		"mssql v0.3.0 c07b3b12782c7302aa0b8ef46c327b7f44ad1aabf6725216e66e26b5ad73b9a1 extra\n",
		"mssql v0.3.0 c07b3b12782c7302aa0b8ef46c327b7f44ad1aabf6725216e66e26b5ad73b9a1\nmssql v0.3.1 c07b3b12782c7302aa0b8ef46c327b7f44ad1aabf6725216e66e26b5ad73b9a1\n",
	} {
		if _, err := engine.ParseLock([]byte(text)); err == nil {
			t.Errorf("ParseLock(%q) returned no error", text)
		}
	}
}
