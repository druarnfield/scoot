package local

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// A pipeline run that holds an encrypted workbook's rows in memory alone and
// runs out of it fails in scoot's words, which say what to raise.
func TestRunningOutOfMemoryOverAnEncryptedWorkbookIsSaidInScootsWords(t *testing.T) {
	duckDB := "reading the data files payroll.xlsx from the source share failed: Out of Memory Error: could not allocate block of size 256.0 KiB (15.9 MiB/16.0 MiB used) Database is launched in in-memory mode and no temporary directory is specified."
	got := outOfMemory(&engine.PipelineError{Code: engine.FailExtractFailed, Message: duckDB, OutOfMemory: true}, "payroll", "16.0 MiB")
	want := "the rows of payroll did not fit in the memory limit of 16.0 MiB, and they are never written to disk, because the pipeline declares excel.password: raise SCOOT_MEMORY_LIMIT, or run it where there is more memory; the target is untouched. DuckDB said: " + duckDB
	if got.Code != engine.FailExtractFailed || got.Message != want {
		t.Errorf("got  %s: %s\nwant %s", got.Code, got.Message, want)
	}
	// Any other failure is left as it is, and so is no failure.
	other := &engine.PipelineError{Code: engine.FailExtractFailed, Message: "the workbook is encrypted, and the declared password does not open it"}
	if got := outOfMemory(other, "payroll", "16.0 MiB"); got != other || strings.Contains(got.Message, "memory") {
		t.Errorf("another failure became %+v", got)
	}
	if got := outOfMemory(nil, "payroll", "16.0 MiB"); got != nil {
		t.Errorf("no failure became %+v", got)
	}
}
