package main_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The image holds oracle_scanner and loads it, with no network to install it
// from, when a selected pipeline reads an Oracle source.
func TestImageOracleTablePipeline(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("LINES", "LINE_ID NUMBER(10) NOT NULL, AMOUNT NUMBER, NOTE VARCHAR2(20 CHAR)")
	o.Exec("INSERT INTO " + table + " VALUES (1, 12.5, 'één')")
	o.Exec("INSERT INTO " + table + " VALUES (2, NULL, NULL)")
	dir := imageProject(t, f, map[string]string{
		"lines": "source: ora\ntable: " + table + "\ntarget: " + f.Table("lines") + "\nstrategy: full\n",
	}, map[string]string{"sources/ora.yaml": o.SourceFile()})
	vars := f.Env()
	maps.Copy(vars, o.Env())

	r := scootCommand(t, img, dir, vars, "plan")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("plan: exit %d, stderr %q\n%s", r.code, r.stderr, r.stdout)
	}
	for _, text := range []string{
		"! lines", "CREATE TABLE", "1 warning", "+ LINE_ID  bigint", "+ AMOUNT   decimal(38,10)",
		"warning: AMOUNT is a NUMBER with no precision", "+ NOTE     nvarchar(20)", "Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.",
	} {
		if !strings.Contains(r.stdout, text) {
			t.Errorf("plan does not say %q:\n%s", text, r.stdout)
		}
	}

	r = scootRun(t, img, dir, vars)
	if r.code != 0 {
		t.Fatalf("run: exit %d, want 0:\n%s", r.code, r.stderr)
	}
	rows := f.Query("SELECT LINE_ID, CONVERT(varchar(40), AMOUNT) AS AMOUNT, NOTE FROM " + f.Table("lines") + " ORDER BY LINE_ID")
	if len(rows) != 2 || mssql.Int(rows[0][0]) != 1 || mssql.String(rows[0][1]) != "12.5000000000" || mssql.String(rows[0][2]) != "één" ||
		!mssql.Null(rows[1][1]) || !mssql.Null(rows[1][2]) {
		t.Errorf("rows: %v", rows)
	}
}
