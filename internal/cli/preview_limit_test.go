package cli_test

// How many rows of data scoot preview shows (the fix pass of spec #394, the
// owner's rulings): the first of them by default, with a flag for every one.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

func TestPreviewAsksForTheFirstRowsOfDataUnlessToldHowMany(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int64
	}{
		{nil, cli.PreviewRecords},
		{[]string{"--records", "7"}, 7},
		{[]string{"--records", "5000"}, 5000},
		{[]string{"--all-records"}, 0},
	} {
		var req engine.PreviewRequest
		r := runWith(previewEngine{result: ordersPreview, request: &req}, append([]string{"preview", "orders"}, c.args...)...)
		if r.code != cli.ExitOK || req.MaxRecords != c.want {
			t.Errorf("preview orders %v: exit %d, the engine was asked for the first %d, want the first %d", c.args, r.code, req.MaxRecords, c.want)
		}
	}
	if cli.PreviewRecords != 20 {
		t.Errorf("the default is %d rows of data, want 20", cli.PreviewRecords)
	}
	r := runWith(previewEngine{result: ordersPreview}, "preview", "orders", "--records", "7", "--all-records")
	if r.code != cli.ExitFailed || r.stdout != "" || !strings.Contains(r.stderr, "--records and --all-records") {
		t.Errorf("with both: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestPreviewOfACSVFileSaysHowToSeeTheRecordsItDoesNotShow(t *testing.T) {
	value := func(s string) []engine.PreviewValue {
		return []engine.PreviewValue{{Column: "id", InFile: &s, Became: &s}}
	}
	result := engine.PreviewResult{
		Pipeline: "orders", Source: "share", Format: "csv", Matched: 1, File: "orders-1.csv",
		Columns: []engine.PreviewColumn{{Column: "id", Declared: text("int"), LandsAs: text("int"), InFile: text("id")}},
		Records: &engine.PreviewRecords{Count: 1204, Shown: []engine.PreviewRecord{{Number: 1, Values: value("1")}, {Number: 2, Values: value("2")}}},
	}
	r := runWith(previewEngine{result: result}, "preview", "orders")
	if want := "\nThe first 2 of its 1,204 records, each value as the file has it and as it becomes:\n"; !strings.Contains(r.stdout, want) {
		t.Errorf("stdout:\n%s\nwant in it %q", r.stdout, want)
	}
	if want := "\n--records N shows the first N records, and --all-records every one.\n"; !strings.HasSuffix(r.stdout, want) {
		t.Errorf("stdout:\n%s\nwant it to end %q", r.stdout, want)
	}
	// With every record shown there is nothing to say.
	result.Records.Count = 2
	if r := runWith(previewEngine{result: result}, "preview", "orders"); strings.Contains(r.stdout, "--all-records") {
		t.Errorf("with every record shown, stdout:\n%s", r.stdout)
	}
}
