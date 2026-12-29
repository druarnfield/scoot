package project_test

// The conversion's keys in a pipeline file (file sources spec #394, sections
// 7 and 18; ADR 0026): on a column, and once in the csv block, with every
// key and value validate refuses for types and formats.

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/project"
)

const keyedSales = `source: sales_share
files: 2026/sales.csv
format: csv
csv:
  decimal_mark: ","
  thousands_mark: "."
  negative: [brackets]
  symbols: ["£"]
  formats: [d/M/yyyy, "d/M/yyyy H:mm"]
  null_words: ["-", n/a]
columns:
  id: uniqueidentifier
  net: {type: "decimal(18,2)", symbols: ["$", US$], negative: [brackets, trailing_minus]}
  share: {type: "decimal(9,4)", percent: true, decimal_mark: ".", thousands_mark: " "}
  sold_on: {type: date, formats: [yyyyMMdd]}
  paid: {type: bit, yes: [Y, ja, 1], no: [N, nein, 0], nullable: false}
  worked: {type: "decimal(9,2)", duration: hours}
  note: nvarchar(200)
target: stg.sales
strategy: full
`

func TestAFilePipelineDeclaresTheConversionsKeysOnAColumnAndInTheCSVBlock(t *testing.T) {
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", keyedSales))
	wantProblems(t, loaded)
	var sales *project.Pipeline
	for _, p := range loaded.Project.Pipelines {
		if p.Name == "orders" {
			sales = p
		}
	}
	wantBlock := conversion.Block{
		DecimalMark: ",", ThousandsMark: ".", Negative: []string{"brackets"}, Symbols: []string{"£"},
		Formats: []string{"d/M/yyyy", "d/M/yyyy H:mm"}, NullWords: []string{"-", "n/a"},
	}
	if got := sales.FileBlock(); !reflect.DeepEqual(got, wantBlock) {
		t.Errorf("FileBlock = %+v, want %+v", got, wantBlock)
	}
	want := []project.FileColumn{
		{Name: "id", Type: "uniqueidentifier", Nullable: true},
		{Name: "net", Type: "decimal(18,2)", Nullable: true, Keys: conversion.Keys{Symbols: []string{"$", "US$"}, Negative: []string{"brackets", "trailing_minus"}}},
		{Name: "share", Type: "decimal(9,4)", Nullable: true, Keys: conversion.Keys{Percent: true, DecimalMark: ".", ThousandsMark: " "}},
		{Name: "sold_on", Type: "date", Nullable: true, Keys: conversion.Keys{Formats: []string{"yyyyMMdd"}}},
		{Name: "paid", Type: "bit", Nullable: false, Keys: conversion.Keys{Yes: []string{"Y", "ja", "1"}, No: []string{"N", "nein", "0"}}},
		{Name: "worked", Type: "decimal(9,2)", Nullable: true, Keys: conversion.Keys{Duration: "hours"}},
		{Name: "note", Type: "nvarchar(200)", Nullable: true},
	}
	if got := sales.FileColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("FileColumns =\n  %+v\nwant\n  %+v", got, want)
	}
}

// A list given as empty replaces the block's with nothing, which is not the
// same as a list that is not given.
func TestAnEmptyListOnAColumnIsGiven(t *testing.T) {
	text := replaced(t, keyedSales, `symbols: ["$", US$], negative: [brackets, trailing_minus]`, `symbols: []`)
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", text))
	wantProblems(t, loaded)
	for _, p := range loaded.Project.Pipelines {
		if p.Name != "orders" {
			continue
		}
		if net := p.FileColumns()[1].Keys; net.Symbols == nil || len(net.Symbols) != 0 || net.Negative != nil {
			t.Errorf("net's keys are %#v, want symbols given as empty and negative not given", net)
		}
	}
}

func TestValidateRefusesEveryKeyAndValueOfTypesAndFormats(t *testing.T) {
	const letters = "d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt and f to fffffff"
	for name, tc := range map[string]struct {
		old, new string
		want     []string
	}{
		"a key on a column whose type cannot take it": {
			"note: nvarchar(200)", `note: {type: nvarchar(200), thousands_mark: ",", formats: [d/M/yyyy], yes: [y], no: [n], percent: true, duration: hours}`,
			[]string{
				":18: thousands_mark: only a number takes thousands_mark, and nvarchar(200) is not one",
				":18: formats: only a date or a time takes formats, and nvarchar(200) is not one",
				":18: yes: only a bit column takes yes, and nvarchar(200) is not one",
				":18: no: only a bit column takes no, and nvarchar(200) is not one",
				":18: percent: only a number takes percent, and nvarchar(200) is not one",
				":18: duration: only a number takes duration, and nvarchar(200) is not one",
			},
		},
		"a number's key on a date": {
			"formats: [yyyyMMdd]", `decimal_mark: ","`, []string{":15: decimal_mark: only a number takes decimal_mark, and date is not one"},
		},
		"a letter that is not known": {
			"formats: [yyyyMMdd]", `formats: [d/M/yyyy, "%d/%m/%Y"]`,
			[]string{`:15: formats: "%d/%m/%Y" holds Y, which is not among the letters taken: ` + letters + `; other text goes in quotes`},
		},
		"a time zone offset": {
			"sold_on: {type: date, formats: [yyyyMMdd]}", `sold_on: {type: datetime2(0), formats: ["d/M/yyyy HH:mm zzz"]}`,
			[]string{`:15: formats: "d/M/yyyy HH:mm zzz" holds a time zone offset (zzz), which scoot does not take`},
		},
		"two runs of digits of unfixed width": {
			"formats: [yyyyMMdd]", "formats: [dMyyyy]",
			[]string{`:15: formats: "dMyyyy" has two runs of digits with nothing between them, the first of one digit or two (d): write dd, or put something between them`},
		},
		"a date format without a day": {
			"formats: [yyyyMMdd]", "formats: [MMM yyyy]",
			[]string{`:15: formats: "MMM yyyy" holds part of a date, and a date needs a day (d or dd), a month and a year: scoot invents none`},
		},
		"a format of a time on a date column": {
			"formats: [yyyyMMdd]", `formats: ["H:mm"]`, []string{`:15: formats: "H:mm" holds no date, and a format for date holds a day, a month and a year`},
		},
		"a format in the block": {
			`formats: [d/M/yyyy, "d/M/yyyy H:mm"]`, `formats: [d/M/yyyy, "Hmm"]`,
			[]string{`:9: formats: "Hmm" has two runs of digits with nothing between them, the first of one digit or two (H): write HH, or put something between them`},
		},
		"a thousands mark equal to the decimal mark": {
			`percent: true, decimal_mark: ".", thousands_mark: " "`, `thousands_mark: ","`,
			[]string{`:14: thousands_mark: "," is the decimal mark too; declare a decimal_mark that is not`},
		},
		"a column's decimal mark equal to the block's thousands mark": {
			`percent: true, decimal_mark: ".", thousands_mark: " "`, `decimal_mark: "."`,
			[]string{`:14: decimal_mark: "." is the thousands mark too, which the block gives; declare a thousands_mark that is not`},
		},
		"the block's marks equal": {
			"  decimal_mark: \",\"\n  thousands_mark: \".\"\n", "  thousands_mark: \".\"\n",
			[]string{`:5: thousands_mark: "." is the decimal mark too; declare a decimal_mark that is not`},
		},
		"a mark of two characters": {
			`thousands_mark: " "`, `thousands_mark: ".."`, []string{`:14: thousands_mark: a mark is one character, and ".." is 2`},
		},
		"the percent sign as a symbol": {
			`symbols: ["$", US$]`, `symbols: ["$", "%"]`,
			[]string{`:13: symbols: "%" is not a symbol to remove: it divides the number by 100, which is percent: true`},
		},
		"the percent sign as a symbol of the block": {
			`symbols: ["£"]`, `symbols: ["%"]`,
			[]string{`:8: symbols: "%" is not a symbol to remove: it divides the number by 100, which is percent: true`},
		},
		"a way to write a negative that is not one": {
			"negative: [brackets, trailing_minus]", "negative: [brackets, red]",
			[]string{`:13: negative: "red" is not a way to write a negative number; it is brackets or trailing_minus`},
		},
		"yes without no": {
			"yes: [Y, ja, 1], no: [N, nein, 0]", "yes: [Y]", []string{":16: yes: yes and no replace the whole set of words together, so yes needs no beside it"},
		},
		"no without yes": {
			"yes: [Y, ja, 1], no: [N, nein, 0]", "no: [N]", []string{":16: no: yes and no replace the whole set of words together, so no needs yes beside it"},
		},
		"lists that share a word": {
			"no: [N, nein, 0]", "no: [N, JA]", []string{`:16: no: "JA" is a word of yes too, whatever its case`},
		},
		"an empty null word": {
			`null_words: ["-", n/a]`, `null_words: ["-", " "]`, []string{":10: null_words: a null word cannot be empty text: an empty value is already NULL"},
		},
		"a unit that is not one": {
			"duration: hours", "duration: weeks", []string{`:17: duration: "weeks" is not a unit; it is hours, minutes, seconds or days`},
		},
		"percent with duration": {
			"duration: hours", "duration: hours, percent: true",
			[]string{":17: percent: a column with duration reads h:mm or h:mm:ss and no number, so it takes no percent"},
		},
		"a key of a column in the block": {
			"  null_words: [\"-\", n/a]\n", "  percent: true\n", []string{`:10: unknown key "percent"`},
		},
		"a key of the block on a column": {
			"note: nvarchar(200)", `note: {type: nvarchar(200), null_words: ["-"]}`, []string{`:18: unknown key "null_words"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for _, w := range tc.want {
				want = append(want, shareOrdersPath+w)
			}
			wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", replaced(t, keyedSales, tc.old, tc.new))), want...)
		})
	}
}

// A problem of one entry of a list is at that entry.
func TestAProblemOfAFormatIsAtItsEntry(t *testing.T) {
	text := replaced(t, keyedSales, "sold_on: {type: date, formats: [yyyyMMdd]}", "sold_on:\n    type: date\n    formats:\n      - d/M/yyyy\n      - MMM yyyy")
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", text))
	if len(loaded.Problems) != 1 || loaded.Problems[0].Line != 19 || !strings.HasPrefix(loaded.Problems[0].Message, `formats: "MMM yyyy"`) {
		t.Errorf("the problems are %+v, want the one of MMM yyyy, on line 19", loaded.Problems)
	}
}

// The conversion's keys and the csv block are a file pipeline's.
func TestOnlyAPipelineThatReadsDataFilesTakesTheConversionsKeys(t *testing.T) {
	onTable := "source: erp\ntable: dbo.orders\ntarget: stg.keyed\nstrategy: full\ncsv:\n  decimal_mark: \",\"\ncolumns:\n  amount: {type: \"decimal(18,2)\", thousands_mark: \",\", percent: true}\n  placed: {nullable: false, formats: [d/M/yyyy]}\n"
	wantProblems(t, load(t, validProject().with(files{"pipelines/keyed.yaml": onTable})),
		"pipelines/keyed.yaml:6: csv: only a pipeline that gives files takes csv",
		"pipelines/keyed.yaml:8: thousands_mark: only a column of a pipeline that reads data files takes thousands_mark",
		"pipelines/keyed.yaml:8: percent: only a column of a pipeline that reads data files takes percent",
		"pipelines/keyed.yaml:9: formats: only a column of a pipeline that reads data files takes formats",
	)
}
