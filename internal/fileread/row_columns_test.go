package fileread_test

// The file columns a format reader fills itself (ADR 0024, file sources spec
// #394, section 6; issue #401), and the names no column of the data may
// have.

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

func TestARecordsNumberIsItsPositionInItsOwnFileFromOne(t *testing.T) {
	for name, tc := range map[string]struct {
		written fileread.CSVKeys
		columns []fileread.Column
		files   []string
		want    []string
	}{
		"the header is not counted": {
			fileread.CSVKeys{}, columns("a nvarchar(20)"), []string{"a,b\nx,1\ny,2\n"}, []string{`"x" | 1`, `"y" | 2`},
		},
		"each file is numbered on its own": {
			fileread.CSVKeys{}, columns("a nvarchar(20)"), []string{"a,b\nx,1\ny,2\n", "a,b\nz,3\n"}, []string{`"x" | 1`, `"y" | 2`, `"z" | 1`},
		},
		"no header": {
			fileread.CSVKeys{NoHeader: true}, []fileread.Column{at(1, "a nvarchar(20)")}, []string{"x,1\ny,2\n"}, []string{`"x" | 1`, `"y" | 2`},
		},
		"lines above the header": {
			fileread.CSVKeys{SkipRows: 2}, columns("a nvarchar(20)"), []string{"made\ntoday\na,b\nx,1\n"}, []string{`"x" | 1`},
		},
		"blank lines are no records": {
			fileread.CSVKeys{}, columns("a nvarchar(20)"), []string{"a\n\nx\n\n\ny\n"}, []string{`"x" | 1`, `"y" | 2`},
		},
		"a record of several lines is one": {
			fileread.CSVKeys{}, columns("a nvarchar(20)"), []string{"a,b\n\"x\n\nx\",1\ny,2\n"}, []string{"\"x\n\nx\" | 1", `"y" | 2`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := duckDB(t)
			read := fileread.Read{Format: "csv", CSV: tc.written, Columns: tc.columns, RowColumns: []fileread.RowColumn{{Name: "source row", From: fileread.RowNumber}}}
			for i, content := range tc.files {
				read.Files = append(read.Files, dataFile(t, string(rune('a'+i))+".csv", content))
			}
			if _, err := read.Into(context.Background(), db, "orders"); err != nil {
				t.Fatal(err)
			}
			if got, want := staged(t, db, "orders"), append([]string{"a VARCHAR, source row BIGINT"}, tc.want...); !slices.Equal(got, want) {
				t.Errorf("the table holds %q\nwant %q", got, want)
			}
		})
	}
}

func TestAColumnOfTheDataWithAFileColumnsNameFailsTheRead(t *testing.T) {
	read := func(written fileread.CSVKeys, listed []fileread.Column, content string) error {
		_, err := fileread.Read{Format: "csv", CSV: written, Columns: listed, FileColumns: []string{"month", "source_file"},
			Files: []fileread.DataFile{dataFile(t, "2026/orders.csv", content)}}.Into(context.Background(), duckDB(t), "orders")
		return err
	}
	// It is told as a header is matched, and whether it is listed or not.
	err := read(fileread.CSVKeys{}, columns("a int"), "a,Source File\n1,2\n")
	const want = `the data file 2026/orders.csv has a column "Source File", the 2nd, and source_file is a file column of the pipeline: give the file column another name`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v\nwant an error that says %s", err, want)
	}
	if err := read(fileread.CSVKeys{}, columns("a int"), "a,months\n1,2\n"); err != nil {
		t.Errorf("a column of another name: %v", err)
	}
	// With no header a file's columns have no names.
	if err := read(fileread.CSVKeys{NoHeader: true}, []fileread.Column{at(2, "a int")}, "month,1\n"); err != nil {
		t.Errorf("a file with no header: %v", err)
	}
}

func TestACSVFileHasNoSheet(t *testing.T) {
	_, err := fileread.Read{Format: "csv", Columns: columns("a int"), RowColumns: []fileread.RowColumn{{Name: "sheet", From: fileread.SheetName}},
		Files: []fileread.DataFile{dataFile(t, "orders.csv", "a\n1\n")}}.Into(context.Background(), duckDB(t), "orders")
	if err == nil || !strings.Contains(err.Error(), "sheet") {
		t.Errorf("got %v, want an error that says a csv file has no sheet", err)
	}
}
