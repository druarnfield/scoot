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
