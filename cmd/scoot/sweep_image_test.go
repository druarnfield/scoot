package main_test

import (
	"regexp"
	"strings"
	"testing"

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
}

// The sweep an operator makes: plan --sweep previews it, run --sweep loads a
// row that came later than the watermark on a protected merge, and only on the
// one selected. Under the run key of that night's run it sweeps nothing. Beside
// --full-refresh, --reread or --reread-from plan and run both exit 2, and no
// run is recorded.
func TestImageSweepAndItsRefusals(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, change_no int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, 1), (3, 3)")
	merge := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table(target) + "\nstrategy: merge\nkey: [id]\nwatermark: change_no\nprotected: true\n"
	}
	dir := imageProject(t, f, map[string]string{"orders": merge("orders"), "others": merge("others")})
	if r := scootRun(t, img, dir, f.Env(), "--run-key", "monday"); r.code != 0 {
		t.Fatalf("that night's run: exit %d:\n%s", r.code, r.stderr)
	}
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (2, 2)")
	ids := func(target string) string {
		return mssql.String(f.Query("SELECT STRING_AGG(id, N' ') WITHIN GROUP (ORDER BY id) FROM " + f.Table(target))[0][0])
	}
	runs := func() int64 {
		return mssql.Int(f.Query("SELECT COUNT(*) FROM _scoot.runs WHERE project = N'" + f.Project + "'")[0][0])
	}

	before := runs()
	for _, other := range [][]string{{"--full-refresh"}, {"--reread"}, {"--reread-from", "2"}} {
		for _, command := range []string{"plan", "run"} {
			args := append([]string{"--sweep", "--select", "orders"}, other...)
			if r := scootCommand(t, img, dir, f.Env(), command, args...); r.code != 2 || r.stdout != "" ||
				!strings.Contains(r.stderr, "sweep_refused") || !strings.Contains(r.stderr, "--sweep and "+other[0]+" do not go together") {
				t.Errorf("%s %v: exit %d\n%s%s", command, args, r.code, r.stdout, r.stderr)
			}
		}
	}
	if after := runs(); after != before {
		t.Errorf("%d runs are recorded, want the %d before the refusals", after, before)
	}

	plan := scootCommand(t, img, dir, f.Env(), "plan", "--sweep", "--select", "orders")
	if plan.code != 0 || !strings.Contains(plan.stdout, "sweeps: compares the key and change_no of every row") {
		t.Errorf("plan --sweep: exit %d\n%s%s", plan.code, plan.stdout, plan.stderr)
	}
	if r := scootRun(t, img, dir, f.Env(), "--sweep", "--select", "orders", "--run-key", "monday"); r.code != 0 || strings.Contains(r.stderr, "the sweep compared") {
		t.Errorf("run --sweep under the used key: exit %d\n%s", r.code, r.stderr)
	}
	if got := ids("orders"); got != "1 3" {
		t.Errorf("before the sweep the target holds %s, want 1 3", got)
	}
	r := scootRun(t, img, dir, f.Env(), "--sweep", "--select", "orders", "--run-key", "monday's sweep")
	if r.code != 0 || !regexp.MustCompile(`the sweep compared 3 rows in .*: 1 missing, 0 different, read again in 1 range`).MatchString(r.stderr) {
		t.Errorf("run --sweep: exit %d\n%s", r.code, r.stderr)
	}
	if orders, others := ids("orders"), ids("others"); orders != "1 2 3" || others != "1 3" {
		t.Errorf("the targets hold %s and %s, want 1 2 3 and, of the one not selected, 1 3", orders, others)
	}
}
