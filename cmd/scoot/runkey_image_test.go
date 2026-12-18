package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The retry a DAG makes: the same command twice under one --run-key. The
// second attempt skips what succeeded, loads nothing twice and exits 0.
func TestImageRunKey(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	dir := imageProject(t, f, map[string]string{
		"events": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("events") + "\nstrategy: append\n",
	})
	const key = "scheduled__2026-12-18T02:00:00+00:00"

	first := scootRun(t, img, dir, f.Env(), "--run-key", key)
	if first.code != 0 {
		t.Fatalf("the first attempt: exit %d:\n%s", first.code, first.stderr)
	}
	firstRun := regexp.MustCompile(`run ([0-9a-f-]{36}) succeeded`).FindStringSubmatch(first.stderr)
	if firstRun == nil {
		t.Fatalf("no closing line:\n%s", first.stderr)
	}

	retry := scootRun(t, img, dir, f.Env(), "--run-key="+key)
	if retry.code != 0 {
		t.Fatalf("a run with every pipeline skipped: exit %d, want 0:\n%s", retry.code, retry.stderr)
	}
	lines := logLines(t, retry)
	outcome, closing := lines[len(lines)-2], lines[len(lines)-1]
	if outcome[0] != "INFO" || outcome[1] != "events" || !strings.HasPrefix(outcome[2], "skipped: already succeeded in run "+firstRun[1]+" at ") {
		t.Errorf("the outcome line of the skipped pipeline: %v", outcome)
	}
	if !strings.HasSuffix(closing[2], ": 0 succeeded, 1 skipped") || !strings.Contains(closing[2], " succeeded in ") {
		t.Errorf("the closing line: %v", closing)
	}
	if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("events"))[0][0]); n != 2 {
		t.Errorf("the target holds %d rows, want the 2 loaded once", n)
	}

	plan := scootCommand(t, img, dir, f.Env(), "plan", "--run-key", key)
	if plan.code != 0 || !strings.Contains(plan.stdout, "SKIPPED") || !strings.Contains(plan.stdout, "skipped (run_key): already succeeded in run "+firstRun[1]) {
		t.Errorf("plan --run-key: exit %d\n%s%s", plan.code, plan.stdout, plan.stderr)
	}

	// Without the key the pipeline runs again.
	if again := scootRun(t, img, dir, f.Env()); again.code != 0 {
		t.Fatalf("a run without the key: exit %d:\n%s", again.code, again.stderr)
	}
	if n := mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table("events"))[0][0]); n != 4 {
		t.Errorf("the target holds %d rows after a run without the key, want 4", n)
	}

	long := scootRun(t, img, dir, f.Env(), "--run-key", strings.Repeat("k", 201))
	if long.code != 2 || !strings.Contains(long.stderr, "200 characters") {
		t.Errorf("a key of 201 characters: exit %d: %s", long.code, long.stderr)
	}
}
