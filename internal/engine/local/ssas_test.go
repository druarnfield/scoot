package local_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A valid SSAS pipeline is declared before this engine can read one: every
// operation that would read it says so, and nothing is sent or written.
func TestAnSSASSourceIsNotReadYet(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/cube.yaml":  "type: ssas\nhost: ssas.invalid\ndatabase: Sales\nuser: reader\npassword: {env: CUBE_PASSWORD}\n",
		"pipelines/sales.yaml": fmt.Sprintf("source: cube\nlanguage: dax\nquery: EVALUATE Sales\ntarget: %s\nstrategy: full\n",
			f.Table("sales")),
	})
	vars := f.Env()
	vars["CUBE_PASSWORD"] = "pw-of-the-cube"
	vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	const says = "cannot read an ssas source yet"

	planned, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := blockedBy(t, planned, "sales", engine.BlockSourceMetadataFailed); p.Block != nil && !strings.Contains(p.Block.Message, says) {
		t.Errorf("plan's block: %s", p.Block.Message)
	}

	ran, err := oracleRun(t, vars, dir)
	if p := failedPipeline(t, ran, err, engine.BlockSourceMetadataFailed); !strings.Contains(p.Error.Message, says) {
		t.Errorf("run's error: %s", p.Error.Message)
	}
	if exists(t, f, "sales") {
		t.Error("the target was created")
	}

	checked, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, checked, engine.CheckSourceConnects, "cube"); c.OK || !strings.Contains(c.Message, says) {
		t.Errorf("source_connects of cube: %+v", c)
	}
}
