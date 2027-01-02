package local_test

// A chunked extract from a list of chunk values (SSAS spec #123, sections 9
// and 11, and ADR 0011), through the engine against the fake server.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// monthStatement is the chunked statement of the pipelines here, and
// monthOf what the server is sent for one whole-number chunk value.
const monthStatement = "EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)"

func monthOf(value string) string {
	return "EVALUATE FILTER(Sales, Sales[Month] = " + value + ")"
}

// newChunkedCube is a cube whose pipeline `sales` reads a chunk for each of
// these whole numbers. rest is as newCube has it.
func newChunkedCube(t *testing.T, values, rest string) *cube {
	t.Helper()
	return newChunkedCubeOn(t, xmlatest.Options{}, values, rest)
}

// newChunkedCubeOn is newChunkedCube with a fake of these options.
func newChunkedCubeOn(t *testing.T, opts xmlatest.Options, values, rest string) *cube {
	t.Helper()
	c := newCubeOn(t, opts, "", "")
	c.pipeline(t, "sales", monthStatement, "chunks: {type: integer, values: ["+values+"]}\n"+rest)
	return c
}

// source adds keys to the cube's source file.
func (c *cube) source(t *testing.T, keys string) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(c.dir, "sources", "cube.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(keys); err != nil {
		t.Fatal(err)
	}
}

// month makes the fake answer one chunk value's statement.
func (c *cube) month(value string, fields []xmlatest.Field, rows ...[]string) {
	c.srv.Reply(monthOf(value), cubeRowset(fields, rows...))
}

// Full, append and group replace each load the same target chunked as
// unchunked, over two runs. A chunk with no row is among them, first and
// later. The server is sent one statement for each chunk value, and the
// state schema holds no row for a chunk: one pipeline run, as unchunked.
func TestAChunkedExtractLoadsTheSameTargetAsAnUnchunkedOne(t *testing.T) {
	t.Parallel()
	runs := [][][]string{
		{{"1", "north", "10.5"}, {"1", "south", "20"}, {"2", "north", "30"}},
		{{"2", "north", "31"}, {"2", "south", "41"}, {"3", "", "50.0001"}},
	}
	for strategy, want := range map[string][]string{
		"strategy: full\n": {"2|north|31.0000", "2|south|41.0000", "3|NULL|50.0001"},
		"strategy: append\n": {
			"1|north|10.5000", "1|south|20.0000", "2|north|30.0000", "2|north|31.0000", "2|south|41.0000", "3|NULL|50.0001",
		},
		"strategy: group_replace\ngroup_by: [month]\n": {
			"1|north|10.5000", "1|south|20.0000", "2|north|31.0000", "2|south|41.0000", "3|NULL|50.0001",
		},
	} {
		t.Run(strings.Fields(strategy)[1], func(t *testing.T) {
			t.Parallel()
			whole, chunked := newCube(t, strategy), newChunkedCube(t, "1, 2, 3", strategy)
			var last engine.RunResult
			for _, rows := range runs {
				whole.serve(cubeMonths, rows...)
				result, err := whole.run(t)
				succeeded(t, result, err)

				for _, value := range []string{"1", "2", "3"} {
					var of [][]string
					for _, r := range rows {
						if r[0] == value {
							of = append(of, r)
						}
					}
					chunked.month(value, cubeMonths, of...)
				}
				result, err = chunked.run(t)
				p := succeeded(t, result, err)
				if p.RowsExtracted == nil || *p.RowsExtracted != 3 {
					t.Errorf("the chunked run extracted %v rows, want 3", p.RowsExtracted)
				}
				last = result
			}
			got, unchunked := chunked.landed("Month", "Region", "Amount"), whole.landed("Month", "Region", "Amount")
			if !slices.Equal(got, want) || !slices.Equal(unchunked, want) {
				t.Errorf("the target's rows:\n  chunked %q\nunchunked %q\n     want %q", got, unchunked, want)
			}
			if a, b := targetColumns(t, chunked.f, "sales"), targetColumns(t, whole.f, "sales"); !slices.Equal(a, b) {
				t.Errorf("the target's columns: chunked %q, unchunked %q", a, b)
			}
			if stats := chunked.srv.Stats(); stats.Statements != 6 {
				t.Errorf("the server saw %d statements over two runs of three chunks, want 6", stats.Statements)
			}
			f := chunked.f
			if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.pipeline_runs WHERE run_id = N'"+last.RunID+"'")); n != 1 {
				t.Errorf("the state schema holds %d pipeline runs of the run, want 1", n)
			}
		})
	}
}

// Nor does the state schema have a table for chunks, whatever the strategy.
//
// The database is the test's own: listing the tables of one in which other
// tests run pipelines can deadlock with a run that changes a table there, and
// the list is the one to give way (#361).
func TestAChunkedExtractMakesNoTableForItsChunks(t *testing.T) {
	t.Parallel()
	c, srv := newCube(t, ""), testdb.NewDatabase(t)
	text := strings.Replace(c.f.ProjectFile(), "database: "+testdb.Database()+"\n", "database: "+srv.Database()+"\n", 1)
	if text == c.f.ProjectFile() {
		t.Fatal("the fixture's project file does not name the test database")
	}
	if err := os.WriteFile(filepath.Join(c.dir, "scoot_project.yaml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(c.dir, "pipelines", "sales.yaml")); err != nil {
		t.Fatal(err)
	}
	strategies := map[string]string{"full": "", "append": "", "group_replace": "group_by: [month]\n"}
	for strategy, rest := range strategies {
		writePipeline(t, c.dir, strategy, "source: cube\nlanguage: dax\nquery: "+monthStatement+"\ntarget: dbo."+strategy+
			"\nchunks: {type: integer, values: [1, 2]}\nstrategy: "+strategy+"\n"+rest)
	}
	c.month("1", cubeMonths, []string{"1", "north", "10.5"})
	c.month("2", cubeMonths, []string{"2", "south", "20"})
	for range 2 {
		result, err := c.run(t)
		if err != nil || result.Outcome != engine.OutcomeSucceeded || len(result.Pipelines) != len(strategies) {
			t.Fatalf("the run: %s, %v", outcomes(result), err)
		}
	}
	tables, err := srv.Query(context.Background(), "SELECT name FROM sys.tables WHERE schema_id = SCHEMA_ID(N'_scoot')")
	if err != nil || len(tables) == 0 {
		t.Fatalf("the state schema's tables: %v, %v", tables, err)
	}
	for _, r := range tables {
		if name := mssql.String(r[0]); strings.Contains(strings.ToLower(name), "chunk") {
			t.Errorf("the state schema has a table for chunks: %s", name)
		}
	}
}

// The first chunk value in the author's order fixes the extract table's
// columns, and the table is there before any other chunk starts: the first
// chunk here is the slowest to answer, and the later ones declare narrower
// integer types. Plan sends the statement with the first chunk value only,
// stops at its schema block and shows the target run then makes.
func TestTheFirstChunkValueFixesTheColumnsAndPlanAgreesWithRun(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "7, 1, 2", "strategy: full\n")
	first := cubeRowset(cubeMonths, []string{"7", "north", "1.5"})
	c.srv.Stall(monthOf("7"), schemaBlockOnly(t, first))

	p := planned(t, c.plan(t), "sales")
	c.srv.AwaitDisconnect(t)
	if stats := c.srv.Stats(); stats.Statements != 1 || stats.Connections != 1 {
		t.Errorf("plan: the server saw %d statements on %d connections, want 1 on 1", stats.Statements, stats.Connections)
	}
	want := []string{"Month bigint NULL", "Region nvarchar(4000) NULL", "Amount decimal(19,4) NULL"}
	if got := written(p.Definition); !slices.Equal(got, want) {
		t.Errorf("plan shows %q, want %q", got, want)
	}

	narrow := []xmlatest.Field{{Name: "Month", Type: "xsd:int"}, {Name: "Region", Type: "xsd:string"}, {Name: "Amount", Type: "xsd:decimal"}}
	c.srv.ReplyAfter(monthOf("7"), first, 300*time.Millisecond)
	c.month("1", narrow, []string{"1", "south", "2"})
	c.month("2", narrow, []string{"2", "", "3"})
	result, err := c.run(t)
	succeeded(t, result, err)
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
		t.Errorf("run made %q, want %q", got, want)
	}
	if got, want := c.landed("Month", "Region", "Amount"), []string{"1|south|2.0000", "2|NULL|3.0000", "7|north|1.5000"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows: got %q, want %q", got, want)
	}
}

// The engine holds at most chunk_connections XMLA connections, 4 unless the
// source says, and reuses each across chunks: nine chunks, every one slow
// enough that each connection there may be is in use at once, are read on
// that many connections and no more.
func TestChunksAreReadOnAtMostChunkConnectionsEachReused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		key  string
		want int
	}{
		"the default": {"", 4},
		"two":         {"chunk_connections: 2\n", 2},
		"one":         {"chunk_connections: 1\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChunkedCube(t, "1, 2, 3, 4, 5, 6, 7, 8, 9", "strategy: full\n")
			c.source(t, tc.key)
			for i := 1; i <= 9; i++ {
				value := fmt.Sprint(i)
				c.srv.ReplyAfter(monthOf(value), cubeRowset(cubeMonths, []string{value, "north", "1"}), 400*time.Millisecond)
			}
			result, err := c.run(t)
			p := succeeded(t, result, err)
			counts(t, p, 9, 9, 0)
			if stats := c.srv.Stats(); stats.Statements != 9 || stats.Connections != tc.want {
				t.Errorf("the server saw %d statements on %d connections, want 9 on %d", stats.Statements, stats.Connections, tc.want)
			}
		})
	}
}

var (
	monthsRegionBlank = []xmlatest.Field{{Name: "Month", Type: "xsd:long"}, {Name: "Region", Type: "xsd:long"}, {Name: "Amount", Type: "xsd:decimal"}}
	monthsNoRegion    = []xmlatest.Field{{Name: "Month", Type: "xsd:long"}, {Name: "Amount", Type: "xsd:decimal"}}
	monthsArea        = []xmlatest.Field{{Name: "Month", Type: "xsd:long"}, {Name: "Area", Type: "xsd:string"}, {Name: "Amount", Type: "xsd:decimal"}}
	monthsExtra       = append(slices.Clone(cubeMonths), xmlatest.Field{Name: "Note", Type: "xsd:string"})
)

// Every later chunk's schema block is compared with the extract table. A
// chunk may declare another type for a column only if it holds no value in
// it, as SSAS types an all-blank column xsd:long; an overridden column is
// left out of the comparison.
func TestALaterChunkMayDeclareAnotherTypeOnlyForAColumnItHoldsNoValueIn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		rest   string
		fields []xmlatest.Field
		row    []string
		want   []string
	}{
		"an all-blank chunk":              {"", monthsRegionBlank, []string{"2", "", "2"}, []string{"1|north|1.0000", "2|NULL|2.0000"}},
		"an all-blank chunk, with no row": {"", monthsRegionBlank, nil, []string{"1|north|1.0000"}},
		"an all-blank chunk under an override": {
			"columns: {Region: {type: nvarchar(20)}}\n", monthsRegionBlank, []string{"2", "", "2"}, []string{"1|north|1.0000", "2|NULL|2.0000"},
		},
		"another type with values under an override": {
			"columns: {Region: {type: nvarchar(20)}}\n", monthsRegionBlank, []string{"2", "44", "2"}, []string{"1|north|1.0000", "2|44|2.0000"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChunkedCube(t, "1, 2", "strategy: full\n"+tc.rest)
			c.month("1", cubeMonths, []string{"1", "north", "1"})
			var rows [][]string
			if tc.row != nil {
				rows = append(rows, tc.row)
			}
			c.month("2", tc.fields, rows...)
			result, err := c.run(t)
			succeeded(t, result, err)
			if got := c.landed("Month", "Region", "Amount"); !slices.Equal(got, tc.want) {
				t.Errorf("the target's rows: got %q, want %q", got, tc.want)
			}
		})
	}
}

// Any other disagreement fails the extract, naming the chunk value, the
// column and both types, and never a cell's value. A first chunk that is
// blank in a column types it bigint, in plan and in run, and a later chunk
// with values in it fails the extract.
func TestAChunkThatDisagreesWithTheExtractTableFailsTheExtract(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		first, later []xmlatest.Field
		firstRow     []string
		laterRow     []string
		says         []string
	}{
		"another type with a value": {
			cubeMonths, monthsRegionBlank, []string{"1", "north", "1"}, []string{"2", "4477", "2"},
			[]string{"chunk value 2", "column Region", "xsd:long in the chunk", "xsd:string in the extract table"},
		},
		"a first chunk blank in the column": {
			monthsRegionBlank, cubeMonths, []string{"1", "", "1"}, []string{"2", "secret-cell", "2"},
			[]string{"chunk value 2", "column Region", "xsd:string in the chunk", "xsd:long in the extract table", "first chunk value, 1,"},
		},
		"a column missing":         {cubeMonths, monthsNoRegion, []string{"1", "north", "1"}, []string{"2", "2"}, []string{"chunk value 2", "Region"}},
		"a column of another name": {cubeMonths, monthsArea, []string{"1", "north", "1"}, []string{"2", "south", "2"}, []string{"chunk value 2", "Area", "Region"}},
		"a column more":            {cubeMonths, monthsExtra, []string{"1", "north", "1"}, []string{"2", "south", "2", "x"}, []string{"chunk value 2", "Note"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChunkedCube(t, "1, 2", "strategy: full\n")
			c.month("1", tc.first, tc.firstRow)
			c.month("2", tc.later, tc.laterRow)

			shown := written(planned(t, c.plan(t), "sales").Definition)
			if blank := tc.first[1].Type == "xsd:long"; blank && shown[1] != "Region bigint NULL" {
				t.Errorf("plan shows %q for the blank column, want bigint", shown[1])
			}
			result, err := c.run(t)
			message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
			says(t, message, tc.says...)
			for _, never := range []string{"4477", "secret-cell", "EVALUATE"} {
				if strings.Contains(message, never) {
					t.Errorf("the error holds %q: %s", never, message)
				}
			}
			if exists(t, c.f, "sales") {
				t.Error("the target was created")
			}
		})
	}
}

// A chunk that fails cancels the chunks in flight and fails the extract,
// naming its chunk value and what the server said. The chunks in flight
// here would never end by themselves: the fake sends their schema block and
// then nothing.
func TestAFailedChunkCancelsTheChunksInFlightAndNamesItsChunkValue(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "1, 2, 3, 4, 5", "strategy: full\n")
	one := cubeRowset(cubeMonths, []string{"1", "north", "1"})
	c.srv.Reply(monthOf("1"), one)
	c.srv.Stall(monthOf("2"), schemaBlockOnly(t, one))
	c.srv.Stall(monthOf("3"), schemaBlockOnly(t, one))
	c.srv.ReplyAfter(monthOf("4"), xmlatest.Fault(xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}), 200*time.Millisecond)
	c.srv.Stall(monthOf("5"), schemaBlockOnly(t, one))

	done := make(chan struct{})
	var (
		result engine.RunResult
		err    error
	)
	go func() {
		defer close(done)
		result, err = c.run(t)
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("the run did not end: the chunks in flight were not cancelled")
	}
	message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
	says(t, message, "chunk value 4", "0xC1010009", "Failed to resolve name 'Salez'.")
	if strings.Contains(message, "EVALUATE") {
		t.Errorf("the error holds the statement: %s", message)
	}
	c.srv.AwaitDisconnect(t)
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}

// One log line for each finished chunk, with its chunk value, its rows and
// its duration, under an `event` value of its own.
func TestEachFinishedChunkIsLogged(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "1, 2, 3", "strategy: full\n")
	c.month("1", cubeMonths, []string{"1", "north", "1"}, []string{"1", "south", "1"})
	c.month("2", cubeMonths)
	c.month("3", cubeMonths, []string{"3", "north", "1"})
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(c.vars), Sink: sink, MinLevel: engine.LevelInfo})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: c.dir})
	succeeded(t, result, err)

	var lines []string
	for _, ev := range sink.list {
		if ev.Event != engine.EventChunkFinished {
			continue
		}
		if ev.Rows == nil || ev.DurationMS == nil || ev.Pipeline == nil || *ev.Pipeline != "sales" || ev.Level != engine.LevelInfo {
			t.Fatalf("a chunk's line lacks its rows, duration or pipeline: %+v", ev)
		}
		lines = append(lines, fmt.Sprintf("%d rows: %s", *ev.Rows, ev.Message[:strings.Index(ev.Message, " in ")]))
	}
	slices.Sort(lines)
	want := []string{"0 rows: chunk 2 finished: 0 rows", "1 rows: chunk 3 finished: 1 row", "2 rows: chunk 1 finished: 2 rows"}
	if !slices.Equal(lines, want) {
		t.Errorf("the chunk lines: got %q, want %q", lines, want)
	}
}

// The columns of the chunks below as a Tabular server names them, which the
// fixed rule shortens to Month, Region and Amount: those are the names an
// override gives, the comparison's error gives and the target has.
var (
	salesMonths      = []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:long"}, {Name: "Sales[Region]", Type: "xsd:string"}, {Name: "Sales[Amount]", Type: "xsd:decimal"}}
	salesRegionBlank = []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:long"}, {Name: "Sales[Region]", Type: "xsd:long"}, {Name: "Sales[Amount]", Type: "xsd:decimal"}}
)

// An overridden column's type in the extract table comes from the override,
// whatever type each chunk declares for it: a first chunk that is blank in
// the column, which the server types xsd:long, is followed by chunks with
// text in it, and they load. The override names the column by its target
// column name. Plan, which reads the first chunk alone, shows the same
// target.
func TestAFirstChunkBlankInAnOverriddenColumnIsFollowedByChunksWithValues(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "1, 2, 3", "strategy: full\ncolumns: {region: {type: nvarchar(20)}}\n")
	c.month("1", salesRegionBlank, []string{"1", "", "1"})
	c.month("2", salesMonths, []string{"2", "north", "2"})
	c.month("3", salesRegionBlank, []string{"3", "", "3"})

	want := []string{"Month bigint NULL", "Region nvarchar(20) NULL", "Amount decimal(19,4) NULL"}
	if got := written(planned(t, c.plan(t), "sales").Definition); !slices.Equal(got, want) {
		t.Errorf("plan shows %q, want %q", got, want)
	}
	result, err := c.run(t)
	succeeded(t, result, err)
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
		t.Errorf("run made %q, want %q", got, want)
	}
	if got, want := c.landed("Month", "Region", "Amount"), []string{"1|NULL|1.0000", "2|north|2.0000", "3|NULL|3.0000"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows: got %q, want %q", got, want)
	}
}

// A value of a chunk that does not convert to the type an override declares
// fails the extract, naming the chunk value, the column by its target column
// name and the type, and never the value.
func TestAChunkValueThatDoesNotConvertToItsOverrideFailsTheExtract(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "1, 2", "strategy: full\ncolumns: {Region: {type: int}}\n")
	c.month("1", salesRegionBlank, []string{"1", "7", "1"})
	c.month("2", salesMonths, []string{"2", "secret-cell", "2"})
	result, err := c.run(t)
	message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
	says(t, message, "chunk value 2", "column Region", "int")
	for _, never := range []string{"secret-cell", "Sales[Region]", "EVALUATE"} {
		if strings.Contains(message, never) {
			t.Errorf("the error holds %q: %s", never, message)
		}
	}
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}

// The comparison's error names the column as the extract table does, by its
// target column name, shortened or renamed.
func TestAChunkThatDisagreesIsToldOfByTheTargetColumnName(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ rest, column string }{
		"shortened": {"", "column Region is"},
		"renamed":   {"rename: {\"Sales[Region]\": Area}\n", "column Area is"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChunkedCube(t, "1, 2", "strategy: full\n"+tc.rest)
			c.month("1", salesRegionBlank, []string{"1", "", "1"})
			c.month("2", salesMonths, []string{"2", "north", "2"})
			result, err := c.run(t)
			message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
			says(t, message, "chunk value 2", tc.column, "xsd:string in the chunk", "xsd:long in the extract table")
			if strings.Contains(message, "Sales[Region]") {
				t.Errorf("the error gives the server's name: %s", message)
			}
		})
	}
}

// A measure that declares no type is read as its override says in every
// chunk, and the extract table's type comes from the override: the first
// chunk here holds no cell of the measure, and the later ones a decimal no
// double holds and an integer, read exactly. With no override the measure
// is read as a double in every chunk.
func TestAnUndeclaredMeasureIsReadTheSameWayInEveryChunk(t *testing.T) {
	t.Parallel()
	fields := []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:long"}, {Name: amountColumn}}
	for name, tc := range map[string]struct {
		rest          string
		amount, shown string
		want          []string
	}{
		"overridden": {
			"columns: {amount: {type: \"decimal(19,4)\"}}\n", "Amount", "Amount decimal(19,4) NULL",
			[]string{"1|NULL", "2|922337203685477.5807", "3|3.0000"},
		},
		"not overridden": {
			"", "CAST(Amount AS decimal(20,4))", "Amount float NULL",
			[]string{"1|NULL", "2|0.5000", "3|3.0000"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChunkedCube(t, "1, 2, 3", "strategy: full\n"+tc.rest)
			second := "decimal 922337203685477.5807"
			if tc.rest == "" {
				second = "double 0.5"
			}
			c.srv.Reply(monthOf("1"), measuredRowset(fields, []string{"1"}))
			c.srv.Reply(monthOf("2"), measuredRowset(fields, []string{"2", second}))
			c.srv.Reply(monthOf("3"), measuredRowset(fields, []string{"3", "int 3"}))
			result, err := c.run(t)
			succeeded(t, result, err)
			if got, want := targetColumns(t, c.f, "sales"), []string{"Month bigint NULL", tc.shown}; !slices.Equal(got, want) {
				t.Errorf("the target's columns: got %q, want %q", got, want)
			}
			if got := c.landed("Month", tc.amount); !slices.Equal(got, tc.want) {
				t.Errorf("the target's rows: got %q, want %q", got, tc.want)
			}
		})
	}
}

// A merge loads the same target from a chunked statement as from one sent
// whole, over two runs. Its key is held to one row over all the chunks
// together, and a blank in it fails the run (#286, section 1).
func TestAMergeLoadsFromAnSSASSourceChunkedAndNot(t *testing.T) {
	t.Parallel()
	const strategy = "strategy: merge\nkey: [region, MONTH]\n"
	whole, chunked := newCube(t, strategy), newChunkedCube(t, "1, 2, 3", strategy)
	serve := func(rows ...[]string) {
		whole.serve(cubeMonths, rows...)
		for _, value := range []string{"1", "2", "3"} {
			var of [][]string
			for _, r := range rows {
				if r[0] == value {
					of = append(of, r)
				}
			}
			chunked.month(value, cubeMonths, of...)
		}
	}
	for name, c := range map[string]*cube{"whole": whole, "chunked": chunked} {
		if p := planned(t, func() engine.PlanResult {
			serve([]string{"1", "north", "10.5"}, []string{"1", "south", "20"}, []string{"2", "north", "30"})
			return c.plan(t)
		}(), "sales"); !slices.Equal(p.Key, []string{"Region", "Month"}) || p.Outcome != engine.PlanWouldRun {
			t.Errorf("%s: the plan's key is %q (block %+v)", name, p.Key, p.Block)
		}
		result, err := c.run(t)
		if got := summary(succeeded(t, result, err)); got != "3 3 0 null" {
			t.Errorf("%s: the first run's change summary is %s, want 3 3 0 null", name, got)
		}
	}
	serve([]string{"2", "north", "31"}, []string{"2", "south", "41"}, []string{"3", "east", "50.0001"})
	want := []string{"1|north|10.5000", "1|south|20.0000", "2|north|31.0000", "2|south|41.0000", "3|east|50.0001"}
	for name, c := range map[string]*cube{"whole": whole, "chunked": chunked} {
		result, err := c.run(t)
		if got := summary(succeeded(t, result, err)); got != "3 3 1 null" {
			t.Errorf("%s: the second run's change summary is %s, want 3 3 1 null", name, got)
		}
		if got := c.landed("Month", "Region", "Amount"); !slices.Equal(got, want) {
			t.Errorf("%s: the target's rows:\n got %q\nwant %q", name, got, want)
		}
	}
	// Each chunk's statement answers with its own month and one of month 3.
	chunked.month("1", cubeMonths, []string{"1", "north", "1"}, []string{"3", "east", "2"})
	chunked.month("2", cubeMonths, []string{"2", "", "3"})
	chunked.month("3", cubeMonths, []string{"3", "east", "4"})
	result, err := chunked.run(t)
	if p := failedPipeline(t, result, err, engine.FailCheckFailed); !strings.Contains(p.Error.Message, "column Region is part of the key, and 1 row holds NULL") {
		t.Errorf("a blank in the key: %s", p.Error.Message)
	}
	chunked.month("2", cubeMonths)
	result, err = chunked.run(t)
	if p := failedPipeline(t, result, err, engine.FailCheckFailed); !strings.Contains(p.Error.Message, "Region 'east', Month 3 (2 rows)") {
		t.Errorf("one key in two chunks: %s", p.Error.Message)
	}
	if got := chunked.landed("Month", "Region", "Amount"); !slices.Equal(got, want) {
		t.Errorf("after two failed runs the target's rows are\n %q, want\n %q", got, want)
	}
}
