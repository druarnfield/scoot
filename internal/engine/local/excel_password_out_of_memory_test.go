package local_test

// A pipeline run that declares excel.password and whose rows do not fit in
// the memory limit fails in scoot's words (the owner's answer in the fix
// pass of file sources spec #394), at the engine interface: DuckDB's failure
// is told by its type through the whole run. The workbook is generated here
// and is not encrypted, which a declared password allows; what puts the run
// on a DuckDB with no temp directory is the declaration.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestARunOfAPasswordPipelineThatDoesNotFitInMemoryFailsInScootsWordsWithNothingWrittenToDisk(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := workbooks(t, f, map[string]string{
		"payroll": "source: share\nfiles: payroll.xlsx\nformat: excel\ntarget: " + f.Table("payroll") + "\nstrategy: full\nexcel:\n  password: {env: PAYROLL_PASSWORD}\n" +
			"  every_row_has: [emp_no]\ncolumns:\n  emp_no: nvarchar(10)\n  note: nvarchar(120)\n",
	})
	b := workbooktest.New()
	sheet := b.Sheet("Payroll").Row(1, "Emp No", "Note")
	for i := range 400_000 {
		// No two notes are alike, so the table does not shrink to nothing.
		sheet.Row(i+2, fmt.Sprintf("E-%06d", i), fmt.Sprintf("SALARY-IN-CONFIDENCE %d %x %x", i, uint64(i)*0x9E3779B97F4A7C15, uint64(i+7)*0xC2B2AE3D27D4EB4F))
	}
	s.put(t, "payroll.xlsx", string(b.Bytes()))
	spill := filepath.Join(t.TempDir(), "spill")
	s.vars["PAYROLL_PASSWORD"], s.vars[engine.EnvMemoryLimit], s.vars[engine.EnvTempDir] = "Mill-Lane-204", "16MiB", spill // made up

	result, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := result.Pipelines[0]
	if p.Error == nil {
		t.Fatalf("the run of 400,000 rows under a limit of 16MiB did not fail: %s", reasons(result))
	}
	for _, want := range []string{
		"the rows of payroll did not fit in the memory limit of ", "they are never written to disk, because the pipeline declares excel.password",
		"raise " + engine.EnvMemoryLimit, "the target is untouched. DuckDB said: ",
	} {
		if !strings.Contains(p.Error.Message, want) {
			t.Errorf("the failure is\n  %s\nwant it to say\n  %s", p.Error.Message, want)
		}
	}
	if left, _ := os.ReadDir(spill); len(left) != 0 {
		t.Errorf("the temp directory holds %d entries after the run, want none", len(left))
	}
	if exists(t, f, "payroll") {
		t.Error("the failed run made the target")
	}
}
