package local_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/testdb"
)

// declaredProject is a project whose pipelines load, all from one source.
type declaredProject struct {
	f    *testdb.Fixture
	dir  string
	vars map[string]string
	// broken are the values of the source's variables with which it cannot be
	// read.
	broken map[string]string
	// source and kind are the source's name and source kind, and objects the
	// source object of each pipeline.
	source, kind string
	objects      map[string]string
}

// declaredValues is what a pipeline run recorded of its declaration and its
// source, on one line.
func declaredValues(p engine.PipelineStatus) string {
	return fmt.Sprintf("%s %s (%s) %s, not recorded %q", text(p.DeclarationFingerprint), text(p.Source), text(p.SourceKind), text(p.SourceObject), p.NotRecorded)
}

// checkDeclared makes a pipeline run of each outcome and checks that each
// recorded the fingerprint of its declaration and its source.
func (d declaredProject) checkDeclared(t *testing.T) {
	t.Helper()
	loaded, err := project.Load(d.dir)
	if err != nil || len(loaded.Problems) > 0 {
		t.Fatalf("the project: %v, %v", loaded, err)
	}
	want := map[string]string{}
	for _, p := range loaded.Project.Pipelines {
		want[p.Name] = fmt.Sprintf("%s %s (%s) %s, not recorded []", p.DeclarationFingerprint(), d.source, d.kind, d.objects[p.Name])
	}
	names := slices.Sorted(maps.Keys(want))

	check := func(outcome engine.Outcome, runID string, ran []string) {
		t.Helper()
		status, err := local.New(engine.Options{LookupEnv: env(d.vars)}).Status(t.Context(), engine.StatusRequest{ProjectDir: d.dir, RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		if len(status.Pipelines) != len(ran) {
			t.Fatalf("the run that is %s shows %d pipelines, want %q", outcome, len(status.Pipelines), ran)
		}
		for _, name := range ran {
			p := shown(t, status, name)
			if p.Outcome == nil || *p.Outcome != outcome {
				t.Errorf("%s is %v, want %s: %+v", name, p.Outcome, outcome, p.Error)
			}
			if got := declaredValues(p); got != want[name] {
				t.Errorf("%s, %s, recorded\n%s, want\n%s", name, outcome, got, want[name])
			}
		}
	}
	run := func(outcome engine.Outcome, key string, vars map[string]string) {
		t.Helper()
		result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: d.dir, RunKey: key}, nil)
		if err != nil {
			t.Fatal(err)
		}
		check(outcome, result.RunID, names)
	}
	run(engine.OutcomeSucceeded, "2026-12-24", d.vars)
	run(engine.OutcomeSkipped, "2026-12-24", d.vars)
	// Another value of a variable changes nothing: a failure compares with
	// the success before it.
	broken := maps.Clone(d.vars)
	maps.Copy(broken, d.broken)
	run(engine.OutcomeFailed, "", broken)

	stopped := runCancelling(t, env(d.vars), engine.RunRequest{ProjectDir: d.dir}, func(ev engine.Event, cancel func()) {
		if is(ev, engine.EventPipelineStarted, names[0]) {
			cancel()
		}
	})
	if stopped.err != nil {
		t.Fatal(stopped.err)
	}
	check(engine.OutcomeInterrupted, stopped.result.RunID, names[:1])
}

// writeIn writes files into a project that exists.
func writeIn(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		path = filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Whatever its outcome, a pipeline run records the fingerprint of its
// declaration and the source it reads (spec #265, section 6).
func TestEveryPipelineRunRecordsItsDeclarationsFingerprintAndItsSource(t *testing.T) {
	t.Parallel()
	t.Run("SQL Server", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		source(f, "orders")
		bracketed := "[" + f.Schema + "].[orders]"
		dir := projectOf(t, f, map[string]string{
			"a_table":     fullPipeline(f, "orders", "a_table"),
			"b_bracketed": "source: src\ntable: \"" + bracketed + "\"\ntarget: " + f.Table("b_bracketed") + "\nstrategy: append\n",
			"c_query":     "source: src\nquery: SELECT * FROM " + f.Table("orders") + "\ntarget: " + f.Table("c_query") + "\nstrategy: full\n",
			"d_file":      "source: src\nquery_file: orders.sql\ntarget: " + f.Table("d_file") + "\nstrategy: full\n",
		})
		vars := f.Env()
		vars["ORDERS_PORT"] = vars[testdb.EnvMSSQLPort]
		writeIn(t, dir, map[string]string{
			"queries/orders.sql": "SELECT *\r\nFROM " + f.Table("orders") + "\r\n",
			"sources/src.yaml":   strings.Replace(f.SourceFile(), testdb.EnvMSSQLPort, "ORDERS_PORT", 1),
		})
		declaredProject{
			f: f, dir: dir, vars: vars, broken: map[string]string{"ORDERS_PORT": "1"}, source: "src", kind: "sqlserver",
			objects: map[string]string{"a_table": f.Table("orders"), "b_bracketed": bracketed, "c_query": "a query", "d_file": "a query"},
		}.checkDeclared(t)
	})
	t.Run("Oracle", func(t *testing.T) {
		t.Parallel()
		f, o := testdb.New(t), testdb.NewOracle(t)
		table := o.CreateTable("ORDERS", "ID NUMBER(9) NOT NULL")
		o.Exec("INSERT INTO " + table + " VALUES (1)")
		dir, vars := oracleProject(t, f, o, map[string]string{
			"a_table": oraclePipeline(f, table, "a_table"),
			"b_query": "source: ora\nquery: SELECT ID FROM " + table + "\ntarget: " + f.Table("b_query") + "\nstrategy: full\n",
		})
		declaredProject{
			f: f, dir: dir, vars: vars, broken: map[string]string{testdb.EnvOraclePort: "1"}, source: "ora", kind: "oracle",
			objects: map[string]string{"a_table": table, "b_query": "a query"},
		}.checkDeclared(t)
	})
	t.Run("SSAS", func(t *testing.T) {
		t.Parallel()
		c := newValuesCube(t, "strategy: full\n")
		c.months("xsd:long", "1")
		c.month("1", cubeMonths, []string{"1", "north", "10.5"})
		writeIn(t, c.dir, map[string]string{
			"pipelines/by_file.yaml": "source: cube\nquery_file: sales.dax\nchunks: {query_file: months.dax}\ntarget: " + c.f.Table("by_file") + "\nstrategy: full\n",
			"queries/sales.dax":      monthStatement,
			"queries/months.dax":     monthsStatement,
		})
		declaredProject{
			f: c.f, dir: c.dir, vars: c.vars, broken: map[string]string{"CUBE_PASSWORD": "not-the-password"}, source: "cube", kind: "ssas",
			objects: map[string]string{"sales": "a query", "by_file": "a query"},
		}.checkDeclared(t)
	})
}

// What is recorded only informs. A source object no server could hold fails
// its own pipeline run, not the record of it and with it the run.
func TestASourceObjectOfAnyLengthIsRecordedWhole(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "orders")
	long := "[" + strings.Repeat("x", 5000) + "]"
	dir := projectOf(t, f, map[string]string{
		"a_long":  "source: src\ntable: \"" + long + "\"\ntarget: " + f.Table("a_long") + "\nstrategy: full\n",
		"b_plain": fullPipeline(f, "orders", "b_plain"),
	})
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(result); got != "a_long:source_metadata_failed b_plain:succeeded" {
		t.Errorf("the run: %s", got)
	}
	status, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: result.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if got := text(shown(t, status, "a_long").SourceObject); got != long {
		t.Errorf("a_long's source object has %d characters, want the %d declared", len(got), len(long))
	}
}
