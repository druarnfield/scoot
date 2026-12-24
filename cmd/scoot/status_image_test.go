package main_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// What an on-call engineer runs: status after a run where one pipeline
// failed, as text and as JSON, and status --run of that run. It exits 0
// whatever the outcomes, and 2 for a run that does not exist.
func TestImageStatus(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	dir := imageProject(t, f, map[string]string{
		"a_loads":  "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("loaded") + "\nstrategy: full\n",
		"b_breaks": "source: src\ntable: " + f.Table("no_such_table") + "\ntarget: " + f.Table("broken") + "\nstrategy: full\n",
		"c_waits":  "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("waiting") + "\nstrategy: full\n",
	})

	run := scootRun(t, img, dir, f.Env(), "--exclude", "c_waits")
	if run.code != 1 {
		t.Fatalf("the run: exit %d, want 1 for the failed pipeline:\n%s", run.code, run.stderr)
	}
	id := regexp.MustCompile(`run ([0-9a-f-]{36}) failed`).FindStringSubmatch(run.stderr)
	if id == nil {
		t.Fatalf("no closing line:\n%s", run.stderr)
	}

	text := scootCommand(t, img, dir, f.Env(), "status")
	if text.code != 0 {
		t.Fatalf("status: exit %d, want 0 whatever the outcomes:\n%s%s", text.code, text.stdout, text.stderr)
	}
	for _, want := range []string{"a_loads ", "succeeded", "b_breaks", "failed", "    source_metadata_failed: ", "c_waits", "never run"} {
		if !strings.Contains(text.stdout, want) {
			t.Errorf("status text has no %q:\n%s", want, text.stdout)
		}
	}

	doc := scootCommand(t, img, dir, f.Env(), "status", "--format", "json", "--select", "b_breaks")
	var result struct {
		Pipelines []struct {
			Pipeline string
			Outcome  *string
			RunID    *string `json:"run_id"`
			Error    *struct{ Code string }
		}
	}
	if err := json.Unmarshal([]byte(doc.stdout), &result); doc.code != 0 || err != nil {
		t.Fatalf("status --format json: exit %d, %v:\n%s%s", doc.code, err, doc.stdout, doc.stderr)
	}
	if len(result.Pipelines) != 1 || result.Pipelines[0].Pipeline != "b_breaks" || result.Pipelines[0].Error == nil ||
		result.Pipelines[0].Error.Code != "source_metadata_failed" || result.Pipelines[0].RunID == nil || *result.Pipelines[0].RunID != id[1] {
		t.Errorf("status --format json --select b_breaks:\n%s", doc.stdout)
	}

	one := scootCommand(t, img, dir, f.Env(), "status", "--run", id[1])
	if one.code != 0 || !strings.Contains(one.stdout, "Run "+id[1]+"   failed") || !strings.Contains(one.stdout, "excluded c_waits") ||
		strings.Contains(one.stdout, "c_waits ") || strings.Contains(one.stdout, "LAST SUCCESS") {
		t.Errorf("status --run: exit %d:\n%s%s", one.code, one.stdout, one.stderr)
	}
	for _, want := range []string{"\nEngine version ", "   no full refresh   invoked by ", "    strategy: full\n", "    stages: extract ", "    rows discarded: no\n", "    total rows: 2\n",
		"    source: src (sqlserver), " + f.Table("no_such_table") + "\n", "    fingerprint of the declaration: "} {
		if !strings.Contains(one.stdout, want) {
			t.Errorf("status --run has no %q:\n%s", want, one.stdout)
		}
	}

	unknown := scootCommand(t, img, dir, f.Env(), "status", "--run", "00000000-0000-7000-8000-000000000000", "--format", "json")
	if unknown.code != 2 || unknown.stdout != "" || !strings.Contains(unknown.stderr, "there is no run") {
		t.Errorf("status --run of an unknown run: exit %d, stdout %q, stderr %s", unknown.code, unknown.stdout, unknown.stderr)
	}
}

// The list of recent runs, newest first, as text and as JSON, up to a limit.
// It exits 0 whatever outcomes it shows, and 2 with nothing on stdout for a
// flag that does not go with it.
func TestImageStatusRuns(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1)")
	dir := imageProject(t, f, map[string]string{
		"a_loads":  "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("loaded") + "\nstrategy: full\n",
		"b_breaks": "source: src\ntable: " + f.Table("no_such_table") + "\ntarget: " + f.Table("broken") + "\nstrategy: full\n",
	})
	runID := func(r result, outcome string) string {
		t.Helper()
		id := regexp.MustCompile(`run ([0-9a-f-]{36}) ` + outcome).FindStringSubmatch(r.stderr)
		if id == nil {
			t.Fatalf("no closing line of a run that %s:\n%s", outcome, r.stderr)
		}
		return id[1]
	}
	older := runID(scootRun(t, img, dir, f.Env(), "--select", "a_loads", "--run-key", "2024-03-05"), "succeeded")
	newer := runID(scootRun(t, img, dir, f.Env(), "--select", "b_breaks"), "failed")

	text := scootCommand(t, img, dir, f.Env(), "status", "--runs")
	if text.code != 0 {
		t.Fatalf("status --runs: exit %d, want 0 whatever the outcomes:\n%s%s", text.code, text.stdout, text.stderr)
	}
	first, second := strings.Index(text.stdout, newer+"  failed"), strings.Index(text.stdout, older+"  succeeded")
	if first < 0 || second < first || !strings.Contains(text.stdout, `"2024-03-05"`) || strings.Contains(text.stdout, "a_loads") {
		t.Errorf("status --runs does not list the failed run, then the one before it with its run key:\n%s", text.stdout)
	}

	doc := scootCommand(t, img, dir, f.Env(), "status", "--runs", "--limit", "1", "--format", "json")
	var result struct {
		Runs []struct {
			RunID   string `json:"run_id"`
			Outcome string
		}
	}
	if err := json.Unmarshal([]byte(doc.stdout), &result); doc.code != 0 || err != nil {
		t.Fatalf("status --runs --format json: exit %d, %v:\n%s%s", doc.code, err, doc.stdout, doc.stderr)
	}
	if len(result.Runs) != 1 || result.Runs[0].RunID != newer || result.Runs[0].Outcome != "failed" {
		t.Errorf("status --runs --limit 1 --format json, want run %s alone:\n%s", newer, doc.stdout)
	}

	refused := scootCommand(t, img, dir, f.Env(), "status", "--runs", "--select", "a_loads")
	if refused.code != 2 || refused.stdout != "" || !strings.Contains(refused.stderr, "--select does not go with --runs") {
		t.Errorf("status --runs --select: exit %d, stdout %q, stderr %s", refused.code, refused.stdout, refused.stderr)
	}
}
