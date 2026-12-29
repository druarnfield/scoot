package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The reread an operator makes: plan --reread previews it, run --reread loads
// a row below the watermark and keeps one the source has purged, and status
// says that the run was a reread. With an append pipeline selected plan and
// run both exit 2 and nothing is run.
func TestImageReread(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, change_no int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, 1), (3, 3)")
	dir := imageProject(t, f, map[string]string{
		"events": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("events") + "\nstrategy: append\n",
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: merge\nkey: [id]\nwatermark: change_no\nprotected: true\n",
	})
	if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
		t.Fatalf("the first run: exit %d:\n%s", r.code, r.stderr)
	}
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 1; INSERT INTO " + f.Table("src") + " VALUES (2, 2)")
	ids := func() string {
		return mssql.String(f.Query("SELECT STRING_AGG(id, N' ') WITHIN GROUP (ORDER BY id) FROM " + f.Table("orders"))[0][0])
	}

	plan := scootCommand(t, img, dir, f.Env(), "plan", "--reread", "--select", "orders")
	if plan.code != 0 || !strings.Contains(plan.stdout, "--reread") || !strings.Contains(plan.stdout, "reads every row, then keeps a watermark on change_no") {
		t.Errorf("plan --reread: exit %d\n%s%s", plan.code, plan.stdout, plan.stderr)
	}
	reread := scootRun(t, img, dir, f.Env(), "--reread", "--exclude", "events")
	if reread.code != 0 {
		t.Fatalf("run --reread: exit %d:\n%s", reread.code, reread.stderr)
	}
	if got := ids(); got != "1 2 3" {
		t.Errorf("the target holds %s, want 1 2 3", got)
	}
	run := regexp.MustCompile(`run ([0-9a-f-]{36}) succeeded`).FindStringSubmatch(reread.stderr)
	if run == nil {
		t.Fatalf("no closing line:\n%s", reread.stderr)
	}
	status := scootCommand(t, img, dir, f.Env(), "status", "--run", run[1])
	if status.code != 0 || !strings.Contains(status.stdout, "   reread   invoked by ") || !strings.Contains(status.stdout, "reason for the read: reread") {
		t.Errorf("status --run: exit %d\n%s%s", status.code, status.stdout, status.stderr)
	}

	runs := func() int64 {
		return mssql.Int(f.Query("SELECT COUNT(*) FROM _scoot.runs WHERE project = N'" + f.Project + "'")[0][0])
	}
	before := runs()
	for _, args := range [][]string{{"plan", "--reread"}, {"run", "--reread"}, {"plan", "--reread", "--full-refresh", "--select", "orders"}, {"run", "--reread", "--full-refresh", "--select", "orders"}} {
		if r := scootCommand(t, img, dir, f.Env(), args[0], args[1:]...); r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "reread_refused") {
			t.Errorf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	if after := runs(); after != before {
		t.Errorf("%d runs are recorded, want the %d before the refusals", after, before)
	}
}

// A reread from a value, as docs/how-to/find-and-load-the-rows-a-merge-missed.md shows it: plan previews it,
// run loads the row that was missed and leaves the one below the value, and
// status shows where it started. A value past the watermark is blocked by plan
// and fails run, with exit code 1; a second pipeline is refused, with 2.
func TestImageRereadFromAValue(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, changed_at datetime2(3) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, '2026-01-01'), (4, '2026-01-04')")
	merge := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table(target) + "\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n"
	}
	dir := imageProject(t, f, map[string]string{"orders": merge("orders"), "others": merge("others")})
	if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
		t.Fatalf("the first run: exit %d:\n%s", r.code, r.stderr)
	}
	// Both came late, and only the second is at the value or past it.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (2, '2026-01-02'), (3, '2026-01-03 08:30')")
	ids := func() string {
		return mssql.String(f.Query("SELECT STRING_AGG(id, N' ') WITHIN GROUP (ORDER BY id) FROM " + f.Table("orders"))[0][0])
	}

	for _, c := range []struct {
		command string
		args    []string
		code    int
		says    string
	}{
		{"plan", []string{"--reread-from", "2026-01-05", "--select", "orders"}, 1, "give 2026-01-04 00:00 or a value before it"},
		{"run", []string{"--reread-from", "2026-01-05", "--select", "orders"}, 1, "give 2026-01-04 00:00 or a value before it"},
		{"plan", []string{"--reread-from", "2026-01-03"}, 2, "reread_refused"},
		{"run", []string{"--reread-from", "2026-01-03"}, 2, "reread_refused"},
		{"plan", []string{"--reread-from", "2026-01-03 08:30", "--select", "orders"}, 0, "reads changed_at from 2026-01-03 08:30 on"},
	} {
		if r := scootCommand(t, img, dir, f.Env(), c.command, c.args...); r.code != c.code || !strings.Contains(r.stdout+r.stderr, c.says) {
			t.Errorf("%s %v: exit %d, want %d and %q\n%s%s", c.command, c.args, r.code, c.code, c.says, r.stdout, r.stderr)
		}
	}
	if got := ids(); got != "1 4" {
		t.Errorf("before the reread the target holds %s, want 1 4", got)
	}
	reread := scootRun(t, img, dir, f.Env(), "--reread-from", "2026-01-03 08:30", "--select", "orders")
	if reread.code != 0 {
		t.Fatalf("run --reread-from: exit %d:\n%s", reread.code, reread.stderr)
	}
	if got := ids(); got != "1 3 4" {
		t.Errorf("the target holds %s, want 1 3 4", got)
	}
	run := regexp.MustCompile(`run ([0-9a-f-]{36}) succeeded`).FindStringSubmatch(reread.stderr)
	if run == nil {
		t.Fatalf("no closing line:\n%s", reread.stderr)
	}
	status := scootCommand(t, img, dir, f.Env(), "status", "--run", run[1])
	for _, says := range []string{"   reread   invoked by ", "read from: 2026-01-03 08:30:00.000000", "reason for the read: reread"} {
		if status.code != 0 || !strings.Contains(status.stdout, says) {
			t.Errorf("status --run: exit %d, want 0 and %q\n%s%s", status.code, says, status.stdout, status.stderr)
		}
	}
}
