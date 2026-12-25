package local_test

// An MDX chunk whose statement gives no row (#306): Analysis Services then
// leaves the columns of the row axis out of the schema block.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// salesMDX is the chunked MDX statement of the pipelines here.
const salesMDX = "SELECT {[Measures].[Quantity]} ON COLUMNS, NONEMPTY([Region].[Region].[Region].MEMBERS * [Month].[Month].&[<<chunk>>]) ON ROWS FROM [Sales]"

var (
	salesRows     = []xmlatest.Field{{Name: "[Region].[Region].[Region].[MEMBER_CAPTION]", Type: "xsd:string"}, {Name: "[Month].[Month].[Month].[MEMBER_CAPTION]", Type: "xsd:string"}}
	salesMeasures = []xmlatest.Field{{Name: "[Measures].[Quantity]"}}
)

// mdxChunks makes the pipeline `sales` a chunked MDX one, with a chunk for
// each of these whole numbers. rest is as newCube has it.
func (c *cube) mdxChunks(t *testing.T, values, rest string) {
	t.Helper()
	writePipeline(t, c.dir, "sales", fmt.Sprintf("source: cube\nlanguage: mdx\nquery: %q\ntarget: %s\nchunks: {type: integer, values: [%s]}\n%s",
		salesMDX, c.f.Table("sales"), values, rest))
}

// sold makes the fake answer one chunk value's MDX statement as SSAS does,
// with a row for each region given and none when none is.
func (c *cube) sold(value string, regions ...string) {
	rows := make([]string, len(regions))
	for i, region := range regions {
		var b strings.Builder
		for _, cell := range []struct{ field, attr, text string }{
			{salesRows[0].Name, "", region}, {salesRows[1].Name, "", "month " + value}, {salesMeasures[0].Name, ` xsi:type="xsd:int"`, value},
		} {
			name := xmlatest.ElementName(cell.field)
			b.WriteString("<" + name + cell.attr + ">" + cell.text + "</" + name + ">")
		}
		rows[i] = b.String()
	}
	c.srv.Reply(salesOf(value), xmlatest.MDXRowset(salesRows, salesMeasures, rows...))
}

func salesOf(value string) string { return strings.ReplaceAll(salesMDX, "<<chunk>>", value) }

// An MDX chunk with no row is an empty chunk wherever it stands, and the
// other chunks load. Plan shows the definition the run then makes.
func TestAnMDXChunkWithNoRowIsAnEmptyChunk(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		empty []string
		want  []string
	}{
		"among others":         {[]string{"2"}, []string{"north|month 1|1", "north|month 3|3", "north|month 4|4"}},
		"the last":             {[]string{"4"}, []string{"north|month 1|1", "north|month 2|2", "north|month 3|3"}},
		"the first":            {[]string{"1"}, []string{"north|month 2|2", "north|month 3|3", "north|month 4|4"}},
		"several, first":       {[]string{"1", "2", "3"}, []string{"north|month 4|4"}},
		"the first and others": {[]string{"1", "3"}, []string{"north|month 2|2", "north|month 4|4"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "")
			c.mdxChunks(t, "1, 2, 3, 4", "strategy: full\n")
			for _, value := range []string{"1", "2", "3", "4"} {
				if slices.Contains(tc.empty, value) {
					c.sold(value)
				} else {
					c.sold(value, "north")
				}
			}
			want := []string{"Region nvarchar(4000) NULL", "Month nvarchar(4000) NULL", "Quantity float NULL"}
			if got := written(planned(t, c.plan(t), "sales").Definition); !slices.Equal(got, want) {
				t.Errorf("plan shows %q, want %q", got, want)
			}
			result, err := c.run(t)
			rows := int64(len(tc.want))
			counts(t, succeeded(t, result, err), rows, rows, 0)
			if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
				t.Errorf("run made %q, want %q", got, want)
			}
			if got := c.landed("Region", "Month", "Quantity"); !slices.Equal(got, tc.want) {
				t.Errorf("the target's rows: got %q, want %q", got, tc.want)
			}
		})
	}
}

// A chunk that has rows and other columns than the rest is refused, and so is
// one with no row whose columns are not the others' less the row axis: NON
// EMPTY on the column axis leaves the measures out too. The error names the
// chunk value, says that the chunk has no row, and says what to change.
func TestAnMDXChunkOfOtherColumnsIsRefused(t *testing.T) {
	t.Parallel()
	withRow := cubeRowset(salesMeasures, []string{"5"})
	noColumn, otherColumn := xmlatest.Rowset(nil), xmlatest.Rowset([]xmlatest.Field{{Name: "[Measures].[Amount]"}})
	nonEmpty := []string{"returned no row", "[Measures].[Quantity]", "NON EMPTY on the column axis", "take it off"}
	for name, tc := range map[string]struct {
		refused, reply string
		passed         string // a chunk with no row before the one with rows
		says           []string
	}{
		"rows and no row axis":              {"2", withRow, "", []string{"chunk value 2", "column 1 of the chunk's statement is [Measures].[Quantity]", "the first chunk value, 1,"}},
		"rows and no row axis, after empty": {"3", withRow, "1", []string{"chunk value 3", "column 1 of the chunk's statement is [Measures].[Quantity]", "the first chunk value with a row, 2,"}},
		"no row and no column":              {"2", noColumn, "", append([]string{"chunk value 2", "none"}, nonEmpty...)},
		"no row and no column, the first":   {"1", noColumn, "", append([]string{"chunk value 1", "none", "with a row, 2,"}, nonEmpty...)},
		"no row and another column":         {"3", otherColumn, "", append([]string{"chunk value 3", "[Measures].[Amount]"}, nonEmpty...)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "")
			c.mdxChunks(t, "1, 2, 3", "strategy: full\n")
			for _, value := range []string{"1", "2", "3"} {
				switch value {
				case tc.refused:
					c.srv.Reply(salesOf(value), tc.reply)
				case tc.passed:
					c.sold(value)
				default:
					c.sold(value, "north")
				}
			}
			code := engine.FailExtractFailed
			if tc.refused == "1" {
				// Met before the columns are known, in plan as in run.
				code = engine.BlockSourceMetadataFailed
				says(t, blockedBy(t, c.plan(t), "sales", code).Block.Message, tc.says...)
			}
			result, err := c.run(t)
			says(t, failedPipeline(t, result, err, code).Error.Message, tc.says...)
			if exists(t, c.f, "sales") {
				t.Error("the target was created")
			}
		})
	}
}

// Every chunk empty is an empty extract. Into a target that is there, append,
// group replace and merge change nothing, and full fails, or empties the
// target when it allows that: the target keeps its definition, though no
// chunk said the columns of the row axis. The next run with rows loads.
func TestAnMDXExtractWhoseChunksAreAllEmptyIsAnEmptyExtract(t *testing.T) {
	t.Parallel()
	const pinned = "rename: {\"[Region].[Region].[Region].[MEMBER_CAPTION]\": Area}\ncolumns: {Month: {type: nvarchar(20)}, Quantity: {type: int}}\n"
	held := []string{"north|month 1|1", "north|month 2|2"}
	for name, tc := range map[string]struct {
		rest    string
		fails   bool
		summary string
		want    []string
	}{
		"append":              {"strategy: append\n", false, "0 0 0 null", held},
		"group replace":       {"strategy: group_replace\ngroup_by: [Month]\n", false, "0 0 0 0", held},
		"merge":               {"strategy: merge\nkey: [Area, Month]\nclustered_index: [Month]\n", false, "0 0 0 null", held},
		"full":                {"strategy: full\n", true, "", held},
		"full, empty allowed": {"strategy: full\nallow_empty: true\n", false, "0 0 2 null", []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "")
			c.mdxChunks(t, "1, 2", tc.rest+pinned)
			c.sold("1", "north")
			c.sold("2", "north")
			result, err := c.run(t)
			succeeded(t, result, err)
			definition := targetColumns(t, c.f, "sales")

			c.sold("1")
			c.sold("2")
			p := planned(t, c.plan(t), "sales")
			if p.Block != nil || p.FirstRun || len(p.DefinitionChanges) != 0 {
				t.Errorf("plan shows block %+v, a first run %t and changes %+v, want none of them", p.Block, p.FirstRun, p.DefinitionChanges)
			}
			result, err = c.run(t)
			if tc.fails {
				failedPipeline(t, result, err, engine.FailEmptyExtract)
			} else if got := summary(succeeded(t, result, err)); got != tc.summary {
				t.Errorf("the change summary is %s, want %s", got, tc.summary)
			}
			if got := c.landed("Area", "Month", "Quantity"); !slices.Equal(got, tc.want) {
				t.Errorf("the target's rows: got %q, want %q", got, tc.want)
			}
			if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, definition) {
				t.Errorf("the target's columns are %q, and were %q", got, definition)
			}

			c.sold("2", "south")
			result, err = c.run(t)
			if p := succeeded(t, result, err); *p.RowsInserted != 1 {
				t.Errorf("the next run inserted %d rows, want 1", *p.RowsInserted)
			}
		})
	}
}

// On a first run nothing says the columns of the row axis. Append creates the
// empty target with the columns there are, as it does today, and the next run
// with rows adds the others. A strategy that needs one of them is refused, and
// the error says that every chunk is empty; the next run with rows loads.
func TestAFirstRunOfAnMDXPipelineWhoseChunksAreAllEmpty(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		rest string
		code engine.PipelineErrorCode
	}{
		"append":              {"strategy: append\n", ""},
		"group replace":       {"strategy: group_replace\ngroup_by: [Month]\n", engine.BlockInvalidGroupBy},
		"merge":               {"strategy: merge\nkey: [Region, Month]\n", engine.BlockInvalidKey},
		"an override":         {"strategy: append\ncolumns: {Month: {type: nvarchar(20)}}\n", engine.BlockOverrideColumnMissing},
		"full":                {"strategy: full\n", engine.FailEmptyExtract},
		"full, empty allowed": {"strategy: full\nallow_empty: true\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "")
			c.mdxChunks(t, "1, 2", tc.rest)
			c.sold("1")
			c.sold("2")
			result, err := c.run(t)
			if tc.code == "" {
				counts(t, succeeded(t, result, err), 0, 0, 0)
			} else {
				message := failedPipeline(t, result, err, tc.code).Error.Message
				if tc.code != engine.FailEmptyExtract {
					says(t, message, "every chunk of the query is empty", "row axis", "a chunk value that has rows")
				}
				if exists(t, c.f, "sales") {
					t.Error("the target was created")
				}
			}
			c.sold("2", "south")
			result, err = c.run(t)
			counts(t, func() engine.PipelineResult { p := succeeded(t, result, err); p.GroupsReplaced = nil; return p }(), 1, 1, 0)
			if got, want := c.landed("Region", "Month", "Quantity"), []string{"south|month 2|2"}; !slices.Equal(got, want) {
				t.Errorf("the target's rows: got %q, want %q", got, want)
			}
		})
	}
}
