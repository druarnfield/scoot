package local_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// An MDX measure column declares no type, and column overrides on an SSAS
// pipeline (SSAS spec #123, section 10).

// mdxStatement is the statement of the MDX pipelines here.
const mdxStatement = "SELECT [Measures].MEMBERS ON 0, [Product].[Product Categories].MEMBERS ON 1 FROM [Adventure Works]"

// mdx makes the pipeline `sales` an MDX one. rest is as newCube has it.
func (c *cube) mdx(t *testing.T, rest string) {
	t.Helper()
	text := fmt.Sprintf("source: cube\nlanguage: mdx\nquery: %q\ntarget: %s\n%s", mdxStatement, c.f.Table("sales"), rest)
	if err := os.WriteFile(filepath.Join(c.dir, "pipelines", "sales.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// measuredRowset is a response whose undeclared fields carry typed cells:
// such a cell is written "type text", the type as its xsi:type without the
// xsd prefix, and a cell of type string carries no xsi:type, as SSAS writes
// one. A cell of a declared field is its text, and "" is a blank.
func measuredRowset(fields []xmlatest.Field, rows ...[]string) string {
	out := make([]string, len(rows))
	for i, cells := range rows {
		var b strings.Builder
		for j, cell := range cells {
			name, attr := xmlatest.ElementName(fields[j].Name), ""
			if cell == "" {
				continue
			}
			if fields[j].Type == "" {
				typ, text, _ := strings.Cut(cell, " ")
				if cell = text; typ != "string" {
					attr = ` xsi:type="xsd:` + typ + `"`
				}
			}
			b.WriteString("<" + name + attr + ">" + cell + "</" + name + ">")
		}
		out[i] = b.String()
	}
	return xmlatest.Rowset(fields, out...)
}

// The server's names of the two columns, and the target column names they
// shorten to, which are what plan shows, an override names and scoot's own
// errors give.
const (
	captionColumn = "[Product].[Category].[Category].[MEMBER_CAPTION]"
	amountColumn  = "[Measures].[Amount]"
	captionName   = "Category"
	amountName    = "Amount"
)

var captionAndAmount = []xmlatest.Field{{Name: captionColumn, Type: "xsd:string"}, {Name: amountColumn}}

// bracketed is a column name as a T-SQL statement writes it.
func bracketed(name string) string { return "[" + strings.ReplaceAll(name, "]", "]]") + "]" }

// With no override an undeclared column lands as float, every numeric cell
// converted to a double, and plan warns undeclared_type, naming the column:
// the warning says what a currency measure passes through and the override
// that reads it exactly. Plan reads no row to say so.
func TestAnUndeclaredMeasureLandsAsFloatAndPlanWarns(t *testing.T) {
	t.Parallel()
	c := newCube(t, "")
	c.mdx(t, "strategy: full\n")
	document := measuredRowset(captionAndAmount,
		[]string{"Accessories", "decimal 700759.96"}, []string{"Bikes", "int 3"}, []string{"Clothing", "double 1.E-1"}, []string{"Components"})
	c.srv.Stall(mdxStatement, schemaBlockOnly(t, document))

	sales := planned(t, c.plan(t), "sales")
	want := []string{captionName + " nvarchar(4000) NULL", amountName + " float NULL"}
	if got := written(sales.Definition); !slices.Equal(got, want) {
		t.Errorf("plan showed %q, want %q", got, want)
	}
	var undeclared []engine.Warning
	for _, w := range sales.Warnings {
		if w.Code == engine.WarnUndeclaredType {
			undeclared = append(undeclared, w)
		}
	}
	if len(undeclared) != 1 || undeclared[0].Column == nil || *undeclared[0].Column != amountName {
		t.Fatalf("warnings: %+v, want undeclared_type on %s", sales.Warnings, amountName)
	}
	says(t, undeclared[0].Message, amountName, "float", "a currency measure passes through a double", "decimal(19,4)", "exactly")

	c.srv.Reply(mdxStatement, document)
	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 4, 4, 0)
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
		t.Errorf("the target's columns: got %q, want %q", got, want)
	}
	got := c.landed(bracketed(captionName), "CAST("+bracketed(amountName)+" AS decimal(20,4))")
	if want := []string{"Accessories|700759.9600", "Bikes|3.0000", "Clothing|0.1000", "Components|NULL"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows: got %q, want %q", got, want)
	}
}

var everyMeasure = []xmlatest.Field{
	{Name: "Id", Type: "xsd:long"}, {Name: "[Measures].[Amount]"}, {Name: "[Measures].[Label]"},
	{Name: "[Measures].[At]"}, {Name: "[Measures].[Qty]"}, {Name: "[Measures].[Ratio]"},
}

// An override names a column by its target column name, ignoring case, as
// for every other source.
const everyMeasureOverrides = `columns:
  Amount: {type: "decimal(19,4)"}
  label: {type: nvarchar(30), nullable: false}
  At: {type: datetime2(3)}
  Qty: {type: int}
  Ratio: {type: real}
`

// An override on an undeclared column picks what the engine reads from each
// cell, and the column's type comes from the override: a decimal is read
// exactly from the printed text of a decimal or integer cell, a string
// keeps each cell as printed, and a date takes date cells. The override
// silences the warning, and plan and run agree.
func TestAColumnOverrideDecidesHowAnUndeclaredMeasureIsRead(t *testing.T) {
	t.Parallel()
	c := newCube(t, "")
	c.mdx(t, "strategy: full\n"+everyMeasureOverrides)
	document := measuredRowset(everyMeasure,
		// A fixed decimal no double holds, and cells of other types.
		[]string{"1", "decimal 922337203685477.5807", "double 1.E-1", "dateTime 2024-02-29T13:14:15.123", "short 7", "double 0.5"},
		[]string{"2", "long 123456789012345", "string Sprocket &amp; Co", "", "decimal 12.0", "int 2"},
		[]string{"3", "", "dateTime 2024-01-02T00:00:00", "dateTime 1899-12-31T00:00:00", "", ""},
		[]string{"4", "decimal -0.0001", "short 007", "", "long -2147483648", "decimal 0.25"},
	)
	c.srv.Stall(mdxStatement, schemaBlockOnly(t, document))
	sales := planned(t, c.plan(t), "sales")
	if len(sales.Warnings) != 0 {
		t.Errorf("plan warns of overridden columns: %+v", sales.Warnings)
	}
	want := []string{
		"Id bigint NULL", "Amount decimal(19,4) NULL", "Label nvarchar(30) NOT NULL",
		"At datetime2(3) NULL", "Qty int NULL", "Ratio real NULL",
	}
	if got := written(sales.Definition); !slices.Equal(got, want) {
		t.Errorf("plan showed %q\n      want %q", got, want)
	}

	c.srv.Reply(mdxStatement, document)
	result, err := c.run(t)
	succeeded(t, result, err)
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
		t.Errorf("the target's columns:\n got %q\nwant %q", got, want)
	}
	got := c.landed("Id", "Amount", "Label", "CONVERT(nvarchar(30), [At], 126)", "Qty", "CAST(Ratio AS decimal(9,2))")
	wantRows := []string{
		"1|922337203685477.5807|1.E-1|2024-02-29T13:14:15.123|7|0.50",
		"2|123456789012345.0000|Sprocket & Co|NULL|12|2.00",
		"3|NULL|2024-01-02T00:00:00|1899-12-31T00:00:00|NULL|NULL",
		"4|-0.0001|007|NULL|-2147483648|0.25",
	}
	if !slices.Equal(got, wantRows) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, wantRows)
	}
}

// A cell that does not fit how its column is read fails the extract, with
// no override and under each family of override: the error names the
// column, the row and the cell's type and never holds the cell's value, and
// no target is made.
func TestAMeasureCellThatDoesNotFitFailsTheExtract(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		override, cell, cellType, value string
	}{
		"no override, a string":    {"", "string Sprocket", "a string cell", "Sprocket"},
		"no override, a date":      {"", "dateTime 2024-01-02T00:00:00", "a date cell", "2024-01-02"},
		"no override, a boolean":   {"", "boolean true", "a boolean cell", "true"},
		"decimal, a double":        {"decimal(19,4)", "double 1.25", "a double cell", "1.25"},
		"decimal, too many places": {"decimal(19,4)", "decimal 0.12345", "more than 4 decimal places", "0.12345"},
		"int, a fraction":          {"int", "decimal 1.5", "more than 0 decimal places", "1.5"},
		"datetime2, a number":      {"datetime2(6)", "double 45000.5", "a double cell", "45000.5"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rest := "strategy: full\n"
			if c.override != "" {
				rest += fmt.Sprintf("columns: {%q: {type: %q}}\n", amountName, c.override)
			}
			cube := newCube(t, "")
			cube.mdx(t, rest)
			first := "decimal 1.0"
			if strings.HasPrefix(c.override, "datetime2") {
				first = "dateTime 2024-01-01T00:00:00"
			}
			cube.srv.Reply(mdxStatement, measuredRowset(captionAndAmount, []string{"Accessories", first}, []string{"Bikes"}, []string{"Clothing", c.cell}))
			result, err := cube.run(t)
			message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
			says(t, message, "column "+amountName+",", "row 3", c.cellType)
			if strings.Contains(message, c.value) {
				t.Errorf("the error holds the cell's value: %s", message)
			}
			if exists(t, cube.f, "sales") {
				t.Error("the target was created")
			}
		})
	}
}

// On a declared column the reader still parses by the server's type and
// DuckDB converts to the override: a text month key keeps its leading zeros
// unless the author overrides it to a number, and a value that does not
// convert is a violation of the check before writing, as it is for Oracle.
func TestAnOverrideOnADeclaredSSASColumnIsConvertedByDuckDB(t *testing.T) {
	t.Parallel()
	fields := []xmlatest.Field{{Name: "Month", Type: "xsd:string"}, {Name: "Amount", Type: "xsd:decimal"}}
	rows := [][]string{{"01", "10.26"}, {"12", "-0.0001"}}
	for name, c := range map[string]struct {
		rest    string
		columns []string
		rows    []string
	}{
		"no override": {"", []string{"Month nvarchar(4000) NULL", "Amount decimal(19,4) NULL"}, []string{"01|10.2600", "12|-0.0001"}},
		"overridden": {
			"columns: {month: {type: int, nullable: false}, Amount: {type: \"decimal(10,1)\"}}\n",
			[]string{"Month int NOT NULL", "Amount decimal(10,1) NULL"}, []string{"1|10.3", "12|0.0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cube := newCube(t, "strategy: full\n"+c.rest)
			cube.serve(fields, rows...)
			result, err := cube.run(t)
			succeeded(t, result, err)
			if got := targetColumns(t, cube.f, "sales"); !slices.Equal(got, c.columns) {
				t.Errorf("the target's columns: got %q, want %q", got, c.columns)
			}
			if got := cube.landed("Month", "Amount"); !slices.Equal(got, c.rows) {
				t.Errorf("the target's rows: got %q, want %q", got, c.rows)
			}
		})
	}

	cube := newCube(t, "strategy: full\ncolumns: {Month: {type: int}}\n")
	cube.serve(fields, []string{"01", "1"}, []string{"Q1", "2"})
	result, err := cube.run(t)
	says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, "Month", "int")
}

// The recorded result of a user hierarchy on rows, from Adventure Works:
// one caption column for each level, the upper-level rows with their deeper
// captions null, and the All member's row with no caption at all. It loads
// as it arrived, its measure read exactly under an override.
func TestAnMDXPipelineWithAUserHierarchyOnRowsLoadsItsNullUpperLevels(t *testing.T) {
	t.Parallel()
	recorded, err := os.ReadFile("../../xmla/testdata/md-mdx-hierarchy.xml")
	if err != nil {
		t.Fatal(err)
	}
	// The target column names of [Product].[Product Categories].[Category].[MEMBER_CAPTION]
	// and the two levels below it, and of [Measures].[Internet Sales Amount].
	const (
		category    = "Category"
		subcategory = "Subcategory"
		product     = "Product"
		amount      = "Internet Sales Amount"
	)
	c := newCube(t, "")
	c.mdx(t, fmt.Sprintf("strategy: full\ncolumns: {%q: {type: \"decimal(19,4)\"}}\n", amount))
	c.srv.Reply(mdxStatement, string(recorded))

	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 4, 4, 0)
	wantColumns := []string{
		category + " nvarchar(4000) NULL", subcategory + " nvarchar(4000) NULL", product + " nvarchar(4000) NULL", amount + " decimal(19,4) NULL",
	}
	if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, wantColumns) {
		t.Errorf("the target's columns:\n got %q\nwant %q", got, wantColumns)
	}
	want := []string{
		"Accessories|Bike Racks|Hitch Rack - 4-Bike|39360.0000",
		"Accessories|Bike Racks|NULL|39360.0000",
		"Accessories|NULL|NULL|700759.9600",
		"NULL|NULL|NULL|29358677.2207",
	}
	if got := c.landed(bracketed(category), bracketed(subcategory), bracketed(product), bracketed(amount)); !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}
}
