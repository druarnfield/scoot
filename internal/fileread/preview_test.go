package fileread_test

// What a CSV data file holds beside what a run would make of it (file
// sources spec #394, section 22; #403).

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

// previewOf is a preview as lines: each column with where it was found, the
// columns not loaded, and each record with its values.
func previewOf(t *testing.T, read fileread.Read, most int) (columns, records []string, preview fileread.Preview) {
	t.Helper()
	preview, err := read.Preview(context.Background(), duckDB(t), most)
	if err != nil {
		t.Fatal(err)
	}
	at := func(found []fileread.HeaderColumn) string {
		var out []string
		for _, h := range found {
			out = append(out, fmt.Sprintf("%d %q", h.Place, h.Header))
		}
		return strings.Join(out, " and ")
	}
	for i, c := range preview.Columns {
		columns = append(columns, strings.TrimSpace(fmt.Sprintf("%s: %s %s", read.Columns[i].Name, at(c.Found), map[bool]string{false: "fails"}[c.Loads])))
	}
	columns = append(columns, "not loaded: "+at(preview.NotLoaded))
	or := func(s *string) string {
		if s == nil {
			return "-"
		}
		return fmt.Sprintf("%q", *s)
	}
	for _, r := range preview.First {
		line := fmt.Sprint(r.Number)
		for _, v := range r.Values {
			line += " | " + or(v.InFile) + " " + or(v.Became)
			if v.Rounded {
				line += " rounded"
			}
			if v.TimeDropped {
				line += " time dropped"
			}
			if v.Misfit != "" {
				line += " " + v.Misfit
			}
		}
		records = append(records, line)
	}
	return columns, records, preview
}

func TestAPreviewSetsEachRecordBesideWhatItBecame(t *testing.T) {
	t.Parallel()
	read := fileread.Read{
		Format:  fileread.CSV,
		Columns: columns("units int", "order_no nvarchar(20)", "net decimal(9,2)!", "ordered_on date"),
		Block:   fileread.Block{NullWords: []string{"n/a"}},
		Files: []fileread.DataFile{dataFile(t, "orders.csv", "Order No,Internal Note,Units,Net,,Ordered-On,,\n"+
			"A-1,x, 5 ,1.005,,2026-11-03 14:05:00\n\n\"A\n-2\",,n/a,\"1,204.50\",z,\n\"\",,,, ,\"  \"\n")},
	}
	found, records, preview := previewOf(t, read, -1)
	sameList(t, "the columns are", found, []string{
		`units: 3 "Units"`, `order_no: 1 "Order No"`, `net: 4 "Net"`, `ordered_on: 6 "Ordered-On"`, `not loaded: 2 "Internal Note" and 5 ""`,
	})
	sameList(t, "the records are", records, []string{
		`1 | " 5 " "5" | "A-1" "A-1" | "1.005" "1.01" rounded | "2026-11-03 14:05:00" "2026-11-03" time dropped`,
		`2 | "n/a" - | "A\n-2" "A\n-2" | "1,204.50" - "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: "," | - -`,
		`3 | - - | "" "" | - - there is no value, and the column is declared nullable: false | "  " -`,
	})
	// What a run fails on is worded as the run words it: it is the run's own
	// error.
	_, err := read.Into(context.Background(), duckDB(t), "orders")
	if err == nil || preview.Failure == nil || preview.Failure.Error() != err.Error() {
		t.Errorf("the preview fails with\n  %v\nand the read with\n  %v", preview.Failure, err)
	}
	if preview.Records != 3 {
		t.Errorf("%d records, want 3", preview.Records)
	}

	// Of fewer records the first are shown, and the whole file is still read
	// and reported.
	_, records, few := previewOf(t, read, 1)
	if len(records) != 1 || few.Records != 3 || few.Failure == nil || few.Failure.Error() != err.Error() {
		t.Errorf("the first record alone: %v of %d, failing with %v", records, few.Records, few.Failure)
	}
}

// A file a run cannot read is shown as far as its header goes, and fails in
// the run's words.
func TestAPreviewOfAFileARunCannotReadShowsItsHeader(t *testing.T) {
	t.Parallel()
	position := columns("units int")
	position[0].Position = 1
	optional := columns("order_no nvarchar(20)", "units int", "extra int")
	optional[2].Optional = true
	for _, c := range []struct {
		name, content string
		read          fileread.Read
		found         []string
	}{
		{"a header that was renamed", "Order Number,Units\nA-1,2\n", fileread.Read{Columns: columns("order_no nvarchar(20)", "units int")},
			[]string{`order_no:  fails`, `units: 2 "Units"`, `not loaded: 1 "Order Number"`}},
		{"a header given twice", "Units,order_no,units\n1,A-1,2\n", fileread.Read{Columns: columns("order_no nvarchar(20)", "units int")},
			[]string{`order_no: 2 "order_no"`, `units: 1 "Units" and 3 "units" fails`, `not loaded: `}},
		{"a column that is not where its entry says", "order_no,units\nA-1,2\n", fileread.Read{Columns: position},
			[]string{`units: 2 "units" fails`, `not loaded: 1 "order_no"`}},
		{"a malformed record", "order_no,units\nA-1,2\nA-2\n", fileread.Read{Columns: optional},
			[]string{`order_no: 1 "order_no"`, `units: 2 "units"`, `extra:`, `not loaded: `}},
		{"a column with a file column's name", "order_no,units,source\nA-1,2,x\n", fileread.Read{Columns: columns("units int"), FileColumns: []string{"source"}},
			[]string{`units: 2 "units"`, `not loaded: 1 "order_no" and 3 "source"`}},
		{"a file with no byte", "", fileread.Read{Columns: columns("units int")}, []string{`units:  fails`, `not loaded: `}},
	} {
		c.read.Format, c.read.Files = fileread.CSV, []fileread.DataFile{dataFile(t, "orders.csv", c.content)}
		found, records, preview := previewOf(t, c.read, -1)
		if strings.Join(found, "\n") != strings.Join(c.found, "\n") {
			t.Errorf("%s: the columns are\n  %s\nwant\n  %s", c.name, strings.Join(found, "\n  "), strings.Join(c.found, "\n  "))
		}
		_, err := c.read.Into(context.Background(), duckDB(t), "orders")
		if err == nil || preview.Failure == nil || preview.Failure.Error() != err.Error() || records != nil {
			t.Errorf("%s: the preview fails with\n  %v\nand the read with\n  %v\nrecords %v", c.name, preview.Failure, err, records)
		}
	}
}

func TestAPreviewOfAFileWithNoHeaderGoesByPosition(t *testing.T) {
	t.Parallel()
	listed := columns("units int", "gone int", "record int")
	listed[0].Position, listed[1].Position, listed[1].Optional, listed[2].Position = 3, 9, true, 1
	read := fileread.Read{Format: fileread.CSV, Columns: listed, CSV: fileread.CSVKeys{NoHeader: true}, Files: []fileread.DataFile{dataFile(t, "orders.csv", "1,x,3\n4,y,6\n")}}
	found, records, preview := previewOf(t, read, -1)
	sameList(t, "the columns are", found, []string{`units: 3 ""`, `gone:`, `record: 1 ""`, `not loaded: 2 ""`})
	sameList(t, "the records are", records, []string{`1 | "3" "3" | - - | "1" "1"`, `2 | "6" "6" | - - | "4" "4"`})
	if preview.Failure != nil {
		t.Error(preview.Failure)
	}
	// No record is a good file of no rows.
	read.Files = []fileread.DataFile{dataFile(t, "none.csv", "")}
	if _, _, preview := previewOf(t, read, -1); preview.Failure != nil || preview.Records != 0 {
		t.Errorf("an empty file: %+v", preview)
	}
}
