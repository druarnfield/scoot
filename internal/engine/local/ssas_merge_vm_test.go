package local_test

import (
	"fmt"
	"path/filepath"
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
	// By the product's category, but for the components, of which none is sold
	// on the internet: an MDX statement with no row lacks the columns of its
	// rows, and scoot refuses it as a chunk of another shape.
	cube := source{
		mode: xmlatest.Multidimensional, language: "mdx", key: "[subcategory, date]", statement: vmMDX,
		whole:  "[Product].[Subcategory].[Subcategory].MEMBERS",
		part:   "SUBSET(NONEMPTY(%s, [Measures].[Internet Order Quantity]), 1)",
		chunk:  "EXISTS([Product].[Subcategory].[Subcategory].MEMBERS, [Product].[Category].&[<<chunk>>])",
		chunks: "chunks: {type: integer, values: [1, 3, 4]}\n",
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
