package local_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The statements of the merges below. In each, %s is the rows that are read and
// %d what the value is multiplied by, so that every row the first run loads is
// changed by the next.
const (
	vmDAX = `EVALUATE SELECTCOLUMNS(FILTER('Internet Sales', %s),` +
		` "Order Number", 'Internet Sales'[Sales Order Number], "Line", 'Internet Sales'[Sales Order Line Number],` +
		` "Amount", 'Internet Sales'[Sales Amount] * %d)`
	vmMDX = `WITH MEMBER [Measures].[Quantity] AS [Measures].[Internet Order Quantity] * %[2]d` +
		` SELECT {[Measures].[Quantity]} ON COLUMNS, NONEMPTY(%[1]s * [Date].[Date].[Date].MEMBERS,` +
		` [Measures].[Internet Order Quantity]) ON ROWS FROM [Adventure Works]`
)

// A merge with no watermark from real SSAS servers, Adventure Works on the
// test VM, chunked and not: the first run loads a part of the rows with other
// values, and the second replaces each of them and adds the rest. The target
// then holds what a full pipeline loads by the same statement, and a third run
// replaces every row by itself (#286, section 1). `make test-ssas-dropped`
// runs it.
func TestVMAMergeLoadsAndReloadsTheRightRows(t *testing.T) {
	type source struct {
		mode                     xmlatest.ServerKind
		language, key, statement string
		// whole is every row, chunk those of one chunk, and part is given
		// either and leaves some out.
		whole, chunk, part string
		chunks             string
	}
	tabular := source{
		mode: xmlatest.Tabular, language: "dax", key: "[order number, line]", statement: vmDAX,
		whole: "TRUE()", chunk: "MOD('Internet Sales'[Product Id], 3) = <<chunk>>",
		part:   "%s && 'Internet Sales'[Sales Order Line Number] <= 2",
		chunks: "chunks: {type: integer, values: [0, 1, 2]}\n",
	}
	// By the product's category, the components first, of which none is sold on
	// the internet: that chunk is empty (#306).
	cube := source{
		mode: xmlatest.Multidimensional, language: "mdx", key: "[subcategory, date]", statement: vmMDX,
		whole:  "[Product].[Subcategory].[Subcategory].MEMBERS",
		part:   "SUBSET(NONEMPTY(%s, [Measures].[Internet Order Quantity]), 1)",
		chunk:  "EXISTS([Product].[Subcategory].[Subcategory].MEMBERS, [Product].[Category].&[<<chunk>>])",
		chunks: "chunks: {type: integer, values: [2, 1, 3, 4]}\n",
	}
	for _, s := range []source{tabular, cube} {
		for _, chunked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, chunked %t", s.mode, chunked), func(t *testing.T) {
				srv := xmlatest.OnVM(t, s.mode)
				c := &cubeOnVM{cube: cubeOn(t, srv), language: s.language}
				narrow, chunks := s.whole, ""
				if chunked {
					narrow, chunks = s.chunk, s.chunks
				}
				merge := chunks + "strategy: merge\nkey: " + s.key + "\n"
				all := fmt.Sprintf(s.statement, narrow, 1)

				c.pipeline(t, "sales", fmt.Sprintf(s.statement, fmt.Sprintf(s.part, narrow), 2), merge)
				result, err := c.run(t)
				first := succeeded(t, result, err)
				loaded := *first.RowsInserted
				if *first.RowsDeleted != 0 || loaded == 0 {
					t.Fatalf("the first run's change summary is %s, want rows and none deleted", summary(first))
				}

				c.pipeline(t, "sales", all, merge)
				c.pipeline(t, "whole", all, chunks+"strategy: full\n")
				result, err = c.run(t)
				if err != nil || outcomes(result) != "sales:succeeded whole:succeeded" {
					t.Fatalf("%v, %s", err, reasons(result))
				}
				merged, whole := result.Pipelines[0], result.Pipelines[1]
				rows := *whole.RowsInserted
				if want := fmt.Sprintf("%d %d %d null", rows, rows, loaded); summary(merged) != want || rows <= loaded {
					t.Errorf("the second run's change summary is %s, want %s and more rows than the first", summary(merged), want)
				}
				c.holdTheSame(t, rows)

				result, err = c.run(t)
				if err != nil || outcomes(result) != "sales:succeeded whole:succeeded" {
					t.Fatalf("%v, %s", err, reasons(result))
				}
				if want := fmt.Sprintf("%d %d %d null", rows, rows, rows); summary(result.Pipelines[0]) != want {
					t.Errorf("the third run's change summary is %s, want %s", summary(result.Pipelines[0]), want)
				}
				c.holdTheSame(t, rows)
				t.Logf("%d rows, and then %d", loaded, rows)
			})
		}
	}
}

// An MDX statement with no row from real SSAS servers of both modes (#306, #308,
// #309), by the product's category, of which the components have no internet
// sales, with NON EMPTY on the row axis, on both and on the column axis alone.
// A chunk with no row, first and in the middle, is empty and the others load.
// When every chunk is, or the whole statement has no row, a merge changes
// nothing, a full pipeline fails, and one that allows an empty extract empties
// its target, whose definition stays. `make test-ssas-dropped` runs it.
func TestVMAnMDXStatementWithNoRowIsEmpty(t *testing.T) {
	// The columns and the rows may each be given NON EMPTY.
	const (
		tabular = `SELECT %s {[Measures].[Internet Total Units]} ON COLUMNS, %s` +
			` EXISTS([Product].[Product Subcategory Name].[Product Subcategory Name].MEMBERS, [Product].[Product Category Name].&[<<chunk:raw>>])` +
			` * [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS FROM [Adventure Works Internet Sales Model]`
		cube = `SELECT %s {[Measures].[Internet Order Quantity]} ON COLUMNS, %s` +
			` EXISTS([Product].[Subcategory].[Subcategory].MEMBERS, [Product].[Category].&[<<chunk>>])` +
			` * [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS FROM [Adventure Works]`
	)
	for _, s := range []struct {
		mode                 xmlatest.ServerKind
		statement, key       string
		sold, first, between string // chunk values, the last two with an empty chunk
		none                 string
		value                string // the empty chunk's, for the statement read whole
	}{
		{xmlatest.Tabular, tabular, "[product subcategory name, calendar year]", "text, values: [Bikes, Clothing]",
			"text, values: [Components, Bikes, Clothing]", "text, values: [Bikes, Components, Clothing]", "text, values: [Components]", "Components"},
		{xmlatest.Multidimensional, cube, "[subcategory, calendar year]", "integer, values: [1, 3]",
			"integer, values: [2, 1, 3]", "integer, values: [1, 2, 3]", "integer, values: [2]", "2"},
	} {
		for name, on := range map[string][2]string{"on rows": {"", "NON EMPTY"}, "on both": {"NON EMPTY", "NON EMPTY"}, "on columns": {"NON EMPTY", ""}} {
			t.Run(fmt.Sprintf("%s, NON EMPTY %s", s.mode, name), func(t *testing.T) {
				c := &cubeOnVM{cube: cubeOn(t, xmlatest.OnVM(t, s.mode)), language: "mdx"}
				statement := fmt.Sprintf(s.statement, on[0], on[1])
				chunks := func(values string) string { return "chunks: {type: " + values + "}\n" }
				merge := "strategy: merge\nkey: " + s.key + "\n"

				c.pipeline(t, "whole", statement, chunks(s.sold)+"strategy: full\n")
				for _, values := range []string{s.first, s.between} {
					c.pipeline(t, "sales", statement, chunks(values)+merge)
					result, err := c.run(t)
					if err != nil || outcomes(result) != "sales:succeeded whole:succeeded" {
						t.Fatalf("%v, %s", err, reasons(result))
					}
					if rows := *result.Pipelines[1].RowsInserted; rows == 0 {
						t.Error("the chunks with rows have none")
					} else {
						c.holdTheSame(t, rows)
					}
				}

				// Every chunk empty, and then the same statement with no chunks.
				definition := targetColumns(t, c.f, "sales")
				unsold := strings.NewReplacer("<<chunk:raw>>", s.value, "<<chunk>>", s.value).Replace(statement)
				for _, read := range [][2]string{{statement, chunks(s.none)}, {unsold, ""}} {
					c.pipeline(t, "sales", read[0], read[1]+merge)
					c.pipeline(t, "whole", read[0], read[1]+"strategy: full\n")
					result, err := c.run(t)
					if err != nil || outcomes(result) != "sales:succeeded whole:empty_extract" {
						t.Fatalf("%v, %s", err, reasons(result))
					}
					if got := summary(result.Pipelines[0]); got != "0 0 0 null" {
						t.Errorf("the merge's change summary is %s, want nothing changed", got)
					}
				}
				c.pipeline(t, "whole", unsold, "strategy: full\nallow_empty: true\n")
				result, err := c.run(t)
				if err != nil || outcomes(result) != "sales:succeeded whole:succeeded" {
					t.Fatalf("%v, %s", err, reasons(result))
				}
				if rows := c.f.Query("SELECT COUNT(*) FROM " + c.f.Table("whole"))[0][0]; mssql.Int(rows) != 0 {
					t.Errorf("the emptied target holds %v rows", rows)
				}
				for _, table := range []string{"sales", "whole"} {
					if got := targetColumns(t, c.f, table); !slices.Equal(got, definition) {
						t.Errorf("the columns of %s are %q, and were %q", table, got, definition)
					}
				}
			})
		}
	}
}

// cubeOnVM is a cube whose statements are of one language.
type cubeOnVM struct {
	*cube
	language string
}

func (c *cubeOnVM) pipeline(t *testing.T, name, statement, rest string) {
	t.Helper()
	writePipeline(t, c.dir, name, fmt.Sprintf("source: cube\nlanguage: %s\nquery: %q\ntarget: %s\n%s", c.language, statement, c.f.Table(name), rest))
}

// holdTheSame wants the merge's target to hold the full pipeline's rows, each
// as often, and that many.
func (c *cubeOnVM) holdTheSame(t *testing.T, rows int64) {
	t.Helper()
	sales, whole := c.f.Table("sales"), c.f.Table("whole")
	got := c.f.Query(fmt.Sprintf("SELECT (SELECT COUNT(*) FROM %[1]s), (SELECT COUNT(*) FROM (SELECT * FROM %[1]s EXCEPT SELECT * FROM %[2]s) AS a), "+
		"(SELECT COUNT(*) FROM (SELECT * FROM %[2]s EXCEPT SELECT * FROM %[1]s) AS b)", sales, whole))[0]
	if held, more, fewer := mssql.Int(got[0]), mssql.Int(got[1]), mssql.Int(got[2]); held != rows || more != 0 || fewer != 0 {
		t.Errorf("the merge's target holds %d rows, %d of them not in the full one's, which has %d it lacks; want the same %d", held, more, fewer, rows)
	}
}

// cubeOn is a cube whose source is a real server, by its port or its instance.
func cubeOn(t *testing.T, srv xmlatest.LiveServer) *cube {
	t.Helper()
	c := &cube{f: testdb.New(t)}
	at, value := "port", strconv.Itoa(srv.Port)
	if srv.Instance != "" {
		at, value = "instance", srv.Instance
	}
	c.dir = writeProject(t, map[string]string{
		"pipelines/README":   "",
		"scoot_project.yaml": c.f.ProjectFile(),
		"sources/cube.yaml": strings.ReplaceAll("type: ssas\nhost: {env: CUBE_HOST}\nAT: {env: CUBE_AT}\ndatabase: {env: CUBE_DATABASE}\n"+
			"user: {env: CUBE_USER}\npassword: {env: CUBE_PASSWORD}\n", "AT:", at+":"),
	})
	c.vars = c.f.Env()
	c.vars["CUBE_HOST"], c.vars["CUBE_AT"], c.vars["CUBE_DATABASE"] = srv.Host, value, srv.Database
	c.vars["CUBE_USER"], c.vars["CUBE_PASSWORD"] = srv.Account(), srv.Password
	c.vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	return c
}
