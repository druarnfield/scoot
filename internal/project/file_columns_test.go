package project_test

// File columns as a pipeline file declares them (ADR 0024, file sources spec
// #394, sections 6 and 18; issue #401): a type for a name part, and an entry
// with from:.

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

// byMonth is a pipeline of the share with one name part, month, and the lines
// given under columns after the data's.
func byMonth(t *testing.T, columns string, more ...string) string {
	t.Helper()
	return `source: sales_share
files: 'sales-{month}.csv'
format: csv
target: stg.orders
strategy: full
` + strings.Join(more, "") + `columns:
  order_no: nvarchar(20)
` + columns
}

func TestFileColumnsInAPipelineFile(t *testing.T) {
	for name, tc := range map[string]struct {
		columns string
		want    []string
	}{
		"none declared":                      {"", nil},
		"a name part that is a date":         {"  month: {type: date, format: yyyy-MM}\n", nil},
		"one that is a number, in short":     {"  month: int\n", nil},
		"one that is another text":           {"  month: {type: varchar(7), nullable: false}\n", nil},
		"one that is only not nullable":      {"  month: {nullable: false}\n", nil},
		"its name in another case":           {"  Month: int\n", nil},
		"the file's name":                    {"  source_file: {from: file_name}\n", nil},
		"the file's name, another text type": {"  source_file: {from: file_name, type: nvarchar(max), nullable: false}\n", nil},
		"the row's number":                   {"  source_row: {from: row_number}\n", nil},
		"the row's number, as a bigint":      {"  source_row: {from: row_number, type: bigint, nullable: false}\n", nil},
		"all of them": {
			"  source_row: {from: row_number}\n  month: {type: date, format: yyyyMM}\n  units: int\n  source_file: {from: file_name}\n", nil,
		},

		"a name part of a type no name part takes": {
			"  month: decimal(9,2)\n", []string{`:8: type: decimal(9,2) is not a type a name part takes: it is text…a whole number…or a date`},
		},
		"a name part of no type": {
			"  month: number\n", []string{`:8: type: "number" is not a type scoot can write`},
		},
		"a date with no format": {
			"  month: date\n", []string{":8: type: a date in a name needs format:"},
		},
		"a date with half a format": {
			"  month: {type: date, format: MM}\n", []string{`:8: format: "MM" holds no year`},
		},
		"a format on a number": {
			"  month: {type: int, format: yyyy}\n", []string{":8: format: only a name part that is a date takes format, and int is not one"},
		},
		"a format and no type": {
			"  month: {format: yyyy}\n", []string{":8: format: only a name part that is a date takes format, and nvarchar(450) is not one"},
		},
		"a name part with a column's keys": {
			"  month: {type: date, format: yyyy, header: Month, formats: [yyyy], optional: true}\n",
			[]string{
				":8: header: month is a name part of files, and its entry takes type, format and nullable alone",
				":8: formats: month is a name part of files",
				":8: optional: month is a name part of files",
			},
		},
		"a name part with from": {
			"  month: {from: file_name}\n", []string{":8: from: month is a name part of files, and its entry takes type, format and nullable alone"},
		},

		"a from that is none": {
			"  loaded_at: {from: loaded_at}\n", []string{`:8: from: "loaded_at" is not what a file column is taken from; it is file_name, sheet_name or row_number`},
		},
		"the sheet's name of a CSV file": {
			"  sheet: {from: sheet_name}\n", []string{":8: from: sheet_name is for format: excel alone, and this pipeline's format is csv"},
		},
		"from with a column's keys": {
			"  source_row: {from: row_number, format: yyyy, header: Row, column: 3, optional: true, symbols: [x]}\n",
			[]string{
				":8: format: source_row is given by from:, and its entry takes type and nullable beside it, nothing else",
				":8: header: source_row is given by from:",
				":8: column: source_row is given by from:",
				":8: optional: source_row is given by from:",
				":8: symbols: source_row is given by from:",
			},
		},
		"the file's name as a number": {
			"  source_file: {from: file_name, type: int}\n", []string{":8: type: int cannot hold the file's name: from: file_name takes char, varchar, nchar or nvarchar"},
		},
		"the row's number as text": {
			"  source_row: {from: row_number, type: nvarchar(20)}\n", []string{":8: type: nvarchar(20) cannot hold the row's number: from: row_number takes int or bigint"},
		},
		"the row's number as a type that is none": {
			"  source_row: {from: row_number, type: integer}\n", []string{`:8: type: "integer" is not a type scoot can write`},
		},
		"format on a column of the data": {
			"  ordered_on: {type: date, format: yyyy}\n", []string{":8: format: only a name part of files takes format: how a column's dates are written is formats:"},
		},

		"a file column's name twice": {
			"  source: {from: file_name}\n  Source: {from: row_number}\n", []string{`:9: columns: "Source" is listed twice`},
		},
		"a file column that is a column of the data": {
			"  units: {from: row_number}\n  Units: int\n", []string{`:9: columns: "Units" is listed twice`},
		},
		"the name of a column of the data, by its header": {
			"  source_row: {from: row_number}\n  row: {type: int, header: [Row, Source_Row]}\n  sold: {type: date, header: Month}\n",
			[]string{
				`:9: header: "Source_Row" would be a column of the data, and source_row is a file column: give the file column another name`,
				`:10: header: "Month" would be a column of the data, and month is a file column`,
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share(patternShare, byMonth(t, tc.columns))), want...)
		})
	}
}

func TestAPipelineNeedsAColumnOfTheDataBesideItsFileColumns(t *testing.T) {
	alone := replaced(t, byMonth(t, "  source_file: {from: file_name}\n  month: int\n"), "  order_no: nvarchar(20)\n", "")
	wantProblems(t, load(t, share(patternShare, alone)),
		shareOrdersPath+":7: columns: at least one column of the data is needed: every one listed is a file column")
}

// With no header each column is found by its position, and a file column has
// none.
func TestAFileColumnNeedsNoPositionWhereThereIsNoHeader(t *testing.T) {
	pipeline := replaced(t, byMonth(t, "  source_row: {from: row_number}\n  month: int\n", "csv: {header_rows: 0}\n"),
		"order_no: nvarchar(20)", "order_no: {type: nvarchar(20), column: 1}")
	wantProblems(t, load(t, share(patternShare, pipeline)))
}

// Excel is not yet built, which is all that is said of it: from: sheet_name
// is right there.
func TestTheSheetsNameIsAcceptedForExcel(t *testing.T) {
	pipeline := replaced(t, byMonth(t, "  sheet: {from: sheet_name}\n"), "format: csv", "format: excel")
	wantProblems(t, load(t, share(patternShare, pipeline)), shareOrdersPath+":3: format: excel is not yet built…")
}

// Section 6's table: where each file column may be named. A strategy that
// would take one of these keys and is not yet built for data files is
// reported beside it.
func TestWhereEachFileColumnMayBeNamed(t *testing.T) {
	const (
		all = "  Month: {type: date, format: yyyy-MM}\n  source_file: {from: file_name}\n  source_row: {from: row_number}\n"
		raw = "  source_file: {from: file_name}\n"
	)
	for name, tc := range map[string]struct {
		strategy, columns string
		want              []string
	}{
		"clustered_index takes every one":    {"strategy: full\nclustered_index: [MONTH, source_file, source_row]\n", all, nil},
		"group_by takes all but the row's":   {"strategy: group_replace\ngroup_by: [month, source_file]\n", all, nil},
		"key takes every one":                {"strategy: merge\nkey: [month, source_file, source_row]\n", all, nil},
		"watermark takes a date":             {"strategy: merge\nkey: [order_no]\nwatermark: month\n", all, nil},
		"watermark takes a number":           {"strategy: merge\nkey: [order_no]\nwatermark: month\n", "  month: int\n", nil},
		"watermark takes a column of a file": {"strategy: merge\nkey: [order_no]\nwatermark: order_no\n", all, nil},

		"group_by and the row's number": {
			"strategy: group_replace\ngroup_by: [month, Source_Row]\n", all,
			[]string{`:6: group_by: Source_Row is the row's number (from: row_number), and no two rows of a data file share one: it cannot be a grouping column`},
		},
		"watermark and the file's name": {
			"strategy: merge\nkey: [order_no]\nwatermark: source_file\n", all,
			[]string{`:7: watermark: source_file is the file's name (from: file_name): of the file columns only a name part that is a date or a whole number can be a watermark`},
		},
		"watermark and the row's number": {
			"strategy: merge\nkey: [order_no]\nwatermark: source_row\n", all,
			[]string{`:7: watermark: source_row is the row's number (from: row_number): of the file columns only`},
		},
		"watermark and a name part with no type": {
			"strategy: merge\nkey: [order_no]\nwatermark: month\n", raw,
			[]string{`:7: watermark: month is a name part loaded as text: give it a type under columns, a date with its format or a whole number`},
		},
		"watermark and a name part of text": {
			"strategy: merge\nkey: [order_no]\nwatermark: month\n", "  month: nvarchar(7)\n",
			[]string{`:7: watermark: month is a name part loaded as text`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pipeline := replaced(t, byMonth(t, tc.columns), "strategy: full\n", tc.strategy)
			var want []string
			if strings.Contains(tc.strategy, "group_replace") {
				want = append(want, shareOrdersPath+":5: strategy: …is not yet built for a pipeline that reads data files")
			}
			for _, w := range tc.want {
				want = append(want, shareOrdersPath+w)
			}
			wantProblems(t, load(t, share(patternShare, pipeline)), want...)
		})
	}
}

func TestOnlyAPipelineThatReadsDataFilesHasFileColumns(t *testing.T) {
	f := validProject().with(files{"pipelines/short.yaml": "source: erp\ntable: dbo.orders\ntarget: stg.short\nstrategy: full\ncolumns:\n  a: {from: row_number}\n  b: {type: date, format: yyyy}\n"})
	wantProblems(t, load(t, f),
		"pipelines/short.yaml:6: from: only a pipeline that reads data files takes from",
		"pipelines/short.yaml:7: format: only a pipeline that reads data files takes format",
	)
}

func ordersOf(t *testing.T, pipeline string) *project.Pipeline {
	t.Helper()
	loaded := load(t, share(patternShare, pipeline))
	wantProblems(t, loaded)
	at := slices.IndexFunc(loaded.Project.Pipelines, func(p *project.Pipeline) bool { return p.Name == "orders" })
	return loaded.Project.Pipelines[at]
}

// The data's columns come as listed, then the name parts in the pattern's
// order, then the from: columns as listed.
func TestAPipelinesFileColumns(t *testing.T) {
	p := ordersOf(t, replaced(t, byMonth(t, `  source_row: {from: row_number}
  Month: {type: DATE, format: yyyy-MM, nullable: false}
  units: int
  source_file: {from: file_name, type: varchar(200), nullable: false}
`), "sales-{month}.csv", "{region}/sales-{month}.csv"))
	var data []string
	for _, c := range p.FileColumns() {
		data = append(data, c.Name)
	}
	if !slices.Equal(data, []string{"order_no", "units"}) {
		t.Errorf("the data's columns are %q, want order_no and units", data)
	}
	if got, want := p.NamePartColumns(), []project.NamePartColumn{
		{Name: "region", Type: "nvarchar(450)", Nullable: true}, {Name: "month", Type: "DATE", Format: "yyyy-MM"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("the name parts are %+v, want %+v", got, want)
	}
	if got, want := p.FromColumns(), []project.FromColumn{
		{Name: "source_row", From: project.FromRowNumber, Type: "int", Nullable: true},
		{Name: "source_file", From: project.FromFileName, Type: "varchar(200)"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("the from: columns are %+v, want %+v", got, want)
	}
}

func TestTheHashOfHowFilesAreReadCoversTheFileColumns(t *testing.T) {
	of := func(columns string) string { return ordersOf(t, byMonth(t, columns)).ReadingSHA256() }
	plain := of("")
	// Worked out with sha256sum from the lines changing-the-records.md gives.
	const whole = "  source_row: {from: row_number}\n  month: {type: date, format: yyyy-MM}\n  source_file: {from: file_name, nullable: false}\n"
	if got, want := of(whole), "918219c0a0667d02f77ab504408fd59a800a15397c619566d6792063215fc0e4"; got != want {
		t.Errorf("the hash is %s, want %s", got, want)
	}
	for name, columns := range map[string]string{
		"a name part's default written out": "  month: {type: nvarchar(450), nullable: true}\n",
	} {
		if of(columns) != plain {
			t.Errorf("%s changes the hash", name)
		}
	}
	if of("  row: {from: row_number}\n") != of("  row: {from: row_number, type: int, nullable: true}\n") {
		t.Error("a from: column's default written out changes the hash")
	}
	seen := map[string]string{plain: "no file column declared"}
	for _, columns := range []string{
		"  month: int\n", "  month: {nullable: false}\n", "  month: {type: date, format: yyyy-MM}\n", "  month: {type: date, format: MM-yyyy}\n",
		"  row: {from: row_number}\n", "  row: {from: row_number, type: bigint}\n", "  row: {from: file_name}\n", "  row: {from: file_name, nullable: false}\n",
	} {
		hash := of(columns)
		if other, taken := seen[hash]; taken {
			t.Errorf("%q has the hash of %q", columns, other)
		}
		seen[hash] = columns
	}
}

func TestThePublishedSchemaHasTheKeysOfAFileColumn(t *testing.T) {
	text, err := project.Schema("pipeline")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Columns struct {
				AdditionalProperties struct {
					OneOf []struct {
						Properties map[string]struct {
							Type string
							Enum []string
						}
					}
				}
			}
		}
	}
	if err := json.Unmarshal(text, &schema); err != nil {
		t.Fatal(err)
	}
	entry := schema.Properties.Columns.AdditionalProperties.OneOf[1].Properties
	if got := entry["from"]; got.Type != "string" || !slices.Equal(got.Enum, []string{"file_name", "sheet_name", "row_number"}) {
		t.Errorf("from is %+v, want one of the three words", got)
	}
	if got := entry["format"]; got.Type != "string" {
		t.Errorf("format is %+v, want a string", got)
	}
}
