package main_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The periodic full refresh a schedule makes: plan --full-refresh shows the
// rows at stake, run --full-refresh discards them and loads the current
// extract, and a protected pipeline is skipped. A run that skipped every
// pipeline exits 0.
func TestImageFullRefresh(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	head := "source: src\ntable: " + f.Table("src") + "\nstrategy: append\n"
	dir := imageProject(t, f, map[string]string{
		"events":  head + "target: " + f.Table("events") + "\n",
		"history": head + "target: " + f.Table("history") + "\nprotected: true\n",
	})
	rows := func(table string) int64 {
		return mssql.Int(f.Query("SELECT COUNT(*) FROM " + f.Table(table))[0][0])
	}
	for range 2 {
		if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
			t.Fatalf("an append run: exit %d:\n%s", r.code, r.stderr)
		}
	}
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 2")

	plan := scootCommand(t, img, dir, f.Env(), "plan", "--full-refresh")
	if plan.code != 0 {
		t.Fatalf("plan --full-refresh: exit %d\n%s%s", plan.code, plan.stdout, plan.stderr)
	}
	for _, want := range []string{"--full-refresh", "DISCARD AND RELOAD", "4 rows discarded", "SKIPPED", "skipped (protected): history is protected"} {
		if !strings.Contains(plan.stdout, want) {
			t.Errorf("the plan lacks %q:\n%s", want, plan.stdout)
		}
	}
	if rows("events") != 4 {
		t.Fatal("the plan changed the target")
	}

	refresh := scootRun(t, img, dir, f.Env(), "--full-refresh")
	if refresh.code != 0 {
		t.Fatalf("run --full-refresh: exit %d:\n%s", refresh.code, refresh.stderr)
	}
	lines := logLines(t, refresh)
	if closing := lines[len(lines)-1]; !strings.HasSuffix(closing[2], ": 1 succeeded, 1 skipped") {
		t.Errorf("the closing line: %v", closing)
	}
	if !strings.Contains(refresh.stderr, "skipped: history is protected") || !strings.Contains(refresh.stderr, "discarded the 4 rows") {
		t.Errorf("the log does not say what was discarded and what was skipped:\n%s", refresh.stderr)
	}
	if rows("events") != 1 || rows("history") != 4 {
		t.Errorf("events holds %d rows and history %d, want 1 and 4", rows("events"), rows("history"))
	}

	// Only the protected pipeline selected: everything is skipped.
	skipped := scootRun(t, img, dir, f.Env(), "--full-refresh", "--select", "history")
	if skipped.code != 0 {
		t.Fatalf("a run with every pipeline skipped: exit %d, want 0:\n%s", skipped.code, skipped.stderr)
	}
	lines = logLines(t, skipped)
	if closing := lines[len(lines)-1]; !strings.HasSuffix(closing[2], ": 0 succeeded, 1 skipped") || !strings.Contains(closing[2], " succeeded in ") {
		t.Errorf("the closing line: %v", closing)
	}
	if rows("history") != 4 {
		t.Errorf("history holds %d rows, want the 4 it held", rows("history"))
	}
}
