package main_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A sweep of a target that holds a row the source has deleted: the count is a
// warning in the log, the row stays, and the exit code is 0.
func TestImageSweepCountsARowTheSourceNoLongerHasAndExits0(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, change_no int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, 1), (2, 2), (3, 3)")
	dir := imageProject(t, f, map[string]string{
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: merge\nkey: [id]\nwatermark: change_no\n",
	})
	if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
		t.Fatalf("the first run: exit %d:\n%s", r.code, r.stderr)
	}
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 1")

	r := scootRun(t, img, dir, f.Env(), "--sweep")
	if r.code != 0 {
		t.Fatalf("run --sweep: exit %d, want 0:\n%s", r.code, r.stderr)
	}
	warned := 0
	for _, line := range logLines(t, r) {
		if line[0] == "WARN" && line[1] == "orders" && strings.Contains(line[2], "holds 1 row whose key the source no longer has") {
			warned++
		}
	}
	if warned != 1 {
		t.Errorf("%d warnings of the row the source no longer has, want 1:\n%s", warned, r.stderr)
	}
	if got := mssql.String(f.Query("SELECT STRING_AGG(id, N' ') WITHIN GROUP (ORDER BY id) FROM " + f.Table("orders"))[0][0]); got != "1 2 3" {
		t.Errorf("the target holds %s, want 1 2 3", got)
	}

	// The run record has what the log said, as text and as JSON.
	run := regexp.MustCompile(`run ([0-9a-f-]{36}) succeeded`).FindStringSubmatch(r.stderr)
	if run == nil {
		t.Fatalf("no closing line:\n%s", r.stderr)
	}
	status := scootCommand(t, img, dir, f.Env(), "status", "--run", run[1])
	if status.code != 0 || !strings.Contains(status.stdout, "   sweep   invoked by ") ||
		!regexp.MustCompile(`\n    sweep: compared 2 rows in [0-9.]+ m?s: nothing is missing or different\n    rows the source no longer has: 1\n`).MatchString(status.stdout) {
		t.Errorf("status --run: exit %d\n%s%s", status.code, status.stdout, status.stderr)
	}
	history := scootCommand(t, img, dir, f.Env(), "status", "--history", "orders", "--format", "json")
	var doc engine.StatusResult
	if err := json.Unmarshal([]byte(history.stdout), &doc); err != nil || doc.History == nil || len(doc.History.PipelineRuns) != 2 {
		t.Fatalf("status --history: exit %d, %v\n%s%s", history.code, err, history.stdout, history.stderr)
	}
	swept, first := doc.History.PipelineRuns[0].Sweep, doc.History.PipelineRuns[1].Sweep
	if swept == nil || swept.Compared != 2 || swept.Missing != 0 || swept.Different != 0 || swept.NotAtSource != 1 || swept.Ranges != 0 {
		t.Errorf("the history shows the sweep as %+v, want 2 compared and 1 the source no longer has", swept)
	}
	if first != nil {
		t.Errorf("the history shows a sweep in the run that was none: %+v", first)
	}
}
