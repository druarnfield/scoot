package extract_test

// The file columns of an extract (ADR 0024, file sources spec #394, section
// 6; issue #401), over a local source and DuckDB alone.

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/source"
)

// everyFileColumn reads units with a file column of each kind a CSV file has.
func everyFileColumn(pattern string) extract.Files {
	return extract.Files{
		Pattern: pattern,
		NameParts: []extract.NamePartColumn{
			{Name: "region", Type: "nvarchar(450)", Nullable: true}, {Name: "month", Type: "date", Format: "yyyy-MM"},
		},
		From: []extract.FromColumn{
			{Name: "source_row", From: fileread.RowNumber, Type: "int", Nullable: true}, {Name: "source_file", From: extract.FileName, Type: "nvarchar(450)"},
		},
	}
}

func rowsOf(t *testing.T, db *duck.DB, table string) []string {
	t.Helper()
	described, err := db.QueryContext(context.Background(), "SELECT column_name || ' ' || data_type FROM information_schema.columns WHERE table_name = ? ORDER BY ordinal_position", table)
	if err != nil {
		t.Fatal(err)
	}
	defer described.Close()
	var out, names []string
	for described.Next() {
		var one string
		if err := described.Scan(&one); err != nil {
			t.Fatal(err)
		}
		out = append(out, one)
		name, _, _ := strings.Cut(one, " ")
		names = append(names, "CAST(\""+name+"\" AS VARCHAR)")
	}
	out = []string{strings.Join(out, ", ")}
	held, err := db.QueryContext(context.Background(), "SELECT concat_ws(' | ', "+strings.Join(names, ", ")+") FROM "+table+" ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	for held.Next() {
		var one string
		if err := held.Scan(&one); err != nil {
			t.Fatal(err)
		}
		out = append(out, one)
	}
	return out
}

func TestFileColumnsStandAfterTheDatasNamePartsFirst(t *testing.T) {
	db := duckDB(t)
	query, _ := pick(t, db, map[string]string{
		"it's/sales-2026-11.csv":  "units\n5\n6\n",
		"north/sales-2026-10.csv": "units\n7\n",
	}, everyFileColumn("{region}/sales-{month}.csv"), extract.Progress{})
	if got, want := query.Columns(), []source.Column{
		{Name: "units", Type: "int", Nullable: true}, {Name: "region", Type: "nvarchar(450)", Nullable: true}, {Name: "month", Type: "date"},
		{Name: "source_row", Type: "int", Nullable: true}, {Name: "source_file", Type: "nvarchar(450)"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("the columns are %+v\nwant %+v", got, want)
	}
	if _, err := query.Extract(context.Background(), "stage"); err != nil {
		t.Fatal(err)
	}
	if got, want := rowsOf(t, db, "stage"), []string{
		"units INTEGER, region VARCHAR, month DATE, source_row BIGINT, source_file VARCHAR",
		"5 | it's | 2026-11-01 | 1 | it's/sales-2026-11.csv", "6 | it's | 2026-11-01 | 2 | it's/sales-2026-11.csv", "7 | north | 2026-10-01 | 1 | north/sales-2026-10.csv",
	}; !slices.Equal(got, want) {
		t.Errorf("the extract holds\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	if n := tables(t, db); n != 1 {
		t.Errorf("%d tables are left, want the extract's alone", n)
	}
}

func TestOneFileWithEachFileColumnAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		from extract.FromColumn
		want string
	}{
		"its name":    {extract.FromColumn{Name: "f", From: extract.FileName, Type: "nvarchar(450)", Nullable: true}, "units INTEGER, f VARCHAR; 5 | a.csv"},
		"its records": {extract.FromColumn{Name: "f", From: fileread.RowNumber, Type: "bigint", Nullable: true}, "units INTEGER, f BIGINT; 5 | 1"},
	} {
		t.Run(name, func(t *testing.T) {
			db := duckDB(t)
			query, _ := pick(t, db, map[string]string{"a.csv": "units\n5\n"}, extract.Files{Pattern: "a.csv", From: []extract.FromColumn{tc.from}}, extract.Progress{})
			if _, err := query.Extract(context.Background(), "stage"); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(rowsOf(t, db, "stage"), "; "); got != tc.want {
				t.Errorf("the extract holds %s, want %s", got, tc.want)
			}
		})
	}
}

func TestANamePartThatDoesNotFitItsTypeIsToldByTheListing(t *testing.T) {
	files := map[string]string{"x/sales-2026-10.csv": "units\n1\n", ".y/sales-13.csv": "units\n1\n"}
	for i := range 14 {
		files[fmt.Sprintf("x/sales-%02d.csv", i)] = "units\n1\n"
	}
	query, _ := pick(t, duckDB(t), files, everyFileColumn("{region}/sales-{month}.csv"), extract.Progress{})
	found := query.Files()
	if found.Matched != 15 || found.Misnamed != 14 || len(found.NameMisfits) != 10 {
		t.Fatalf("%d matched, %d misnamed and %d of them kept; want 15, 14 and the first 10", found.Matched, found.Misnamed, len(found.NameMisfits))
	}
	if got, want := found.NameMisfits[0], (extract.NameMisfit{File: "x/sales-00.csv", Part: "month", Text: "00", Type: "date", Reason: "does not fit the format yyyy-MM"}); got != want {
		t.Errorf("the first is %+v, want %+v", got, want)
	}
	// It is a matching file all the same.
	if len(found.FileSet) != 15 {
		t.Errorf("the file set is of %d files, want 15", len(found.FileSet))
	}
}

func TestAColumnOfAFileWithAFileColumnsNameFailsTheExtract(t *testing.T) {
	for _, name := range []string{"Month", "REGION", "Source Row", "source-file"} {
		query, _ := pick(t, duckDB(t), map[string]string{"n/sales-2026-10.csv": "units," + name + "\n1,2\n"}, everyFileColumn("{region}/sales-{month}.csv"), extract.Progress{})
		if _, err := query.Extract(context.Background(), "stage"); err == nil || !strings.Contains(err.Error(), "n/sales-2026-10.csv has a column "+`"`+name+`"`) {
			t.Errorf("%s: got %v, want an error that names the file and the column", name, err)
		}
	}
}
