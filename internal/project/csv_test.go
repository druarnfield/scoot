package project_test

// The csv block, and how an entry of columns is found in a CSV file (file
// sources spec #394, sections 7, 8 and 18; #402).

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const localShare = "type: local\nroot: /mnt/sales\n"

// withCSV is a pipeline that reads a CSV file, its csv block's keys from
// line 5 and its columns below them.
func withCSV(block, columns string) string {
	return "source: sales_share\nfiles: 2026/orders.csv\nformat: csv\ncsv:\n" + block +
		"columns:\n" + columns + "target: stg.orders\nstrategy: full\n"
}

func TestTheKeysOfTheCSVBlockAreChecked(t *testing.T) {
	const listed = "  order_no: nvarchar(20)\n"
	for name, tc := range map[string]struct {
		block string
		want  []string
	}{
		"every key":                {"  delimiter: \"|\"\n  quote: \"'\"\n  escape: \"\\\\\"\n  header_rows: 1\n  skip_rows: 3\n  encoding: latin-1\n", nil},
		"a tab by its word":        {"  delimiter: tab\n", nil},
		"a tab itself":             {"  delimiter: \"\\t\"\n", nil},
		"a delimiter of two bytes": {"  delimiter: §\n", nil},
		"no quote":                 {"  quote: none\n", nil},
		"utf-16":                   {"  encoding: utf-16\n", nil},
		"utf-8":                    {"  encoding: utf-8\n", nil},
		"another encoding":         {"  encoding: shift-jis\n", []string{`:5: encoding: "shift-jis" is not an encoding scoot reads; it is utf-8, utf-16, latin-1 or windows-1252`}},
		"an encoding by its other name": {
			"  encoding: utf8\n", []string{`:5: encoding: "utf8" is not an encoding scoot reads; it is utf-8, utf-16, latin-1 or windows-1252`},
		},
		"a delimiter of two characters": {"  delimiter: \"||\"\n", []string{`:5: delimiter: "||" is not one character, or the word tab`}},
		"no delimiter":                  {"  delimiter: \"\"\n", []string{`:5: delimiter: "" is not one character, or the word tab`}},
		"a line break as the delimiter": {"  delimiter: \"\\n\"\n", []string{`:5: delimiter: a line break ends a record, and cannot be the delimiter`}},
		"a quote of two bytes":          {"  quote: \"«\"\n", []string{`:5: quote: "«" is not one ASCII character, or the word none`}},
		"a space as the quote":          {"  quote: \" \"\n", []string{`:5: quote: a space or a line break cannot be the quote`}},
		"an escape of two":              {"  escape: \"\\\\\\\\\"\n", []string{`:5: escape: "\\\\" is not one ASCII character`}},
		"an escape and no quote":        {"  quote: none\n  escape: \"\\\\\"\n", []string{`:6: escape: is what makes a quote inside quotes a character, and quote: none says there are no quotes`}},
		"the delimiter as the quote":    {"  delimiter: \"'\"\n  quote: \"'\"\n", []string{`:6: quote: "'" is the delimiter too`}},
		"the default as the delimiter":  {"  delimiter: \"\\\"\"\n", []string{`:5: delimiter: "\"" is the quote too, which is " unless quote: says another`}},
		"the delimiter as the escape":   {"  delimiter: \"|\"\n  escape: \"|\"\n", []string{`:6: escape: "|" is the delimiter too`}},
		"a header of two rows":          {"  header_rows: 2\n", []string{`:5: header_rows: 2 is neither 1 nor 0: a CSV file's header is one row, or none; lines above it are skip_rows`}},
		"fewer than none":               {"  skip_rows: -1\n", []string{`:5: skip_rows: -1 is less than 0`}},
		"a key there is not":            {"  comment: \"#\"\n", []string{`:5: unknown key "comment"`}},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share(localShare, withCSV(tc.block, listed))), want...)
		})
	}
}

func TestACSVBlockBelongsToTheCSVFormat(t *testing.T) {
	block := "csv: {delimiter: \";\"}\n"
	for format, first := range map[string][]string{
		"parquet": nil,
		"excel":   {shareOrdersPath + ":3: format: excel needs an excel block"},
	} {
		loaded := load(t, share(localShare, replaced(t, shareOrders, "format: csv\n", "format: "+format+"\n"+block)))
		wantProblems(t, loaded, append(first, shareOrdersPath+":4: csv: is the block of format: csv, and this pipeline's format is "+format)...)
	}
	onOracle := "source: oracle_prod\ntable: FIN.ORDERS\n" + block + "target: stg.orders\nstrategy: full\n"
	wantProblems(t, load(t, share(localShare, onOracle)), shareOrdersPath+":3: csv: only a pipeline that gives files takes csv")
}

func TestHowAColumnIsFoundIsChecked(t *testing.T) {
	const header, noHeader = "  header_rows: 1\n", "  header_rows: 0\n"
	for name, tc := range map[string]struct {
		block, columns string
		want           []string
	}{
		"every key": {header, "  net: {type: int, header: \"Net*\", column: 3, optional: true}\n  tax: {type: int, header: [Tax, \"VAT ?\"]}\n", nil},
		"a header that is empty": {
			header, "  net: {type: int, header: \"\"}\n", []string{`:7: header: must not be empty: a column with no header is found by column:`},
		},
		"one that is of spaces":      {header, "  net: {type: int, header: [Net, \" \"]}\n", []string{`:7: header: must not be empty…`}},
		"a list of none":             {header, "  net: {type: int, header: []}\n", []string{`:7: header: at least one is needed`}},
		"a header that is a mapping": {header, "  net: {type: int, header: {a: b}}\n", []string{`:7: header: expected a string or a list of them, found a mapping`}},
		"a position from 0":          {header, "  net: {type: int, column: 0}\n", []string{`:7: column: 0 is not a position: the first column is 1`}},
		"a letter":                   {header, "  net: {type: int, column: C}\n", []string{`:7: column: "C" is not a position: a column of a csv file is found by its number, and the first is 1`}},
		"no header, by position":     {noHeader, "  net: {type: int, column: 3}\n  tax: {type: int, column: 4, optional: true}\n", nil},
		"no header and no position": {
			noHeader, "  net: int\n  tax: {type: int, column: 4}\n", []string{`:7: net: header_rows: 0 reads by position, so it needs column:, its place in the file from 1`},
		},
		"no header and a header": {
			noHeader, "  net: {type: int, column: 3, header: Net}\n", []string{`:7: header: header_rows: 0 says the files have no header to find Net by`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share(localShare, withCSV(tc.block, tc.columns))), want...)
		})
	}
}

func TestAColumnOverrideOfADatabasePipelineTakesNoKeyOfAFileColumn(t *testing.T) {
	f := validProject().with(files{"pipelines/keys.yaml": "source: erp\ntable: dbo.orders\ntarget: stg.keys\nstrategy: full\ncolumns:\n" +
		"  amount: {type: int, header: Net, column: 3, optional: true}\n"})
	wantProblems(t, load(t, f),
		"pipelines/keys.yaml:6: header: only a pipeline that reads data files takes header",
		"pipelines/keys.yaml:6: column: only a pipeline that reads data files takes column",
		"pipelines/keys.yaml:6: optional: only a pipeline that reads data files takes optional",
	)
}

func TestTheCSVBlockAndTheColumnsAsAReadTakesThem(t *testing.T) {
	loaded := load(t, share(localShare, withCSV(
		"  delimiter: tab\n  quote: none\n  header_rows: 0\n  skip_rows: 2\n  encoding: utf-16\n",
		"  net: {type: int, column: 3, optional: true}\n  tax: {type: int, column: 1, nullable: false}\n")))
	wantProblems(t, loaded)
	pipeline := func() *project.Pipeline {
		for _, p := range loaded.Project.Pipelines {
			if p.Name == "orders" {
				return p
			}
		}
		t.Fatal("no pipeline orders")
		return nil
	}
	p := pipeline()
	if got, want := p.CSVKeys(), (project.CSVKeys{Delimiter: "\t", NoQuote: true, NoHeader: true, SkipRows: 2, Encoding: "utf-16"}); got != want {
		t.Errorf("the keys are %+v, want %+v", got, want)
	}
	want := []project.FileColumn{
		{Name: "net", Type: "int", Nullable: true, Position: 3, Optional: true},
		{Name: "tax", Type: "int", Position: 1},
	}
	if got := p.FileColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("the columns are %+v, want %+v", got, want)
	}

	// With no block, every key has its default.
	loaded = load(t, share(localShare, strings.Replace(shareOrders, "units: int", "units: {type: int, header: [Units, \"Each*\"]}", 1)))
	wantProblems(t, loaded)
	if got := pipeline().CSVKeys(); got != (project.CSVKeys{}) {
		t.Errorf("with no csv block the keys are %+v, want every default", got)
	}
	if got := pipeline().FileColumns()[1].Header; !reflect.DeepEqual(got, []string{"Units", "Each*"}) {
		t.Errorf("the header of units is %q", got)
	}
}

func TestTheSchemaOfTheCSVBlock(t *testing.T) {
	const listed = "  net: {type: int, header: [Net, \"N*\"], column: 3, optional: true}\n  tax: {type: int, header: Tax}\n"
	wantValid(t, "pipeline", withCSV("  delimiter: tab\n  quote: none\n  escape: \"^\"\n  header_rows: 0\n  skip_rows: 2\n  encoding: latin-1\n", listed))
	for block, mention := range map[string]string{
		"  encoding: cp1252\n": "encoding", "  header_rows: 2\n": "header_rows", "  skip_rows: -1\n": "skip_rows", "  comment: x\n": "comment",
	} {
		wantInvalid(t, "pipeline", withCSV(block, listed), mention)
	}
	wantInvalid(t, "pipeline", withCSV("  skip_rows: 1\n", "  net: {type: int, column: 0}\n"), "net")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: full\ncsv: {skip_rows: 1}\n", "files")
}

// The dialect's keys and the conversion's are given in one block, and each
// is checked by its own rules (#399, #402).
func TestOneCSVBlockHoldsTheDialectAndTheConversionsKeys(t *testing.T) {
	const listed = "  net: {type: \"decimal(18,2)\", header: Net, symbols: [\"£\"]}\n"
	good := withCSV("  delimiter: \";\"\n  skip_rows: 1\n  decimal_mark: \",\"\n  null_words: [\"-\"]\n", listed)
	loaded := load(t, share(localShare, good))
	wantProblems(t, loaded)
	wantValid(t, "pipeline", good)
	for _, p := range loaded.Project.Pipelines {
		if p.Name != "orders" {
			continue
		}
		if got := p.CSVKeys(); got != (project.CSVKeys{Delimiter: ";", SkipRows: 1}) {
			t.Errorf("the dialect is %+v", got)
		}
		if got := p.FileBlock(); got.DecimalMark != "," || !reflect.DeepEqual(got.NullWords, []string{"-"}) {
			t.Errorf("the conversion's keys are %+v", got)
		}
	}
	wantProblems(t, load(t, share(localShare, withCSV("  delimiter: \"||\"\n  decimal_mark: \",,\"\n", listed))),
		shareOrdersPath+`:5: delimiter: "||" is not one character, or the word tab`,
		shareOrdersPath+`:6: decimal_mark: …`)
}
