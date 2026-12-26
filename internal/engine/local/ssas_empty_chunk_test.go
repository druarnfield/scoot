package local_test

// An MDX statement that gives no row, as a chunk (#306, #309) or whole (#308):
// Analysis Services then leaves the columns of an axis, or of both, out of the
// schema block.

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

// noRow are the answers of an MDX statement with no row, by where it has NON
// EMPTY, as both server modes give them.
var noRow = map[string]string{
	"on rows":    xmlatest.MDXRowset(salesRows, salesMeasures),
	"on both":    xmlatest.Rowset(nil),
	"on columns": xmlatest.Rowset(salesRows), // members, and no value for any
}

// unsold makes the fake answer one chunk value's MDX statement with no row, the
// statement having NON EMPTY there.
func (c *cube) unsold(value, nonEmpty string) { c.srv.Reply(salesOf(value), noRow[nonEmpty]) }

// mdxWhole makes the pipeline `sales` one MDX statement with no chunks, that of
// the chunk value 2.
func (c *cube) mdxWhole(t *testing.T, rest string) {
	t.Helper()
	writePipeline(t, c.dir, "sales", fmt.Sprintf("source: cube\nlanguage: mdx\nquery: %q\ntarget: %s\n%s", salesOf("2"), c.f.Table("sales"), rest))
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
		for nonEmpty := range noRow {
			if nonEmpty != "on both" && name != "the first" && name != "several, first" {
				continue // the reader's tests have the rest
			}
			t.Run(name+", NON EMPTY "+nonEmpty, func(t *testing.T) {
				t.Parallel()
				c := newCube(t, "")
				c.mdxChunks(t, "1, 2, 3, 4", "strategy: full\n")
				for _, value := range []string{"1", "2", "3", "4"} {
					if slices.Contains(tc.empty, value) {
						c.unsold(value, nonEmpty)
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
}

// A chunk that has rows and other columns than the rest is refused, and so is
// one with no row that has only some of the measures. The error names the chunk
// value, says that the chunk has no row, and says what to change.
func TestAnMDXChunkOfOtherColumnsIsRefused(t *testing.T) {
	t.Parallel()
	amount := xmlatest.Field{Name: "[Measures].[Amount]"}
	withRow := cubeRowset(salesMeasures, []string{"5"})
	some, other := xmlatest.Rowset(salesMeasures), xmlatest.Rowset([]xmlatest.Field{amount})
	number := func(field xmlatest.Field) string {
		return fmt.Sprintf(`<%s xsi:type="xsd:int">5</%[1]s>`, xmlatest.ElementName(field.Name))
	}
	both := xmlatest.MDXRowset(salesRows, []xmlatest.Field{salesMeasures[0], amount}, number(salesMeasures[0])+number(amount))
	noRow := []string{"returned no row", "[Measures].[Quantity]", "[Measures].[Amount]", "the same for every chunk value"}
	for name, tc := range map[string]struct {
		refused, reply string
		passed         string // a chunk with no row before the one with rows
		sold           string // what the others answer, if not a row of one measure
		says           []string
	}{
		"rows and no row axis":              {"2", withRow, "", "", []string{"chunk value 2", "column 1 of the chunk's statement is [Measures].[Quantity]", "the first chunk value, 1,"}},
		"rows and no row axis, after empty": {"3", withRow, "1", "", []string{"chunk value 3", "column 1 of the chunk's statement is [Measures].[Quantity]", "the first chunk value with a row, 2,"}},
		"no row and some measures":          {"2", some, "", both, append([]string{"chunk value 2"}, noRow...)},
		"no row and some measures, first":   {"1", some, "", both, append([]string{"chunk value 1"}, noRow...)},
		"no row and another measure":        {"3", other, "", "", append([]string{"chunk value 3"}, noRow...)},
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
					if c.sold(value, "north"); tc.sold != "" {
						c.srv.Reply(salesOf(value), tc.sold)
					}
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

// An MDX statement with no row, whole or in every one of its chunks, is an
// empty extract. Into a target that is there, append, group replace and merge
// change nothing, and full fails, or empties the target when it allows that:
// the target keeps its definition, though the schema block said only a part of
// it or nothing. The next run with rows loads.
func TestAnMDXExtractWithNoRowIsAnEmptyExtract(t *testing.T) {
	t.Parallel()
	const pinned = "rename: {\"[Region].[Region].[Region].[MEMBER_CAPTION]\": Area}\ncolumns: {Month: {type: nvarchar(20)}, Quantity: {type: int}}\n"
	for name, tc := range map[string]struct {
		rest    string
		fails   bool
		summary string
		empties bool
	}{
		"append":              {"strategy: append\n", false, "0 0 0 null", false},
		"group replace":       {"strategy: group_replace\ngroup_by: [Month]\n", false, "0 0 0 0", false},
		"merge":               {"strategy: merge\nkey: [Area, Month]\nclustered_index: [Month]\n", false, "0 0 0 null", false},
		"full":                {"strategy: full\n", true, "", false},
		"full, empty allowed": {"strategy: full\nallow_empty: true\n", false, "0 0 1 null", true},
	} {
		for nonEmpty := range noRow {
			for _, chunked := range []bool{false, true} {
				// Every strategy whole and in chunks, and one with every form.
				if !tc.empties && !(nonEmpty == "on rows" && !chunked || nonEmpty == "on both" && chunked) {
					continue
				}
				t.Run(fmt.Sprintf("%s, NON EMPTY %s, chunked %t", name, nonEmpty, chunked), func(t *testing.T) {
					t.Parallel()
					c := newCube(t, "")
					if chunked {
						c.mdxChunks(t, "1, 2", tc.rest+pinned)
					} else {
						c.mdxWhole(t, tc.rest+pinned)
					}
					c.unsold("1", nonEmpty)
					c.sold("2", "north")
					result, err := c.run(t)
					succeeded(t, result, err)
					definition, held := targetColumns(t, c.f, "sales"), []string{"north|month 2|2"}
					if tc.empties {
						held = []string{}
					}

					c.unsold("2", nonEmpty)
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
					if got := c.landed("Area", "Month", "Quantity"); !slices.Equal(got, held) {
						t.Errorf("the target's rows: got %q, want %q", got, held)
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
	}
}

// On a first run nothing says the columns of the axis that is gone. Append
// creates the empty target with the columns there are, and the next run with
// rows adds the others. A strategy that needs one of them is refused, and the
// error says that there was no row. With no column at all no target is made,
// under any strategy. The next run with rows loads.
func TestAFirstRunOfAnMDXPipelineWithNoRow(t *testing.T) {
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
		for _, nonEmpty := range []string{"on rows", "on both"} {
			for _, chunked := range []bool{false, true} {
				// With no column it is refused before the strategy is looked at.
				if (nonEmpty == "on both" || chunked) && name != "append" && name != "merge" {
					continue
				}
				t.Run(fmt.Sprintf("%s, NON EMPTY %s, chunked %t", name, nonEmpty, chunked), func(t *testing.T) {
					t.Parallel()
					c := newCube(t, "")
					noRows, wayOut := "the query returned no row", "once its statement returns a row"
					if chunked {
						c.mdxChunks(t, "1, 2", tc.rest)
						noRows, wayOut = "every chunk of the query is empty", "a chunk value that has rows"
					} else {
						c.mdxWhole(t, tc.rest)
					}
					c.unsold("1", nonEmpty)
					c.unsold("2", nonEmpty)
					code := tc.code
					if nonEmpty == "on both" {
						code = engine.BlockSourceMetadataFailed
					}
					if code != engine.FailEmptyExtract && code != "" {
						says(t, blockedBy(t, c.plan(t), "sales", code).Block.Message, noRows, wayOut)
					}
					result, err := c.run(t)
					if code == "" {
						counts(t, succeeded(t, result, err), 0, 0, 0)
					} else {
						message := failedPipeline(t, result, err, code).Error.Message
						if code != engine.FailEmptyExtract {
							says(t, message, noRows, wayOut)
						}
						if nonEmpty == "on both" {
							says(t, message, "no column", "no target")
						}
						if exists(t, c.f, "sales") {
							t.Error("the target was created")
						}
					}
					c.sold("2", "south")
					result, err = c.run(t)
					p := succeeded(t, result, err)
					p.GroupsReplaced = nil
					counts(t, p, 1, 1, 0)
					if got, want := c.landed("Region", "Month", "Quantity"), []string{"south|month 2|2"}; !slices.Equal(got, want) {
						t.Errorf("the target's rows: got %q, want %q", got, want)
					}
				})
			}
		}
	}
}

// With no column said, everything the target has stays, though the pipeline no
// longer declares it, and nothing is a change in the definition history, which
// records the type the source declared for each column. Two of the names would
// be shortened if a server had given them.
func TestAnMDXExtractWithNoRowAndNoColumnKeepsTheDefinitionWhole(t *testing.T) {
	t.Parallel()
	const (
		full     = "strategy: full\nallow_empty: true\n"
		declared = full + "rename: {\"[Measures].[Quantity]\": \"Sold[net]\", \"[Month].[Month].[Month].[MEMBER_CAPTION]\": \"In[month]\"}\n" +
			"columns: {Region: {type: nvarchar(20), nullable: false}, \"In[month]\": {nullable: false}, \"Sold[net]\": {type: nvarchar(4000)}}\n"
	)
	for name, then := range map[string]string{"as declared": declared, "no longer declared": full} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "")
			c.mdxWhole(t, declared)
			c.sold("2", "north")
			result, err := c.run(t)
			succeeded(t, result, err)
			want := []string{"Region nvarchar(20) NOT NULL", "In[month] nvarchar(4000) NOT NULL", "Sold[net] nvarchar(4000) NULL"}

			c.mdxWhole(t, then)
			c.unsold("2", "on both")
			if p := planned(t, c.plan(t), "sales"); p.Block != nil || len(p.DefinitionChanges) != 0 {
				t.Errorf("plan shows block %+v and changes %+v, want none", p.Block, p.DefinitionChanges)
			}
			result, err = c.run(t)
			succeeded(t, result, err)
			if got := targetColumns(t, c.f, "sales"); !slices.Equal(got, want) {
				t.Errorf("the target's columns are %q, want %q", got, want)
			}
			if entries := entriesOf(t, c.f, c.dir, "sales"); len(entries) != 1 {
				t.Errorf("the definition history has %d entries, want the first alone; the last shows %s", len(entries), entryChanges(entries[0]))
			}
		})
	}
}
