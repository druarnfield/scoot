package local_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A run in an environment whose name is longer than the records hold failed
// at its first record, with state_unwritable and SQL Server's error 2628. The
// project is now refused before anything connects.
func TestARunInAnEnvironmentNamedTooLongForTheRecordsIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	name := strings.Repeat("e", 129)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": strings.NewReplacer(
			"default_environment: test", "default_environment: "+name,
			"  test:\n", "  "+name+":\n",
		).Replace(f.ProjectFile()),
		"sources/src.yaml":   f.SourceFile(),
		"pipelines/dst.yaml": fullPipeline(f, "src", "dst"),
	})

	_, _, err := runIn(t, f, dir)

	var failure *engine.Error
	if !errors.As(err, &failure) || failure.Code != engine.CodeInvalidProject {
		t.Fatalf("error %v, want %s", err, engine.CodeInvalidProject)
	}
	if exists(t, f, "dst") {
		t.Error("the run made its target")
	}
}
