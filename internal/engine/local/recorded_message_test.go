package local_test

// What scoot's records keep of a failed read of a data file (file sources
// spec #394, section 20; the fix pass): the values that did not fit are said
// to the operator and logged, and are not written to _scoot. The file is
// generated here, under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestTheValuesThatDidNotFitAreNotWrittenToScootsRecords(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newShare(t, f, "orders.csv")
	s.put(t, "orders.csv", "Order No,Units,Net,Paid,Ordered On,Packed At\n"+
		"C-0001,5,10.00,yes,2026-12-01,2026-12-01 08:00:00\n"+
		"C-0002,five,\"1,204.50\",yes,2026-12-02,2026-12-02 08:00:00\n"+
		"C-0003,6,11.00,perhaps,02/12/2026,2026-12-02 08:00:00\n")
	result, evs := s.run(t)
	// The operator is told each value, by the result and by the log.
	message := fileRunFailed(t, result, engine.FailExtractFailed)
	logged := ""
	for _, ev := range evs.list {
		logged += ev.Message + "\n"
	}
	for _, value := range []string{`"five"`, `"1,204.50"`, `"perhaps"`, `"02/12/2026"`} {
		if !strings.Contains(message, value) || !strings.Contains(logged, value) {
			t.Errorf("the value %s is in the result: %v, and in the log: %v; want both", value, strings.Contains(message, value), strings.Contains(logged, value))
		}
	}

	recorded := mssql.String(one(t, f, `SELECT error_message FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`))
	for _, value := range []string{"five", "1,204.50", "perhaps", "02/12/2026"} {
		if strings.Contains(recorded, value) {
			t.Errorf("the record holds the value %s:\n  %s", value, recorded)
		}
	}
	// It still says what failed and where, and where the values are.
	for _, want := range []string{
		"4 values of the data file orders.csv do not fit the types its columns declare",
		"units: 1 value does not fit int. orders.csv, record 2.",
		"net: 1 value does not fit decimal(18,2). orders.csv, record 2.",
		"paid: 1 value does not fit bit. orders.csv, record 3.",
		"ordered_on: 1 value does not fit date. orders.csv, record 3.",
		"The values are in the run's log, and are not kept in scoot's records.",
	} {
		if !strings.Contains(recorded, want) {
			t.Errorf("the record lacks\n  %s\nit is\n  %s", want, recorded)
		}
	}
}
