package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestImagePlan(t *testing.T) {
	img := image(t)

	t.Run("a first run is shown on stdout, exits 0 and writes nothing", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one')")
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})

		r := scootCommand(t, img, dir, f.Env(), "plan")
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("exit %d, stderr %q; want exit 0 and nothing on stderr\n%s", r.code, r.stderr, r.stdout)
		}
		for _, text := range []string{
			"project " + f.Project, "environment test", "1 pipeline selected", "no source rows were read",
			"! orders", "CREATE TABLE", "+ id    int", "+ name  nvarchar(20)", "Plan: 1 would run, 0 blocked",
		} {
			if !strings.Contains(r.stdout, text) {
				t.Errorf("stdout does not say %q:\n%s", text, r.stdout)
			}
		}
		if !mssql.Null(f.Query("SELECT OBJECT_ID(N'" + f.Table("orders") + "')")[0][0]) {
			t.Error("plan created the target")
		}
	})

	t.Run("a blocked pipeline exits 1 and the JSON document is complete", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
		f.Exec("CREATE TABLE " + f.Table("theirs") + " (id int)")
		dir := imageProject(t, f, map[string]string{
			"fresh":  "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("fresh") + "\nstrategy: full\n",
			"theirs": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("theirs") + "\nstrategy: full\n",
		})

		r := scootCommand(t, img, dir, f.Env(), "plan", "--format", "json")
		if r.code != 1 || r.stderr != "" {
			t.Fatalf("exit %d, stderr %q; want exit 1 and nothing on stderr", r.code, r.stderr)
		}
		var doc engine.PlanResult
		dec := json.NewDecoder(strings.NewReader(r.stdout))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&doc); err != nil {
			t.Fatalf("stdout is not the plan document: %v\n%s", err, r.stdout)
		}
		if want := (engine.PlanSummary{Selected: 2, WouldRun: 1, Blocked: 1}); doc.Summary != want || len(doc.Pipelines) != 2 {
			t.Fatalf("summary %+v, %d pipelines", doc.Summary, len(doc.Pipelines))
		}
		if p := doc.Pipelines[1]; p.Pipeline != "theirs" || p.Block == nil || p.Block.Code != engine.BlockTargetNotManaged {
			t.Errorf("theirs: %+v", p)
		}

		if r := scootCommand(t, img, dir, f.Env(), "plan"); r.code != 1 || !strings.Contains(r.stdout, "x theirs") {
			t.Errorf("text: exit %d\n%s", r.code, r.stdout)
		}
	})

	t.Run("a later full run is planned and run: the table kept, then replaced", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one'), (2, N'two')")
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})
		if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
			t.Fatalf("the first run: exit %d\n%s", r.code, r.stderr)
		}
		id := func() int64 { return mssql.Int(f.Query("SELECT OBJECT_ID(N'" + f.Table("orders") + "')")[0][0]) }
		created := id()

		r := scootCommand(t, img, dir, f.Env(), "plan")
		if r.code != 0 || !strings.Contains(r.stdout, "  orders") || !strings.Contains(r.stdout, "truncate and switch  unchanged") {
			t.Errorf("plan of an unchanged definition: exit %d\n%s", r.code, r.stdout)
		}
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'three')")
		if second := scootRun(t, img, dir, f.Env()); second.code != 0 || !strings.Contains(second.stderr, "replaced the 2 rows") {
			t.Fatalf("the second run: exit %d\n%s", second.code, second.stderr)
		}
		if id() != created {
			t.Error("an unchanged definition replaced the table")
		}

		f.Exec("ALTER TABLE " + f.Table("src") + " ADD amount decimal(9,2) NULL")
		r = scootCommand(t, img, dir, f.Env(), "plan")
		for _, text := range []string{"! orders", "REPLACE TABLE", "1 change", "grants lost", "its 3 rows are discarded", "+ amount  decimal(9,2)"} {
			if r.code != 0 || !strings.Contains(r.stdout, text) {
				t.Errorf("plan of a definition change: exit %d, stdout does not say %q:\n%s", r.code, text, r.stdout)
			}
		}
		if r := scootRun(t, img, dir, f.Env()); r.code != 0 || !strings.Contains(r.stderr, "replaced the table") {
			t.Fatalf("the third run: exit %d\n%s", r.code, r.stderr)
		}
		if id() == created {
			t.Error("a definition change kept the table")
		}
		if n := mssql.Int(f.Query("SELECT COUNT(amount) + COUNT(*) FROM " + f.Table("orders"))[0][0]); n != 3 {
			t.Errorf("the replaced table does not hold the 3 extracted rows with the new column")
		}
	})

	t.Run("an engine error exits 2 with stdout empty", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})
		vars := f.Env()
		delete(vars, testdb.EnvMSSQLPassword)
		for _, format := range []string{"text", "json"} {
			r := scootCommand(t, img, dir, vars, "plan", "--format", format)
			if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "missing_env_var") {
				t.Errorf("--format %s: exit %d, stdout %q, stderr %q", format, r.code, r.stdout, r.stderr)
			}
		}
	})
}
