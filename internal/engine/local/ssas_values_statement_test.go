package local_test

// Chunk values from a values statement (SSAS spec #123, sections 2, 9, 11
// and 12), through the engine against the fake server.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const monthsStatement = "EVALUATE VALUES(Sales[Month])"

// newValuesCube is a cube whose pipeline `sales` takes its chunk values from
// monthsStatement. rest is as newCube has it.
func newValuesCube(t *testing.T, rest string) *cube {
	t.Helper()
	c := newCube(t, "")
	c.pipeline(t, "sales", monthStatement, "chunks: {query: \""+monthsStatement+"\"}\n"+rest)
	return c
}

// months makes the fake answer the values statement with these cells of a
// column of this type; "" is a NULL.
func (c *cube) months(xsd string, cells ...string) {
	rows := make([][]string, len(cells))
	for i, cell := range cells {
		rows[i] = []string{cell}
	}
	c.srv.Reply(monthsStatement, cubeRowset([]xmlatest.Field{{Name: "Sales[Month]", Type: xsd}}, rows...))
}

// A pipeline with a values statement loads the same target as one with the
// same values listed, and a value that is new in the source is read by the
// next run with no edit. The values statement is one more statement.
func TestAValuesStatementLoadsTheSameTargetAsTheSameValuesListed(t *testing.T) {
	t.Parallel()
	for name, strategy := range map[string]string{
		"full": "strategy: full\n", "append": "strategy: append\n", "group replace": "strategy: group_replace\ngroup_by: [month]\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			listed, stated := newChunkedCube(t, "2, 1", strategy), newValuesCube(t, strategy)
			stated.months("xsd:long", "2", "1")
			for _, c := range []*cube{listed, stated} {
				c.month("1", cubeMonths, []string{"1", "north", "10.5"}, []string{"1", "south", "20"})
				c.month("2", cubeMonths, []string{"2", "", "30"})
				result, err := c.run(t)
				if p := succeeded(t, result, err); p.RowsExtracted == nil || *p.RowsExtracted != 3 {
					t.Errorf("the run extracted %v rows, want 3", p.RowsExtracted)
				}
			}
			want := []string{"1|north|10.5000", "1|south|20.0000", "2|NULL|30.0000"}
			got, same := stated.landed("Month", "Region", "Amount"), listed.landed("Month", "Region", "Amount")
			if !slices.Equal(got, want) || !slices.Equal(same, want) {
				t.Errorf("the target's rows:\nstatement %q\n   listed %q\n     want %q", got, same, want)
			}
			if a, b := targetColumns(t, stated.f, "sales"), targetColumns(t, listed.f, "sales"); !slices.Equal(a, b) {
				t.Errorf("the target's columns: statement %q, listed %q", a, b)
			}
			if a, b := stated.srv.Stats().Statements, listed.srv.Stats().Statements; a != b+1 {
				t.Errorf("the server saw %d statements, want one more than the %d of the listed values", a, b)
			}

			stated.months("xsd:long", "3")
			stated.month("3", cubeMonths, []string{"3", "east", "5"})
			result, err := stated.run(t)
			succeeded(t, result, err)
			if got := stated.landed("Month", "Region", "Amount"); !slices.Contains(got, "3|east|5.0000") {
				t.Errorf("the new month is not in the target: %q", got)
			}
		})
	}
}

// Each chunk value is written as a literal of the column's type, in the
// pipeline's language, whether the statement is in the file or beside it.
func TestAValuesStatementsChunkValuesAreLiteralsOfItsColumnsType(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		language, xsd, cell, sent string
	}{
		"text in dax":         {"dax", "xsd:string", "007", `X "007"`},
		"a date in dax":       {"dax", "xsd:dateTime", "2026-02-01T00:00:00", "X DATE(2026,2,1)"},
		"a whole number, mdx": {"mdx", "xsd:int", "7", "X 7"},
		"a date in mdx":       {"mdx", "xsd:dateTime", "2026-02-01T00:00:00", `X CDate("2026-02-01")`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prefix := map[string]string{"dax": "EVALUATE ", "mdx": "SELECT "}[tc.language]
			c := newCube(t, "")
			for path, text := range map[string]string{
				"queries/months." + tc.language: prefix + "M",
				"pipelines/sales.yaml": "source: cube\nlanguage: " + tc.language + "\nquery: " + prefix + "X <<chunk>>\n" +
					"chunks: {query_file: months." + tc.language + "}\ntarget: " + c.f.Table("sales") + "\nstrategy: full\n",
			} {
				path = filepath.Join(c.dir, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c.srv.Reply(prefix+"M", cubeRowset([]xmlatest.Field{{Name: "V", Type: tc.xsd}}, []string{tc.cell}))
			c.srv.Reply(prefix+tc.sent, cubeRowset(cubeMonths, []string{"1", "north", "1"}))
			result, err := c.run(t)
			succeeded(t, result, err)
		})
	}
}

// Plan runs the values statement to its end and then sends the statement
// with the first value returned, on the one connection, and stops at its
// schema block.
func TestPlanRunsTheValuesStatementForTheFirstChunkValue(t *testing.T) {
	t.Parallel()
	c := newValuesCube(t, "strategy: full\n")
	c.months("xsd:long", "7", "1")
	first := cubeRowset(cubeMonths, []string{"7", "north", "1.5"})
	c.srv.Stall(monthOf("7"), schemaBlockOnly(t, first))

	p := planned(t, c.plan(t), "sales")
	c.srv.AwaitDisconnect(t)
	if stats := c.srv.Stats(); stats.Statements != 2 || stats.Connections != 1 {
		t.Errorf("plan: the server saw %d statements on %d connections, want 2 on 1", stats.Statements, stats.Connections)
	}
	want := []string{"Month bigint NULL", "Region nvarchar(4000) NULL", "Amount decimal(19,4) NULL"}
	if got := written(p.Definition); !slices.Equal(got, want) {
		t.Errorf("plan shows %q, want %q", got, want)
	}
}

// A values statement that returns no value, a duplicate or a NULL blocks
// plan and fails the run in the same words, and the pipeline's own statement
// is not sent. One the server refuses is the source's failure.
func TestAValuesStatementWithNoUsableValuesBlocksPlanAndFailsTheRun(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		document string
		code     engine.PipelineErrorCode
		says     []string
	}{
		"no value":    {cubeRowset(cubeMonths[:1]), engine.BlockInvalidChunkValues, []string{"cube", "no chunk value"}},
		"a duplicate": {cubeRowset(cubeMonths[:1], []string{"1"}, []string{"2"}, []string{"1"}), engine.BlockInvalidChunkValues, []string{"1 twice", "rows 1 and 3"}},
		"a NULL":      {cubeRowset(cubeMonths[:1], []string{"1"}, []string{""}), engine.BlockInvalidChunkValues, []string{"NULL", "row 2"}},
		"a refused statement": {
			xmlatest.Fault(xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}),
			engine.BlockSourceMetadataFailed, []string{"values statement", "0xC1010009", "Failed to resolve name 'Salez'."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newValuesCube(t, "strategy: full\n")
			c.srv.Reply(monthsStatement, tc.document)
			p := blockedBy(t, c.plan(t), "sales", tc.code)
			if p.Block == nil {
				t.FailNow()
			}
			says(t, p.Block.Message, tc.says...)
			if strings.Contains(p.Block.Message, "EVALUATE") {
				t.Errorf("the block holds the statement: %s", p.Block.Message)
			}
			ran, err := c.run(t)
			if got := failedPipeline(t, ran, err, tc.code).Error.Message; got != p.Block.Message {
				t.Errorf("run says\n     %q\nplan said\n     %q", got, p.Block.Message)
			}
			if stats := c.srv.Stats(); stats.Statements != 2 {
				t.Errorf("the server saw %d statements, want the values statement from plan and from run", stats.Statements)
			}
			if exists(t, c.f, "sales") {
				t.Error("the target was created")
			}
		})
	}
}
