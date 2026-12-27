package main_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// scoot preview of a CSV file through the image's CLI (file sources spec
// #394, section 22): the container is given none of the environment's
// variables, and a file a run would fail on ends it with exit code 1.
func TestImagePreview(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	const header = "Order No,Units,Ordered On,Comment\n"
	drop := projectDir(t, map[string]string{
		"in/orders-2026-10.csv": header + "A-0001,5,2026-10-02 14:05:00,first\n",
		"in/orders-2026-11.csv": header + "A-0002,five,2026-11-02,\n",
		"in/orders-2026-12.csv": header + "A-0003,6\n",
	})
	dir := imageProject(t, f, map[string]string{
		"orders": "source: share\nfiles: in/orders-{month}.csv\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: full\n" +
			"columns:\n  order_no: nvarchar(20)\n  units: int\n  ordered_on: date\n  source_row: {from: row_number}\n",
	}, map[string]string{"sources/share.yaml": "type: local\nroot: /drop\n"})
	preview := func(args ...string) result {
		t.Helper()
		cmd, stdout, stderr := scootContainer(t, img, dir, nil, []string{"--volume", drop + ":/drop:ro"}, "preview", append([]string{"orders"}, args...)...)
		if err := cmd.Run(); err != nil {
			if _, exited := err.(*exec.ExitError); !exited {
				t.Fatalf("docker run: %v", err)
			}
		}
		return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	}
	says := func(what string, r result, code int, texts ...string) {
		t.Helper()
		if r.code != code {
			t.Errorf("%s: exit %d, want %d", what, r.code, code)
		}
		// Runs of spaces are the layout's.
		said := strings.Join(strings.Fields(r.stdout), " ")
		for _, text := range texts {
			if !strings.Contains(said, text) {
				t.Errorf("%s: it does not say %q", what, text)
			}
		}
		if t.Failed() {
			t.Fatalf("%s:\n%s%s", what, r.stdout, r.stderr)
		}
	}

	says("a file that loads", preview("--file", "in/orders-2026-10.csv"), 0,
		"the csv file in/orders-2026-10.csv on the source share, one of 3 data files that match",
		"order_no Order No 1 nvarchar(20)", "month (from the file) - - nvarchar(450) its name gives 2026-10", "source_row (from the file) - - int the record's number",
		"Not loaded, as the pipeline's columns leave it out: Comment (the 4th).",
		`record 1 order_no "A-0001" A-0001 units "5" 5 ordered_on "2026-10-02 14:05:00" 2026-10-02 its time was dropped`)
	says("a value that does not fit", preview("--file", "in/orders-2026-11.csv"), 1,
		`units "five" does not fit "five" is not a number`, "A run would fail:", `units: 1 value does not fit int. in/orders-2026-11.csv, record 1: "five" is not a number`)
	says("a malformed record", preview("--file", "in/orders-2026-12.csv"), 1,
		"units Units 2 int", "the data file in/orders-2026-12.csv could not be read: record 1 has 2 fields, and its header names 4 columns")

	r := preview("--file", "in/orders-2026-10.csv", "--format", "json")
	var doc struct {
		File    string `json:"file"`
		Records struct {
			Count int64 `json:"count"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || r.code != 0 || doc.File != "in/orders-2026-10.csv" || doc.Records.Count != 1 {
		t.Errorf("--format json: exit %d, %v\n%s%s", r.code, err, r.stdout, r.stderr)
	}
	if r := preview("--file", "in/orders-2026-09.csv"); r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "preview_refused") {
		t.Errorf("a file that is not there: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}
