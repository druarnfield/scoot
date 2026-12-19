package local_test

import (
	"fmt"
	"path/filepath"
	"slices"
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

// The read-only guard refuses a pipeline before anything is connected to: the
// hosts here do not exist, and no variable they need is set.
func TestWhatTheReadOnlyGuardRefusesIsNeverSent(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":   projectFile,
		"sources/cube.yaml":    "type: ssas\nhost: ssas.invalid\ndatabase: Sales\nuser: reader\npassword: {env: CUBE_PASSWORD}\n",
		"pipelines/batch.yaml": "source: cube\nlanguage: dax\nquery: EVALUATE Sales; EVALUATE Other\ntarget: stg.batch\nstrategy: full\n",
		"pipelines/chunk.yaml": "source: cube\nlanguage: mdx\nquery: SELECT FROM [S] WHERE [D].&[<<chunk:raw>>]\nchunks: {query: CLEAR CALCULATIONS}\ntarget: stg.chunk\nstrategy: full\n",
		"pipelines/write.yaml": "source: cube\nlanguage: mdx\nquery: UPDATE CUBE [S] SET ([Measures].[A]) = 0\ntarget: stg.write\nstrategy: full\n",
	})
	validated, err := validate(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	var refused []string
	for _, p := range validated.Problems {
		refused = append(refused, p.Path)
	}
	if want := []string{"pipelines/batch.yaml", "pipelines/chunk.yaml", "pipelines/write.yaml"}; !slices.Equal(refused, want) {
		t.Fatalf("validate refuses %v, want %v", refused, want)
	}

	_, planErr := oraclePlan(t, nil, dir)
	_, runErr := oracleRun(t, nil, dir)
	for operation, err := range map[string]error{"plan": planErr, "run": runErr} {
		if got := engineError(t, err, engine.CodeInvalidProject).Problems; !slices.Equal(got, validated.Problems) {
			t.Errorf("%s refuses %+v, want what validate refuses: %+v", operation, got, validated.Problems)
		}
	}
}
