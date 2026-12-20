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
	return newCubeOn(t, xmlatest.Options{}, "", rest)
}

// newCubeOn is newCube with a fake of these options, and a source that names
// the instance in place of the fake's port when one is given.
func newCubeOn(t *testing.T, opts xmlatest.Options, instance, rest string) *cube {
	t.Helper()
	c := &cube{srv: xmlatest.Start(t, opts), f: testdb.New(t)}
	at := fmt.Sprintf("port: %d", c.srv.Port())
	if instance != "" {
		at = "instance: " + instance
	}
	c.dir = writeProject(t, map[string]string{
		"scoot_project.yaml": c.f.ProjectFile(),
		"sources/cube.yaml": fmt.Sprintf("type: ssas\nhost: %s\n%s\ndatabase: Sales\nuser: %s\\%s\npassword: {env: CUBE_PASSWORD}\n",
			c.srv.Host(), at, xmlatest.Domain, xmlatest.User),
	})
	c.pipeline(t, "sales", cubeStatement, rest)
	c.vars = c.f.Env()
	c.vars["CUBE_PASSWORD"] = xmlatest.Password
	c.vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	return c
}

// pipeline writes a pipeline of this name that sends this statement and whose
// target is the fixture's table of the same name. rest is as newCube has it.
func (c *cube) pipeline(t *testing.T, name, statement, rest string) {
	t.Helper()
	dir := filepath.Join(c.dir, "pipelines")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := "source: cube\nlanguage: dax\nquery: " + statement + "\ntarget: " + c.f.Table(name) + "\n" + rest
	if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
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

func (c *cube) plan(t *testing.T) engine.PlanResult {
	t.Helper()
	result, err := oraclePlan(t, c.vars, c.dir)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// schemaBlockOnly is the start of a rowset's document, up to the end of its
// schema block.
func schemaBlockOnly(t *testing.T, document string) string {
	t.Helper()
	const end = "</xsd:schema>"
	before, _, found := strings.Cut(document, end)
	if !found {
		t.Fatal("the document has no schema block")
	}
	return before + end
}

// written is each column of a planned definition as targetColumns writes a
// live one.
func written(definition []engine.DefinitionColumn) []string {
	var out []string
	for _, c := range definition {
		null := "NOT NULL"
		if c.Nullable {
			null = "NULL"
		}
		out = append(out, c.Column+" "+c.Type+" "+null)
	}
	return out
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
	"Id bigint NULL", "Small bigint NULL", "Ratio float NULL", "Amount decimal(19,4) NULL",
	"Customer Name nvarchar(4000) NULL", "At datetime2(6) NULL", "Ok bit NULL",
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
	got := c.landed("Id", "Small", "CAST(Ratio AS decimal(20,10))", "Amount",
		"[Customer Name]", "CONVERT(nvarchar(30), [At], 126)", "Ok")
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

// A run tries a login the server refuses once, however many pipelines read
// the source: a wrong password is one bad login, not one for each pipeline,
// and does not lock the account (SSAS spec #123, user story 20). The
// pipelines after the first fail with the same error without connecting.
func TestARunTriesAnSSASLoginThatIsRefusedOnce(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.pipeline(t, "months", "EVALUATE Months", "strategy: full\n")
	c.pipeline(t, "years", "EVALUATE Years", "strategy: full\n")
	c.vars["CUBE_PASSWORD"] = "not-the-password"
	result, err := c.run(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pipelines) != 3 {
		t.Fatalf("%d pipeline runs, want 3", len(result.Pipelines))
	}
	first := result.Pipelines[0].Error
	for _, p := range result.Pipelines {
		if p.Error == nil || p.Error.Code != engine.BlockSourceUnreachable {
			t.Fatalf("%s: error %+v, want %s", p.Pipeline, p.Error, engine.BlockSourceUnreachable)
		}
		if p.Error.Message != first.Message {
			t.Errorf("%s fails with %q, want the first pipeline's error: %q", p.Pipeline, p.Error.Message, first.Message)
		}
	}
	if !strings.Contains(first.Message, "closed the connection during login") {
		t.Errorf("the error is not a refused login's: %s", first.Message)
	}
	if stats := c.srv.Stats(); stats.Connections != 1 || stats.Refusals != 1 {
		t.Errorf("the server saw %d connections and refused %d logins, want 1 and 1", stats.Connections, stats.Refusals)
	}
}

// A source that could not be reached is tried again for the next pipeline,
// since it may have come back: only a refusal is remembered.
func TestARunTriesAnSSASSourceThatWasUnreachableAgainForTheNextPipeline(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.pipeline(t, "months", "EVALUATE Months", "strategy: full\n")
	// No statement is served, so each pipeline fails after it has connected.
	result, err := c.run(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pipelines) != 2 {
		t.Fatalf("%d pipeline runs, want 2", len(result.Pipelines))
	}
	if stats := c.srv.Stats(); stats.Connections != 2 || stats.Logins != 2 {
		t.Errorf("the server saw %d connections and %d logins, want 2 and 2", stats.Connections, stats.Logins)
	}
}

// Plan sends the statement and stops at the schema block. The fake here sends
// that block and then nothing, with the response never ended, so a plan that
// waited for a row would not return. Two pipelines of one source each have
// their statement sent, and every connection is closed. Run then makes the
// target plan showed.
func TestPlanOfAnSSASPipelineStopsAtTheSchemaBlockAndAgreesWithRun(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\ncolumns: {customer name: {type: nvarchar(40)}, id: {nullable: false}}\n")
	c.pipeline(t, "months", "EVALUATE Months", "strategy: group_replace\ngroup_by: [month]\nclustered_index: [amount, MONTH]\n")
	document := cubeRowset(cubeEveryType, []string{"1", "-7", "0.5", "1.5", "Ann", "2024-02-29T13:14:15", "true"})
	months := cubeRowset(cubeMonths, []string{"1", "north", "10.5"})
	c.srv.Stall(cubeStatement, schemaBlockOnly(t, document))
	c.srv.Stall("EVALUATE Months", schemaBlockOnly(t, months))

	result := c.plan(t)
	c.srv.AwaitDisconnect(t)
	if stats := c.srv.Stats(); stats.Statements != 2 || stats.Connections != 2 {
		t.Errorf("the server saw %d statements on %d connections, want 2 on 2", stats.Statements, stats.Connections)
	}
	if want := (engine.PlanSummary{Selected: 2, WouldRun: 2, Warnings: 1}); result.Summary != want {
		t.Errorf("summary = %+v, want %+v", result.Summary, want)
	}
	if exists(t, c.f, "sales") || exists(t, c.f, "months") {
		t.Error("plan created a table")
	}
	sales, grouped := planned(t, result, "sales"), planned(t, result, "months")
	if !sales.FirstRun || sales.Action == nil || *sales.Action != engine.ActionCreateTable || len(sales.Warnings) != 0 {
		t.Errorf("sales: %+v", sales)
	}
	if !slices.Equal(grouped.GroupBy, []string{"Month"}) || !slices.Equal(grouped.ClusteredIndex, []string{"Amount", "Month"}) {
		t.Errorf("months: group_by %q, clustered_index %q", grouped.GroupBy, grouped.ClusteredIndex)
	}
	if len(grouped.Warnings) != 1 || grouped.Warnings[0].Code != engine.WarnUnknownStringLength ||
		grouped.Warnings[0].Column == nil || *grouped.Warnings[0].Column != "Region" {
		t.Errorf("months: warnings %+v, want unknown_string_length on Region", grouped.Warnings)
	}

	c.srv.Reply(cubeStatement, document)
	c.srv.Reply("EVALUATE Months", months)
	ran, err := c.run(t)
	everySucceeded(t, ran, err)
	for _, p := range []engine.PipelinePlan{sales, grouped} {
		if made, shown := targetColumns(t, c.f, p.Pipeline), written(p.Definition); !slices.Equal(made, shown) {
			t.Errorf("%s: run made\n     %q\nplan showed\n     %q", p.Pipeline, made, shown)
		}
	}
}

// Every key of a pipeline takes a column's short name, or the one rename
// gives it, and run loads the target under the names plan showed: the server's
// appear nowhere in the plan.
func TestAnSSASPipelineUsesTheShortAndRenamedColumnNames(t *testing.T) {
	t.Parallel()
	const year, code = "[Date].[Calendar].[Year].[MEMBER_CAPTION]", "[Date].[Calendar].[Year].[Code]"
	c := newCube(t, "strategy: group_replace\ngroup_by: [year]\nclustered_index: [YEAR, region code]\n"+
		"columns: {year: {type: nvarchar(4)}, region code: {type: nvarchar(20)}, budget: {nullable: false}}\n"+
		"rename: {\"Region[Code]\": Region Code, \"[Measures].[Amount]\": Budget}\n")
	fields := []xmlatest.Field{
		{Name: year, Type: "xsd:string"}, {Name: code, Type: "xsd:long"}, {Name: "Region[Code]", Type: "xsd:string"},
		{Name: "Sales[Amount]", Type: "xsd:decimal"}, {Name: "[Measures].[Amount]", Type: "xsd:decimal"},
	}
	c.serve(fields, []string{"2024", "24", "0042", "10.5", "11"}, []string{"2025", "25", "0043", "", "12"})

	p := planned(t, c.plan(t), "sales")
	want := []string{"Year nvarchar(4) NULL", "Year Code bigint NULL", "Region Code nvarchar(20) NULL", "Amount decimal(19,4) NULL", "Budget decimal(19,4) NOT NULL"}
	if got := written(p.Definition); p.Block != nil || !slices.Equal(got, want) {
		t.Fatalf("plan shows %q (block %+v), want %q", got, p.Block, want)
	}
	if !slices.Equal(p.GroupBy, []string{"Year"}) || !slices.Equal(p.ClusteredIndex, []string{"Year", "Region Code"}) {
		t.Errorf("group_by %q, clustered_index %q", p.GroupBy, p.ClusteredIndex)
	}
	if shown := fmt.Sprintf("%+v", p); strings.Contains(shown, "MEMBER_CAPTION") || strings.Contains(shown, "[Amount]") {
		t.Errorf("plan shows a server name: %s", shown)
	}

	ran, err := c.run(t)
	succeeded(t, ran, err)
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
		t.Errorf("run made %q, plan showed %q", got, want)
	}
	if got, want := c.landed("Year", "[Year Code]", "[Region Code]", "Amount", "Budget"),
		[]string{"2024|24|0042|10.5000|11.0000", "2025|25|0043|NULL|12.0000"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}
}

// Against a target that exists, plan shows the action and the definition
// changes run then makes: none for the same schema block, and each changed,
// added and removed column for another.
func TestPlanOfALaterSSASRunShowsWhatRunDoes(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve(cubeMonths, []string{"1", "north", "10.5"})
	ran, err := c.run(t)
	succeeded(t, ran, err)

	same := planned(t, c.plan(t), "sales")
	if same.Action == nil || *same.Action != engine.ActionTruncateAndSwitch || len(same.DefinitionChanges) != 0 || same.FirstRun {
		t.Errorf("the same schema block: %+v", same)
	}

	c.serve([]xmlatest.Field{{Name: "Month", Type: "xsd:string"}, {Name: "Amount", Type: "xsd:decimal"}, {Name: "Closed", Type: "xsd:boolean"}},
		[]string{"2024-01", "11", "true"})
	p := planned(t, c.plan(t), "sales")
	if p.Action == nil || *p.Action != engine.ActionReplaceTable || !p.GrantsLost || p.TargetRows == nil || *p.TargetRows != 1 {
		t.Errorf("another schema block: %+v", p)
	}
	var changes []string
	for _, change := range p.DefinitionChanges {
		changes = append(changes, string(change.Change)+" "+*change.Column)
	}
	slices.Sort(changes)
	if want := []string{"column_added Closed", "column_removed Region", "type_changed Month"}; !slices.Equal(changes, want) {
		t.Errorf("changes %q, want %q", changes, want)
	}
	ran, err = c.run(t)
	succeeded(t, ran, err)
	if got, want := targetColumns(t, c.f, "sales"), []string{"Month nvarchar(4000) NULL", "Amount decimal(19,4) NULL", "Closed bit NULL"}; !slices.Equal(got, want) {
		t.Errorf("the target's columns: got %q, want %q", got, want)
	}
}

// Step 1's blocks apply to an SSAS pipeline as they stand, in plan and in run
// with the same words. What the server refused carries its code and message.
func TestPlanBlocksAnSSASPipelineAsRunFailsIt(t *testing.T) {
	t.Parallel()
	big := []xmlatest.Field{{Name: "Id", Type: "xsd:long"}, {Name: "Big", Type: "xsd:unsignedLong"}}
	twins := []xmlatest.Field{{Name: "Id", Type: "xsd:long"}, {Name: "ID", Type: "xsd:long"}}
	joined := []xmlatest.Field{{Name: "Sales[Amount]", Type: "xsd:decimal"}, {Name: "Budget[Amount]", Type: "xsd:decimal"}}
	for name, tc := range map[string]struct {
		opts     xmlatest.Options
		password string
		rest     string
		document string
		code     engine.PipelineErrorCode
		says     []string
	}{
		"a refused login": {password: "not-the-password", document: cubeRowset(cubeMonths), code: engine.BlockSourceUnreachable, says: []string{"cube"}},
		"an unknown database": {
			opts: xmlatest.Options{Databases: []string{"Other"}}, document: cubeRowset(cubeMonths),
			code: engine.BlockSourceMetadataFailed, says: []string{"0xC1180001", "or the database does not exist"},
		},
		"a refused statement": {
			document: xmlatest.Fault(xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}),
			code:     engine.BlockSourceMetadataFailed, says: []string{"0xC1010009", "Failed to resolve name 'Salez'."},
		},
		"a refused type":                       {document: cubeRowset(big), code: engine.BlockRefusedType, says: []string{"column Big is xsd:unsignedLong"}},
		"an override of no column":             {document: cubeRowset(cubeMonths), rest: "columns: {Regoin: {type: nvarchar(20)}}\n", code: engine.BlockOverrideColumnMissing, says: []string{"Regoin"}},
		"two names alike":                      {document: cubeRowset(twins), code: engine.BlockInvalidColumnNames, says: []string{"ID"}},
		"two columns that shorten to one name": {document: cubeRowset(joined), code: engine.BlockColumnNameCollision, says: []string{"Sales[Amount]", "Budget[Amount]"}},
		"a rename of no column": {
			document: cubeRowset(joined), rest: "rename: {\"Budget[Amuont]\": Budget}\n", code: engine.BlockRenameColumnMissing,
			says: []string{"Budget[Amuont]", "Budget[Amount]"},
		},
		"a grouping column not there": {document: cubeRowset(cubeMonths), rest: "group_by: [Year]\n", code: engine.BlockInvalidGroupBy, says: []string{"Year"}},
		"an index column not there":   {document: cubeRowset(cubeMonths), rest: "clustered_index: [Year]\n", code: engine.BlockInvalidClusteredIndex, says: []string{"Year"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			strategy := "strategy: full\n"
			if strings.HasPrefix(tc.rest, "group_by") {
				strategy = "strategy: group_replace\n"
			}
			c := newCubeOn(t, tc.opts, "", strategy+tc.rest)
			if tc.password != "" {
				c.vars["CUBE_PASSWORD"] = tc.password
			}
			c.srv.Reply(cubeStatement, tc.document)

			p := blockedBy(t, c.plan(t), "sales", tc.code)
			c.srv.AwaitDisconnect(t)
			if p.Block == nil {
				t.FailNow()
			}
			says(t, p.Block.Message, tc.says...)
			if tc.password != "" && strings.Contains(p.Block.Message, tc.password) {
				t.Errorf("the block holds the password: %s", p.Block.Message)
			}
			ran, err := c.run(t)
			if got := failedPipeline(t, ran, err, tc.code).Error.Message; got != p.Block.Message {
				t.Errorf("run says\n     %q\nplan said\n     %q", got, p.Block.Message)
			}
		})
	}
}

// A source that cannot be opened is tried once however many pipelines read
// it: a wrong password is one bad login, not one for each.
func TestPlanTriesAnSSASSourceThatRefusesTheLoginOnce(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.pipeline(t, "months", "EVALUATE Months", "strategy: full\n")
	c.vars["CUBE_PASSWORD"] = "not-the-password"
	result := c.plan(t)
	blockedBy(t, result, "sales", engine.BlockSourceUnreachable)
	blockedBy(t, result, "months", engine.BlockSourceUnreachable)
	if stats := c.srv.Stats(); stats.Connections != 1 {
		t.Errorf("the server saw %d connections, want 1", stats.Connections)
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

// Cancelling the run stops an SSAS extract promptly while the table
// function waits on an empty queue: the server sent the schema block and
// then nothing. The pipeline run is interrupted, the socket is closed and
// the target is as it was (SSAS spec #123, sections 6 and 8).
func TestCancellingARunStopsAnSSASExtractThatWaitsOnTheServer(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	good := cubeRowset(cubeMonths, []string{"1", "north", "10.5"})
	c.srv.Reply(cubeStatement, good)
	result, err := c.run(t)
	succeeded(t, result, err)

	// The schema block, and no row after it.
	c.srv.Stall(cubeStatement, good[:strings.Index(good, "<row>")])
	run := runCancelling(t, env(c.vars), engine.RunRequest{ProjectDir: c.dir}, func(ev engine.Event, cancel func()) {
		if during(ev, engine.StageExtract, "sales") {
			cancel()
		}
	})
	if run.err != nil {
		t.Fatalf("a cancelled run returned an error: %v", run.err)
	}
	run.inTime(t)
	if got := outcomes(run.result); got != "sales:interrupted" || run.result.Outcome != engine.OutcomeInterrupted {
		t.Errorf("the run is %s with %s", run.result.Outcome, got)
	}
	c.srv.AwaitDisconnect(t)
	if got, want := c.landed("Month", "Region", "Amount"), []string{"1|north|10.5000"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows: got %q, want %q", got, want)
	}
}

// A source's time_limit_minutes and a pipeline's own are taken by a run:
// under either, a statement that is answered in time loads as ever.
func TestAnSSASPipelineRunsUnderATimeLimit(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\ntime_limit_minutes: 1\n")
	c.serve(cubeMonths, []string{"1", "north", "10.5"})
	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 1, 1, 0)
}
