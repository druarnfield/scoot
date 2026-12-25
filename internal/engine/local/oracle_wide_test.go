package local_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// An Oracle NUMBER that can need more than 38 digits blocks in plan and fails
// in run under every strategy, before a row is read. Declaring the column's
// type, which is the way out the message names, loads it.
func TestAnOracleNumberOfMoreThan38DigitsIsRefusedUntilItsTypeIsDeclared(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("WIDE", "ID NUMBER(4) NOT NULL, MARK NUMBER(38,-5), STAR NUMBER(*,-2)")
	o.Exec("INSERT INTO " + table + " VALUES (1, 123456700000, -12300)")
	// Any row read from this view divides by zero.
	view := o.Table("WIDE_V")
	o.Admin("CREATE VIEW " + view + " AS SELECT ID, MARK, 1 / (ID - ID) AS BOOM FROM " + table)
	o.Dropping("VIEW " + view)

	strategies := map[string]string{
		"whole":   "strategy: full\n",
		"append":  "strategy: append\n",
		"grouped": "strategy: group_replace\ngroup_by: [ID]\n",
		"merged":  "strategy: merge\nkey: [ID]\n",
		"past":    "strategy: merge\nkey: [ID]\nwatermark: MARK\n",
	}
	pipeline := func(from, target, rest string) string {
		return strings.Replace(oraclePipeline(f, from, target), "strategy: full\n", rest, 1)
	}
	refused := map[string]string{}
	for name, rest := range strategies {
		refused[name] = pipeline(view, name, rest)
	}
	dir, vars := oracleProject(t, f, o, refused)
	says := []string{
		"column MARK is NUMBER(38,-5), a number of up to 43 digits",
		"a NUMBER scoot derives no type for", "no decimal has more than 38 digits",
		"declare its type under the pipeline's columns", "nvarchar(44)",
	}
	plan, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	result, err := oracleRun(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range result.Pipelines {
		block := blockedBy(t, plan, p.Pipeline, engine.BlockRefusedType).Block
		if p.Error == nil || p.Error.Code != engine.BlockRefusedType || block == nil {
			t.Errorf("%s: error %+v, block %+v; want refused_type", p.Pipeline, p.Error, block)
			continue
		}
		for _, text := range says {
			if !strings.Contains(block.Message, text) || !strings.Contains(p.Error.Message, text) {
				t.Errorf("%s does not say %q:\nplan: %s\nrun: %s", p.Pipeline, text, block.Message, p.Error.Message)
			}
		}
		if exists(t, f, p.Pipeline) {
			t.Errorf("%s: the target was created", p.Pipeline)
		}
	}

	declared := map[string]string{}
	for name, rest := range strategies {
		declared[name] = pipeline(table, name, rest) + "columns:\n  MARK: {type: \"decimal(38,0)\"}\n  STAR: {type: nvarchar(41)}\n"
	}
	dir, vars = oracleProject(t, f, o, declared)
	// Twice: the second run of each strategy is on the target the first made.
	for range 2 {
		result, err = oracleRun(t, vars, dir)
		everySucceeded(t, result, err)
	}
	for _, name := range []string{"whole", "grouped", "merged", "past"} {
		if got, want := values(t, f, name, "1", "CONVERT(nvarchar(50), MARK)", "STAR"), []string{"123456700000", "-12300"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s holds %v, want %v", name, got, want)
		}
	}

	// The types the message names take what they say: the widest value the
	// column can hold as nvarchar(44), and one of 38 digits exactly, the
	// scale's five zeros among them, as decimal(38,0).
	widest := "-" + strings.Repeat("9", 38) + "00000"
	most := strings.Repeat("9", 33) + "00000"
	o.Exec("INSERT INTO " + table + " VALUES (2, " + widest + ", 0)")
	o.Exec("INSERT INTO " + table + " VALUES (3, " + most + ", 0)")
	narrow := o.Table("WIDE_N")
	o.Admin("CREATE VIEW " + narrow + " AS SELECT ID, MARK FROM " + table + " WHERE ID <> 2")
	o.Dropping("VIEW " + narrow)
	dir, vars = oracleProject(t, f, o, map[string]string{
		"text":   pipeline(table, "text", "strategy: full\n") + "columns:\n  MARK: {type: nvarchar(44)}\n  STAR: {type: nvarchar(41)}\n",
		"number": pipeline(narrow, "number", "strategy: full\n") + "columns:\n  MARK: {type: \"decimal(38,0)\"}\n",
	})
	result, err = oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	if got, want := values(t, f, "text", "2", "MARK"), []string{widest}; !reflect.DeepEqual(got, want) {
		t.Errorf("nvarchar(44) holds %v, want %v", got, want)
	}
	if got, want := values(t, f, "number", "3", "CONVERT(nvarchar(50), MARK)"), []string{most}; !reflect.DeepEqual(got, want) {
		t.Errorf("decimal(38,0) holds %v, want %v", got, want)
	}
}
