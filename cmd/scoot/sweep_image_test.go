package main_test

import (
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
