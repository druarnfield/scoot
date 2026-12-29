package local_test

// The pipeline run of an encrypted workbook writes none of its rows to disk
// (ADR 0027; the owner's answer in the fix pass of file sources spec #394):
// it runs on a DuckDB of its own that has no temp directory, and says so.
// The workbook is the generator's.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAPipelineWithAWorkbookPasswordRunsWithNoTempDirectoryAndSaysSo(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := workbooks(t, f, map[string]string{
		"payroll": payrollPipeline(f, "payroll", "payroll-2026-10-protected-agile.xlsx", "PAYROLL_PASSWORD"),
		"plain":   "source: share\nfiles: orders.csv\nformat: csv\ntarget: " + f.Table("plain") + "\nstrategy: full\n" + ordersColumns,
	})
	s.vars["PAYROLL_PASSWORD"] = payrollPassword
	s.put(t, "payroll-2026-10-protected-agile.xlsx", string(payrollWorkbook(t, "payroll-2026-10-protected-agile.xlsx")))
	s.put(t, "orders.csv", mondayOrders)
	result, evs, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range result.Pipelines {
		if p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded {
			t.Fatalf("the run: %s", reasons(result))
		}
	}
	said := map[string]int{}
	for _, ev := range evs.list {
		if ev.Pipeline != nil && ev.Level == engine.LevelInfo && strings.Contains(ev.Message, "never written to disk") {
			said[*ev.Pipeline]++
			if !strings.Contains(ev.Message, "excel.password") || !strings.Contains(ev.Message, engine.EnvMemoryLimit) {
				t.Errorf("the line is %q, want it to name excel.password and %s", ev.Message, engine.EnvMemoryLimit)
			}
		}
	}
	if said["payroll"] != 1 || said["plain"] != 0 {
		t.Errorf("the lines that say rows are never written to disk: %v; want one, of the pipeline that declares a password", said)
	}
	if got := len(s.rowsOf(t, "payroll", "emp_no, name", "emp_no")); got != 5 {
		t.Errorf("the encrypted workbook loaded %d rows, want 5", got)
	}
}

// A fetched copy of an encrypted workbook is still encrypted, and goes where
// every fetched copy goes: only DuckDB is kept from the disk.
func TestAnEncryptedWorkbookFromARemoteSourceIsFetchedToTheTempDirectoryAndLoads(t *testing.T) {
	t.Parallel()
	const workbook = "payroll-2026-10-protected-agile.xlsx"
	r := newRemote(t, "in/orders-*.csv", "append")
	writeIn(t, r.dir, map[string]string{"pipelines/orders.yaml": strings.Replace(payrollPipeline(r.f, "orders", "in/"+workbook, "PAYROLL_PASSWORD"), "source: share", "source: drop", 1)})
	r.vars["PAYROLL_PASSWORD"] = payrollPassword
	content := string(payrollWorkbook(t, workbook))
	r.put(t, "in/"+workbook, content, monday)

	var whileFetched []string
	result, _, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir}, func(ev engine.Event) {
		if ev.Event == engine.EventFilesFetched {
			whileFetched = r.copies(t)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
	if got := len(r.rowsOf(t, "orders", "emp_no, name", "emp_no")); got != 5 {
		t.Errorf("the encrypted workbook loaded %d rows, want 5", got)
	}
	if len(whileFetched) != 2 || !strings.HasSuffix(whileFetched[1], fileSHA(content)) {
		t.Errorf("at the fetch's end the copies under %s were %v, want a folder and the workbook as the server has it, still encrypted", engine.EnvTempDir, whileFetched)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the run these fetched copies are left: %v", left)
	}
}
