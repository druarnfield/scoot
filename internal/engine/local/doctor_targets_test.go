package local_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Records that could not be read are not records of nothing: doctor says so.
// It stops nothing, so it is a warning (#392).
func TestDoctorSaysThatItCouldNotReadTheManagedTargets(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := testdb.New(t)
	source(f, "src")
	pipeline := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: dbo." + target + "\nstrategy: full\n"
	}
	srv, dir := ownDatabase(t, f, map[string]string{"kept": pipeline("kept"), "retired": pipeline("retired")})
	loadedOnce(t, f, dir, 5)
	// There is a target without a pipeline for doctor to miss.
	if err := os.Remove(filepath.Join(dir, "pipelines", "retired.yaml")); err != nil {
		t.Fatal(err)
	}
	other, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	if _, err := other.Exec(ctx, "SELECT TOP 0 * FROM _scoot.targets WITH (TABLOCKX, HOLDLOCK)"); err != nil {
		t.Fatal(err)
	}

	result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got := warningsOf(result, engine.DoctorTargetWithoutPipeline); len(got) != 0 {
		t.Errorf("target_without_pipeline warnings of records that are locked: %+v", got)
	}
	unread := warningsOf(result, engine.DoctorTargetsUnread)
	if len(unread) != 1 || unread[0].Subject != "test" || unread[0].Statement != nil {
		t.Fatalf("targets_unread warnings = %+v, want one, of the environment test, with no statement; all: %+v", unread, result.Warnings)
	}
	for _, says := range []string{"could not be read", "target_without_pipeline", "after the 5 seconds scoot waits"} {
		if !strings.Contains(unread[0].Message, says) {
			t.Errorf("the warning does not say %q: %s", says, unread[0].Message)
		}
	}
	if result.Summary.Failed != 0 || result.Summary.Warnings != len(result.Warnings) {
		t.Errorf("summary = %+v; a warning fails nothing", result.Summary)
	}
}

// Records that do not exist yet are not a failed read.
func TestDoctorSaysNothingOfTheManagedTargetsBeforeAFirstRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	_, dir := ownDatabase(t, f, map[string]string{
		"kept": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.kept\nstrategy: full\n",
	})
	result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckStateSchema, "test"); !c.OK || !strings.Contains(c.Message, "missing") {
		t.Fatalf("state_schema = %+v; want it missing", c)
	}
	if got := warningsOf(result, engine.DoctorTargetsUnread); len(got) != 0 {
		t.Errorf("targets_unread warnings before a first run: %+v", got)
	}
}
