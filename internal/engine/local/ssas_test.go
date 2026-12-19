package local_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// cubeStatement is the statement of the SSAS pipelines here.
const cubeStatement = "EVALUATE Sales"

// cube is a fake SSAS server and a project that reads it through an
// ordinary source file of type ssas, `cube`, pointed at the fake.
type cube struct {
	srv  *xmlatest.Server
	f    *testdb.Fixture
	dir  string
	vars map[string]string
}

// newCube starts a fake and writes a project with one pipeline, `sales`,
// whose target is the fixture's table `sales`. rest is the pipeline's YAML
// after its source, statement and target.
func newCube(t *testing.T, rest string) *cube {
	t.Helper()
	c := &cube{srv: xmlatest.Start(t, xmlatest.Options{}), f: testdb.New(t)}
	c.dir = writeProject(t, map[string]string{
		"scoot_project.yaml": c.f.ProjectFile(),
		"sources/cube.yaml": fmt.Sprintf("type: ssas\nhost: %s\nport: %d\ndatabase: Sales\nuser: %s\\%s\npassword: {env: CUBE_PASSWORD}\n",
			c.srv.Host(), c.srv.Port(), xmlatest.Domain, xmlatest.User),
		"pipelines/sales.yaml": "source: cube\nlanguage: dax\nquery: " + cubeStatement + "\ntarget: " + c.f.Table("sales") + "\n" + rest,
	})
	c.vars = c.f.Env()
	c.vars["CUBE_PASSWORD"] = xmlatest.Password
	c.vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	return c
}

// serve makes the fake answer the statement with these rows of these fields.
func (c *cube) serve(fields []xmlatest.Field, rows ...[]string) {
	c.srv.Reply(cubeStatement, cubeRowset(fields, rows...))
}

// cubeRowset is a response of these rows: each row's cells under its
// field's element, and a cell given as "" left out, which is how a blank
// arrives.
func cubeRowset(fields []xmlatest.Field, rows ...[]string) string {
	out := make([]string, len(rows))
	for i, cells := range rows {
		var b strings.Builder
		for j, cell := range cells {
			if cell != "" {
				name := xmlatest.ElementName(fields[j].Name)
				b.WriteString("<" + name + ">" + cell + "</" + name + ">")
			}
		}
		out[i] = b.String()
	}
	return xmlatest.Rowset(fields, out...)
}

func (c *cube) run(t *testing.T) (engine.RunResult, error) {
	t.Helper()
	return oracleRun(t, c.vars, c.dir)
}

// landed is every row of the target, each as the given expressions joined
// by "|" with a NULL as "NULL", in the order of that text.
func (c *cube) landed(expressions ...string) []string {
	items := make([]string, len(expressions))
	for i, e := range expressions {
		items[i] = "COALESCE(CONVERT(nvarchar(4000), " + e + "), N'NULL')"
	}
	out := []string{}
	for _, r := range c.f.Query("SELECT " + strings.Join(items, " + N'|' + ") + " AS r FROM " + c.f.Table("sales") + " ORDER BY r") {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

var cubeEveryType = []xmlatest.Field{
	{Name: "Sales[Id]", Type: "xsd:long"},
	{Name: "Sales[Small]", Type: "xsd:int"},
	{Name: "Sales[Ratio]", Type: "xsd:double"},
	{Name: "Sales[Amount]", Type: "xsd:decimal"},
	{Name: "Sales[Customer Name]", Type: "xsd:string"},
	{Name: "[At]", Type: "xsd:dateTime"},
	{Name: "[Ok]", Type: "xsd:boolean"},
}

var cubeEveryTypeTarget = []string{
	"Sales[Id] bigint NULL", "Sales[Small] bigint NULL", "Sales[Ratio] float NULL", "Sales[Amount] decimal(19,4) NULL",
	"Sales[Customer Name] nvarchar(4000) NULL", "[At] datetime2(6) NULL", "[Ok] bit NULL",
}

// The tracer for an SSAS source: a full pipeline loads its target from the
// fake. The target definition is the schema block's, by the declared-types
// table of the spec's section 10, in schema order and every column
// nullable. The statement is sent once, on one connection: nothing is run
// twice or early to learn its columns.
func TestAFullPipelineLoadsItsTargetFromAnSSASSource(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve(cubeEveryType,
		[]string{"1", "-7", "1.E-1", "922337203685477.5807", "Zoë &amp; Ångström", "2024-02-29T13:14:15.123", "true"},
		[]string{"2"},
		[]string{"3", "0", "-2.5", "-0.0001", "0042", "1899-12-31T00:00:00", "false"},
	)

	result, err := c.run(t)
	p := succeeded(t, result, err)
	counts(t, p, 3, 3, 0)
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, cubeEveryTypeTarget) {
		t.Errorf("the target's columns:\n got %q\nwant %q", got, cubeEveryTypeTarget)
	}
	want := []string{
		"1|-7|0.1000000000|922337203685477.5807|Zoë & Ångström|2024-02-29T13:14:15.123000|1",
		"2|NULL|NULL|NULL|NULL|NULL|NULL",
		"3|0|-2.5000000000|-0.0001|0042|1899-12-31T00:00:00|0",
	}
	got := c.landed("[Sales[Id]]]", "[Sales[Small]]]", "CAST([Sales[Ratio]]] AS decimal(20,10))", "[Sales[Amount]]]",
		"[Sales[Customer Name]]]", "CONVERT(nvarchar(30), [[At]]], 126)", "[[Ok]]]")
	if !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}
	if stats := c.srv.Stats(); stats.Statements != 1 || stats.Connections != 1 {
		t.Errorf("the server saw %d statements on %d connections, want 1 on 1", stats.Statements, stats.Connections)
	}
}

// The target definition never comes from row values: a result with no row
// at all makes the same target, and so does one whose strings hold numbers
// and whose every other column is blank.
func TestTheTargetDefinitionOfAnSSASPipelineIsTheSchemaBlocks(t *testing.T) {
	t.Parallel()
	for name, rows := range map[string][][]string{
		"no row":       nil,
		"blank values": {{"", "", "", "", "12", "", ""}, {}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "strategy: full\nallow_empty: true\n")
			c.serve(cubeEveryType, rows...)
			result, err := c.run(t)
			succeeded(t, result, err)
			if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, cubeEveryTypeTarget) {
				t.Errorf("the target's columns:\n got %q\nwant %q", got, cubeEveryTypeTarget)
			}
			if got := rowsIn(t, c.f, "sales"); got != int64(len(rows)) {
				t.Errorf("the target holds %d rows, want %d", got, len(rows))
			}
		})
	}
}

var cubeMonths = []xmlatest.Field{
	{Name: "Month", Type: "xsd:long"}, {Name: "Region", Type: "xsd:string"}, {Name: "Amount", Type: "xsd:decimal"},
}

// Append and group replace load from an SSAS source as full does: from the
// check stage on, the pipeline run is a step 1 pipeline run.
func TestAppendAndGroupReplaceLoadFromAnSSASSource(t *testing.T) {
	t.Parallel()
	first := [][]string{{"1", "north", "10.5"}, {"1", "south", "20"}, {"2", "north", "30"}}
	second := [][]string{{"2", "north", "31"}, {"2", "south", "41"}, {"3", "", "50.0001"}}
	for strategy, want := range map[string][]string{
		"strategy: append\n": {
			"1|north|10.5000", "1|south|20.0000", "2|north|30.0000", "2|north|31.0000", "2|south|41.0000", "3|NULL|50.0001",
		},
		"strategy: group_replace\ngroup_by: [month]\n": {
			"1|north|10.5000", "1|south|20.0000", "2|north|31.0000", "2|south|41.0000", "3|NULL|50.0001",
		},
	} {
		t.Run(strings.Fields(strategy)[1], func(t *testing.T) {
			t.Parallel()
			c := newCube(t, strategy)
			c.serve(cubeMonths, first...)
			result, err := c.run(t)
			succeeded(t, result, err)

			c.serve(cubeMonths, second...)
			result, err = c.run(t)
			p := succeeded(t, result, err)
			if p.RowsExtracted == nil || *p.RowsExtracted != 3 {
				t.Errorf("the second run extracted %v rows, want 3", p.RowsExtracted)
			}
			if got := c.landed("Month", "Region", "Amount"); !slices.Equal(got, want) {
				t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// A declared type outside the closed list is refused as it is for Oracle,
// before any row is read and with nothing made.
func TestAnUnsupportedDeclaredTypeIsRefused(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	fields := []xmlatest.Field{
		{Name: "Id", Type: "xsd:long"}, {Name: "Big", Type: "xsd:unsignedLong"}, {Name: "Blob", Type: "xsd:base64Binary"},
	}
	c.serve(fields, []string{"1", "2", "AAEC"})

	result, err := c.run(t)
	message := failedPipeline(t, result, err, engine.BlockRefusedType).Error.Message
	says(t, message, "column Big is xsd:unsignedLong", "column Blob is xsd:base64Binary")
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}

// A failed read fails the extract and leaves the target as it was: a
// decimal with more than four decimal places, which is named by its column
// and not rounded, and a statement that ends in error after its last row.
func TestAFailedReadOfAnSSASStatementLeavesTheTargetAsItWas(t *testing.T) {
	t.Parallel()
	good := cubeRowset(cubeMonths, []string{"1", "north", "10.5"})
	for name, failing := range map[string]struct{ document, says string }{
		"a decimal past four places": {cubeRowset(cubeMonths, []string{"2", "north", "1.5"}, []string{"2", "south", "0.12345"}), "column Amount"},
		"an error after the last row": {
			strings.Replace(cubeRowset(cubeMonths, []string{"2", "north", "1.5"}), "</root>", `<Exception xmlns="urn:schemas-microsoft-com:xml-analysis:exception"/></root>`, 1), "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "strategy: full\n")
			c.srv.Reply(cubeStatement, good)
			result, err := c.run(t)
			succeeded(t, result, err)

			c.srv.Reply(cubeStatement, failing.document)
			result, err = c.run(t)
			message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
			says(t, message, "cube", failing.says)
			if strings.Contains(message, "0.12345") {
				t.Errorf("the error holds the value: %s", message)
			}
			if got, want := c.landed("Month", "Region", "Amount"), []string{"1|north|10.5000"}; !slices.Equal(got, want) {
				t.Errorf("the target's rows: got %q, want %q", got, want)
			}
		})
	}
}

// INF and NaN are read, and it is the check before writing that refuses
// them, as it refuses any float that is not finite.
func TestInfinityFromAnSSASSourceIsLeftToTheCheckStage(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	fields := []xmlatest.Field{{Name: "Id", Type: "xsd:long"}, {Name: "Ratio", Type: "xsd:double"}}
	c.serve(fields, []string{"1", "INF"}, []string{"2", "NaN"}, []string{"3", "1.5"})

	result, err := c.run(t)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "Ratio")
	if p.RowsExtracted == nil || *p.RowsExtracted != 3 {
		t.Errorf("the extract read %v rows, want 3", p.RowsExtracted)
	}
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}

// A statement the server refuses before any schema block fails the pipeline
// before its extract: no stage runs and nothing is made.
func TestAStatementTheServerRefusesStartsNoExtract(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(c.vars), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: c.dir})
	failedPipeline(t, result, err, engine.BlockSourceMetadataFailed)
	for _, kind := range sink.kinds() {
		if strings.HasPrefix(kind, string(engine.EventStageFinished)) {
			t.Errorf("a stage ran: %s", kind)
		}
	}
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}

// A server that refuses the login is a source that cannot be reached, as for
// any other source, and the error does not hold the password.
func TestAnSSASSourceThatRefusesTheLoginIsUnreachable(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.vars["CUBE_PASSWORD"] = "not-the-password"
	result, err := c.run(t)
	message := failedPipeline(t, result, err, engine.BlockSourceUnreachable).Error.Message
	if strings.Contains(message, "not-the-password") {
		t.Errorf("the error holds the password: %s", message)
	}
}

// `plan` and `doctor` do not read an SSAS source yet: each says so, and
// nothing is sent.
func TestPlanAndDoctorDoNotReadAnSSASSourceYet(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	const says = "cannot read an ssas source yet"

	planned, err := oraclePlan(t, c.vars, c.dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := blockedBy(t, planned, "sales", engine.BlockSourceMetadataFailed); p.Block != nil && !strings.Contains(p.Block.Message, says) {
		t.Errorf("plan's block: %s", p.Block.Message)
	}
	checked, err := doctor(t, c.vars, engine.DoctorRequest{ProjectDir: c.dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, checked, engine.CheckSourceConnects, "cube"); c.OK || !strings.Contains(c.Message, says) {
		t.Errorf("source_connects of cube: %+v", c)
	}
	if stats := c.srv.Stats(); stats.Connections != 0 {
		t.Errorf("the server saw %d connections, want none", stats.Connections)
	}
}

// The read-only guard refuses a pipeline before anything is connected to: the
// hosts here do not exist, and no variable they need is set.
func TestWhatTheReadOnlyGuardRefusesIsNeverSent(t *testing.T) {
	t.Parallel()
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":   projectFile,
		"sources/cube.yaml":    "type: ssas\nhost: ssas.invalid\ndatabase: Sales\nuser: reader\npassword: {env: CUBE_PASSWORD}\n",
		"pipelines/batch.yaml": "source: cube\nlanguage: dax\nquery: EVALUATE Sales; EVALUATE Other\ntarget: stg.batch\nstrategy: full\n",
		"pipelines/chunk.yaml": "source: cube\nlanguage: mdx\nquery: SELECT FROM [S] WHERE [D].&[<<chunk:raw>>]\nchunks: {query: CLEAR CALCULATIONS}\ntarget: stg.chunk\nstrategy: full\n",
		"pipelines/write.yaml": "source: cube\nlanguage: mdx\nquery: UPDATE CUBE [S] SET ([Measures].[A]) = 0\ntarget: stg.write\nstrategy: full\n",
	})
	validated, err := validate(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	var refused []string
	for _, p := range validated.Problems {
		refused = append(refused, p.Path)
	}
	if want := []string{"pipelines/batch.yaml", "pipelines/chunk.yaml", "pipelines/write.yaml"}; !slices.Equal(refused, want) {
		t.Fatalf("validate refuses %v, want %v", refused, want)
	}

	_, planErr := oraclePlan(t, nil, dir)
	_, runErr := oracleRun(t, nil, dir)
	for operation, err := range map[string]error{"plan": planErr, "run": runErr} {
		if got := engineError(t, err, engine.CodeInvalidProject).Problems; !slices.Equal(got, validated.Problems) {
			t.Errorf("%s refuses %+v, want what validate refuses: %+v", operation, got, validated.Problems)
		}
	}
}

// The trace: with SCOOT_XMLA_TRACE naming a file, the plaintext the client
// sent and received is written to it; the run warns that the file holds real
// names and data; the password is not in it (spec #123, section 13).
func TestSCOOTXMLATraceWritesTheWireToTheNamedFile(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve([]xmlatest.Field{{Name: "Sales[Customer Name]", Type: "xsd:string"}}, []string{"Zoë Ångström"})
	file := filepath.Join(t.TempDir(), "wire.trace")
	c.vars["SCOOT_XMLA_TRACE"] = file

	sink := &events{}
	eng := local.New(engine.Options{LookupEnv: env(c.vars), Sink: sink, MinLevel: engine.LevelInfo})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: c.dir})
	succeeded(t, result, err)

	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("no trace file: %v", err)
	}
	for _, want := range []string{cubeStatement, "Customer Name", "Zoë Ångström"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the trace lacks %q", want)
		}
	}
	if strings.Contains(string(got), xmlatest.Password) {
		t.Error("the trace holds the password")
	}
	warned := false
	sink.mu.Lock()
	for _, ev := range sink.list {
		if ev.Level == engine.LevelWarn && strings.Contains(ev.Message, file) && strings.Contains(ev.Message, "real names and data") {
			warned = true
		}
		if strings.Contains(ev.Message, xmlatest.Password) {
			t.Errorf("an event holds the password: %s", ev.Message)
		}
	}
	sink.mu.Unlock()
	if !warned {
		t.Errorf("no warning that the trace file holds real names and data; events: %v", sink.kinds())
	}
}

func TestWithoutSCOOTXMLATraceNothingIsTracedAndNothingWarns(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve([]xmlatest.Field{{Name: "Sales[Id]", Type: "xsd:long"}}, []string{"1"})
	sink := &events{}
	eng := local.New(engine.Options{LookupEnv: env(c.vars), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: c.dir})
	succeeded(t, result, err)
	sink.mu.Lock()
	defer sink.mu.Unlock()
	for _, ev := range sink.list {
		if strings.Contains(ev.Message, "real names and data") {
			t.Errorf("a trace warning without the variable: %s", ev.Message)
		}
	}
}
