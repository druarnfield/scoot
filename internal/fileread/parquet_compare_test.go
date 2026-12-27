package fileread_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

// footers reads a file set written as "file: name TYPE, name TYPE".
func footers(files ...string) []fileread.Footer {
	var out []fileread.Footer
	for _, written := range files {
		name, columns, _ := strings.Cut(written, ": ")
		footer := fileread.Footer{File: name}
		for _, c := range strings.Split(columns, ", ") {
			column, typ, _ := strings.Cut(c, " ")
			footer.Columns = append(footer.Columns, fileread.FooterColumn{Name: column, Type: typ})
		}
		out = append(out, footer)
	}
	return out
}

// compared is what a comparison gives, in one line: the columns loaded, each
// with the type the set agreed on, or the disagreement, or the error.
func compared(columns []fileread.Column, set []fileread.Footer) string {
	loaded, differ, err := fileread.Compare(columns, set)
	switch {
	case err != nil:
		return "error: " + err.Error()
	case differ != nil:
		other := "lacks it"
		if differ.OtherType != "" {
			other = "has " + differ.OtherType
		}
		return fmt.Sprintf("%s: %s has %s, %s %s", differ.Column, differ.One, differ.OneType, differ.Other, other)
	}
	var out []string
	for _, c := range loaded {
		stated := c.FileType
		if stated == "" {
			stated = "-"
		}
		out = append(out, c.Name+" "+stated)
	}
	return strings.Join(out, ", ")
}

// The files of one file set are compared by column name, order free: a
// column some lack, or whose type differs, is a disagreement that names the
// column and two of the files, unless the pipeline lists it as optional or
// gives it a type. Nothing is widened, not int to bigint.
func TestTheFootersOfOneFileSetAreComparedByColumnName(t *testing.T) {
	jan, feb := "jan.parquet: id INT64, net DECIMAL(12,2), note STRING", "feb.parquet: NOTE STRING, Net DECIMAL(12,2), ID INT64"
	typed := func(name, typ string) fileread.Column { return fileread.Column{Name: name, Type: typ, Nullable: true} }
	optional := func(name string) fileread.Column { return fileread.Column{Name: name, Optional: true, Nullable: true} }
	cases := []struct {
		what    string
		columns []fileread.Column
		files   []string
		want    string
	}{
		{"no column is listed: every column of the files, as the first file orders and writes them", nil, []string{jan, feb},
			"id INT64, net DECIMAL(12,2), note STRING"},
		{"the listed columns, in the pipeline's order", untyped("note", "id"), []string{jan, feb}, "note STRING, id INT64"},
		{"a column that is not listed may differ", untyped("id"), []string{jan, "feb.parquet: id INT64, net DOUBLE"}, "id INT64"},
		{"a type differs", untyped("id", "net"), []string{jan, feb, "mar.parquet: id INT64, net DECIMAL(12,4)"},
			"net: jan.parquet has DECIMAL(12,2), mar.parquet has DECIMAL(12,4)"},
		{"nothing is widened", nil, []string{"a.parquet: id INT32", "b.parquet: id INT64"}, "id: a.parquet has INT32, b.parquet has INT64"},
		{"a later file lacks a column", nil, []string{jan, "feb.parquet: id INT64, net DECIMAL(12,2)"}, "note: jan.parquet has STRING, feb.parquet lacks it"},
		{"the first file lacks a column", nil, []string{"jan.parquet: id INT64", feb}, "NOTE: feb.parquet has STRING, jan.parquet lacks it"},
		{"a listed column a file lacks", untyped("id", "note"), []string{"jan.parquet: id INT64", feb}, "note: feb.parquet has STRING, jan.parquet lacks it"},
		{"an optional column some lack", []fileread.Column{optional("note"), {Name: "id", Nullable: true}}, []string{"jan.parquet: id INT64", feb}, "note STRING, id INT64"},
		{"an optional column must still be of one type", []fileread.Column{optional("note")}, []string{"a.parquet: note STRING", "b.parquet: id INT32", "c.parquet: note INT32"},
			"note: a.parquet has STRING, c.parquet has INT32"},
		{"an optional column no file has", []fileread.Column{optional("note"), {Name: "id", Nullable: true}}, []string{"jan.parquet: id INT64"}, "note -, id INT64"},
		{"a column no file has", untyped("id", "region"), []string{jan, feb}, "id INT64, region -"},
		{"a column given a type may differ and be lacked", []fileread.Column{typed("id", "bigint"), typed("net", "decimal(18,4)")},
			[]string{"a.parquet: id INT32, net DOUBLE", "b.parquet: id INT64", "c.parquet: net DECIMAL(12,2)"}, "id INT32, net DOUBLE"},
		{"a type with no SQL Server type is seen under a declared type", []fileread.Column{typed("tags", "nvarchar(100)")},
			[]string{"a.parquet: tags STRING", "b.parquet: tags LIST"}, "tags LIST"},
		{"two columns of one name that is loaded", untyped("id"), []string{jan, "feb.parquet: id INT64, Id INT64"},
			"error: the data file feb.parquet has two columns named id, id and Id: a column is found by its name, whatever its case, so neither can be loaded"},
		{"two columns of one name that is not loaded", untyped("net"), []string{"feb.parquet: id INT64, Id INT32, net DOUBLE"}, "net DOUBLE"},
		{"the row's number is no column of the file", []fileread.Column{{Name: "id", Nullable: true}, {Name: "line", Type: "int", RowNumber: true}}, []string{jan}, "id INT64, line -"},
	}
	for _, c := range cases {
		if got := compared(c.columns, footers(c.files...)); got != c.want {
			t.Errorf("%s:\n  %s\nwant\n  %s", c.what, got, c.want)
		}
	}
}
