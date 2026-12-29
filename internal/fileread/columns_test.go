package fileread_test

// How a listed column is found in a CSV data file (file sources spec #394,
// sections 7 and 8; #402): by its name, by the header: its entry gives, by
// its position, or not at all where it is optional.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

// headed is a column found by the header its entry gives.
func headed(listed string, header ...string) fileread.Column {
	c := columns(listed)[0]
	c.Header = header
	return c
}

func optional(c fileread.Column) fileread.Column {
	c.Optional = true
	return c
}

func placed(c fileread.Column, position int) fileread.Column {
	c.Position = position
	return c
}

func TestAColumnIsFoundByTheHeaderItsEntryGives(t *testing.T) {
	db := duckDB(t)
	for name, tc := range map[string]struct {
		header string // the file's one column, beside another
		given  []string
		found  bool
	}{
		"the text itself":             {"Net (£)", []string{"Net (£)"}, true},
		"but for case and spaces":     {"\"NET\n(£)\"", []string{"net  (£)"}, true},
		"another text":                {"Net ($)", []string{"Net (£)"}, false},
		"a run of characters":         {"Sales 2026 / Net (£)", []string{"* 20?? / Net (£)"}, true},
		"a run of none":               {"Net", []string{"Net*"}, true},
		"two runs":                    {"a net b net c", []string{"*net*c"}, true},
		"a pattern is the whole name": {"Net sales", []string{"Net"}, false},
		"one character":               {"Net 1", []string{"Net ?"}, true},
		"one character and no more":   {"Net 12", []string{"Net ?"}, false},
		"a star itself":               {"Net*", []string{"Net~*"}, true},
		"and nothing else for it":     {"Net sales", []string{"Net~*"}, false},
		"a question mark itself":      {"Paid?", []string{"paid~?"}, true},
		"a tilde itself":              {"a~b", []string{"a~~b"}, true},
		"a tilde before a letter":     {"a~b", []string{"a~b"}, true},
		"the second of a list":        {"Net Sales", []string{"Net (£)", "Net S*"}, true},
		"none of a list":              {"Net Sales", []string{"Net (£)", "Gross*"}, false},
		// The entry's header is in the place of its name.
		"not the column's own name": {"net", []string{"Net (£)"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, "orders.csv", "zz,"+tc.header+"\n1,2\n", fileread.CSVKeys{}, headed("net int", tc.given...))
			switch {
			case tc.found && err != nil:
				t.Fatal(err)
			case tc.found:
				same(t, got, []string{"2"})
			case err == nil || !strings.Contains(err.Error(), "the data file orders.csv has no column net (header: "):
				t.Errorf("got %v and the error %v, want one that says the file has no such column", got, err)
			}
		})
	}
}

func TestAColumnsPositionAndItsHeaderMustBothHold(t *testing.T) {
	db := duckDB(t)
	memo := columns("memo nvarchar(5)")[0]
	const file = "id,memo,memo,,Net 1,Net 2\n1,a,b,c,5,6\n"
	for name, tc := range map[string]struct {
		column fileread.Column
		want   string
		fails  string
	}{
		"two columns of one name":           {memo, "", `the data file orders.csv has two columns for memo: "memo", the 2nd, and "memo", the 3rd; `},
		"and which of them":                 {placed(memo, 3), `"b"`, ""},
		"a name that is elsewhere":          {placed(memo, 1), "", `has memo as its 2nd column, "memo", and the entry says column: 1: both must hold`},
		"and is optional":                   {optional(placed(memo, 1)), "", "both must hold"},
		"a column with no header":           {at(4, "spare nvarchar(5)"), `"c"`, ""},
		"a header where there is none":      {placed(headed("spare int", "Spare"), 4), "", `has no column spare (header: "Spare") at column: 4 (which has no header): its header names`},
		"a name the file has not":           {at(1, "spare int"), "", `has no column spare at column: 1 (which is headed "id"): its header names`},
		"past the last":                     {at(9, "spare int"), "", "has no column spare: its header names id, memo, memo, a column with no name, Net 1 and Net 2"},
		"a pattern that two fit":            {headed("net int", "Net ?"), "", `has two columns for net (header: "Net ?"): "Net 1", the 5th, and "Net 2", the 6th; `},
		"and which of them by its position": {placed(headed("net int", "Net ?"), 6), "6", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, "orders.csv", file, fileread.CSVKeys{}, tc.column)
			switch {
			case tc.fails == "" && err != nil:
				t.Fatal(err)
			case tc.fails == "":
				same(t, got, []string{tc.want})
			case err == nil || !strings.Contains(err.Error(), tc.fails):
				t.Errorf("got %v and the error %v\nwant one that says %s", got, err, tc.fails)
			}
		})
	}
}

// A column with no header at the end of the file is read where a position
// names it, and every record must then have it.
func TestAColumnPastTheLastHeaderIsReadByItsPosition(t *testing.T) {
	db := duckDB(t)
	listed := []fileread.Column{columns("a int")[0], at(3, "c int")}
	got, err := readOne(t, db, "orders.csv", "a,b,\n1,2,3\n4,5,\n", fileread.CSVKeys{}, listed...)
	if err != nil {
		t.Fatal(err)
	}
	same(t, got, []string{"1 | 3", "4 | NULL"})
	_, err = readOne(t, db, "orders.csv", "a,b,\n1,2,3\n4,5\n", fileread.CSVKeys{}, listed...)
	if want := "record 2 has 2 fields, and its header names 3 columns"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}

func TestAnOptionalColumnTheFileLacksIsNULL(t *testing.T) {
	db := duckDB(t)
	id, spare := columns("id int")[0], optional(columns("spare nvarchar(5)")[0])
	for name, tc := range map[string]struct {
		content string
		written fileread.CSVKeys
		listed  []fileread.Column
		want    []string
	}{
		"by its name":         {"id\n1\n2\n", fileread.CSVKeys{}, []fileread.Column{spare, id}, []string{"NULL | 1", "NULL | 2"}},
		"and one that has it": {"spare,id\nx,1\n", fileread.CSVKeys{}, []fileread.Column{spare, id}, []string{`"x" | 1`}},
		"by its header":       {"id\n1\n", fileread.CSVKeys{}, []fileread.Column{id, optional(headed("spare date", "Spare*"))}, []string{"1 | NULL"}},
		"by its position":     {"1\n2\n", fileread.CSVKeys{NoHeader: true}, []fileread.Column{at(1, "id int"), optional(at(2, "spare int"))}, []string{"1 | NULL", "2 | NULL"}},
		// Its rows are there all the same.
		"every column": {"id,other\n1,\n2,x\n", fileread.CSVKeys{}, []fileread.Column{spare}, []string{"NULL", "NULL"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readOne(t, db, "orders.csv", tc.content, tc.written, tc.listed...)
			if err != nil {
				t.Fatal(err)
			}
			same(t, got, tc.want)
		})
	}
}

func TestAPositionPastTheFileWithNoHeaderFailsByName(t *testing.T) {
	_, err := readOne(t, duckDB(t), "orders.csv", "1,2\n", fileread.CSVKeys{NoHeader: true}, at(1, "id int"), at(3, "units int"))
	if want := "the data file orders.csv has no 3rd column, which is units: its first record has 2 fields"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error that says %s", err, want)
	}
}
