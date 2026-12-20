package ssas_test

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// How a column that declares no type, an MDX measure, is read (SSAS spec
// #123, section 10): as a double with no column override, and as the
// override says with one.

const measure = "[Measures].[m]"

// measured is a result with a row number and one measure column that
// declares no type.
var measured = []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: measure}}

// cells writes a result of one measure column: each cell is "type text",
// the type as its xsi:type without the xsd prefix, or "" for a blank. A
// cell of type string carries no xsi:type, which is how SSAS writes one.
func cells(written ...string) string {
	name := xmlatest.ElementName(measure)
	rows := make([]string, len(written))
	for i, cell := range written {
		rows[i] = row(measured[:1], strconv.Itoa(i+1))
		typ, text, _ := strings.Cut(cell, " ")
		switch {
		case cell == "":
		case typ == "string":
			rows[i] += "<" + name + ">" + text + "</" + name + ">"
		default:
			rows[i] += "<" + name + ` xsi:type="xsd:` + typ + `">` + text + "</" + name + ">"
		}
	}
	return xmlatest.Rowset(measured, rows...)
}

// stageAs stages the document's rows with the measure column read as given.
func stageAs(t *testing.T, document string, as ssas.Reading) (*duck.DB, error) {
	t.Helper()
	db := duckDB(t)
	st := query(t, serve(t, document))
	_, err := st.Stage(context.Background(), db, "extract", ssas.Staging{Names: serverNames(st), Readings: []ssas.Reading{{}, as}})
	return db, err
}

// measureColumn is the measure column's DuckDB type and its values as
// DuckDB prints them, in row order.
func measureColumn(t *testing.T, db *duck.DB) (string, []string) {
	t.Helper()
	described := table(t, db, "SELECT column_type FROM (DESCRIBE extract) WHERE column_name = '"+measure+"'")
	var values []string
	for _, line := range table(t, db, `SELECT CAST("`+measure+`" AS VARCHAR) FROM extract ORDER BY "t[id]"`) {
		values = append(values, line[0])
	}
	return described[0][0], values
}

// expectStaged checks the measure column's type and values.
func expectStaged(t *testing.T, db *duck.DB, err error, wantType string, want ...string) {
	t.Helper()
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	typ, got := measureColumn(t, db)
	if typ != wantType {
		t.Errorf("the measure is staged as %s, want %s", typ, wantType)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the measure's values:\n got %q\nwant %q", got, want)
	}
}

// expectRefused checks a failed read: the error names the column, the row
// and the cell's type, never holds the cell's value, and nothing is staged.
func expectRefused(t *testing.T, db *duck.DB, err error, row, cellType, value string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Stage read the cell: %v", table(t, db, "SELECT * FROM extract"))
	}
	for _, says := range []string{"column " + measure, "row " + row, cellType} {
		if !strings.Contains(err.Error(), says) {
			t.Errorf("the error does not say %q: %v", says, err)
		}
	}
	if strings.Contains(err.Error(), value) {
		t.Errorf("the error holds the cell's value %q: %v", value, err)
	}
	if got := tables(t, db); len(got) != 0 {
		t.Errorf("the failed statement left %v", got)
	}
}

// With no override every numeric cell is converted to a double, whatever
// type the cell carries, and a blank is a NULL.
func TestAnUndeclaredColumnIsReadAsADouble(t *testing.T) {
	db, err := stageAs(t, cells("short 7", "int -40000", "long 9007199254740993", "double 1.E-1", "decimal 700759.96", "",
		"double INF", "unsignedByte 255"), ssas.Reading{})
	expectStaged(t, db, err, "DOUBLE", "7.0", "-40000.0", "9007199254740992.0", "0.1", "700759.96", "NULL", "inf", "255.0")
}

// The cells no reading but text takes, each with the words that name its
// type and its value, which no error may hold.
var notNumbers = map[string][2]string{
	"string Sprocket &amp; Co":     {"a string", "Sprocket"},
	"dateTime 2024-01-02T00:00:00": {"a date", "2024-01-02"},
	"boolean true":                 {"a boolean", "true"},
}

// With no override a string, date or boolean cell fails the read, naming
// the column, the row and the cell's type.
func TestAnUndeclaredColumnReadAsADoubleRefusesACellThatIsNoNumber(t *testing.T) {
	for cell, c := range notNumbers {
		db, err := stageAs(t, cells("double 1.5", "", cell), ssas.Reading{})
		expectRefused(t, db, err, "3", c[0]+" cell", c[1])
	}
}

// Under a decimal(p,s) override a decimal or integer cell is read from its
// printed text into DECIMAL(p,s) exactly: the values here are ones no
// double holds.
func TestADecimalOverrideReadsAnUndeclaredColumnExactly(t *testing.T) {
	db, err := stageAs(t, cells("decimal 922337203685477.5807", "long 123456789012345", "decimal -0.0001", "short 7", "",
		"decimal 0.1", "decimal 1.50000000", "int -12"), ssas.Reading{As: ssas.AsDecimal, Precision: 19, Scale: 4})
	expectStaged(t, db, err, "DECIMAL(19,4)",
		"922337203685477.5807", "123456789012345.0000", "-0.0001", "7.0000", "NULL", "0.1000", "1.5000", "-12.0000")

	// An integer no double holds.
	db, err = stageAs(t, cells("long 9007199254740993"), ssas.Reading{As: ssas.AsDecimal, Precision: 19, Scale: 0})
	expectStaged(t, db, err, "DECIMAL(19,0)", "9007199254740993")

	// Every width DuckDB holds a decimal in, at its limits.
	for _, c := range []struct {
		precision, scale int
		printed, want    string
	}{
		{4, 2, "-99.99", "-99.99"},
		{9, 0, "999999999", "999999999"},
		{18, 6, "999999999999.999999", "999999999999.999999"},
		{38, 10, "-9999999999999999999999999999.9999999999", "-9999999999999999999999999999.9999999999"},
		{38, 0, "170141183460469231731687303715884105727", "ERR"},
		{38, 0, "99999999999999999999999999999999999999", "99999999999999999999999999999999999999"},
	} {
		db, err := stageAs(t, cells("decimal "+c.printed), ssas.Reading{As: ssas.AsDecimal, Precision: c.precision, Scale: c.scale})
		if c.want == "ERR" {
			expectRefused(t, db, err, "1", "more than 38 digits", c.printed)
			continue
		}
		expectStaged(t, db, err, fmt.Sprintf("DECIMAL(%d,%d)", c.precision, c.scale), c.want)
	}
}

// Under a decimal override a cell that does not fit fails the read: one
// that is no decimal or integer, a double included, since it would pass
// through a double; and one with more decimal places or digits than the
// override holds, which is not rounded.
func TestADecimalOverrideRefusesACellThatDoesNotFit(t *testing.T) {
	as := ssas.Reading{As: ssas.AsDecimal, Precision: 10, Scale: 2}
	refused := map[string][2]string{"double 1.25": {"a double", "1.25"}}
	for cell, c := range notNumbers {
		refused[cell] = c
	}
	for cell, c := range refused {
		db, err := stageAs(t, cells("decimal 1.5", cell), as)
		expectRefused(t, db, err, "2", c[0]+" cell", c[1])
	}
	for printed, says := range map[string]string{
		"decimal 1.234":       "more than 2 decimal places",
		"decimal 123456789.5": "more than 8 digits before the point",
		"long 123456789":      "more than 8 digits before the point",
	} {
		db, err := stageAs(t, cells("decimal 1.5", printed), as)
		_, value, _ := strings.Cut(printed, " ")
		expectRefused(t, db, err, "2", says, value)
		if !strings.Contains(err.Error(), "decimal(10,2)") {
			t.Errorf("the error does not name the type read: %v", err)
		}
	}
}

// Under an nvarchar(n) override each cell is kept as the server printed
// it, whatever its type.
func TestATextOverrideKeepsEachCellOfAnUndeclaredColumnAsPrinted(t *testing.T) {
	db, err := stageAs(t, cells("double 1.E-1", "decimal 0700.50", "short 007", "string Sprocket &amp; Co", "",
		"dateTime 2024-01-02T00:00:00", "boolean true", "unsignedLong 18446744073709551615"), ssas.Reading{As: ssas.AsText})
	expectStaged(t, db, err, "VARCHAR",
		"1.E-1", "0700.50", "007", "Sprocket & Co", "NULL", "2024-01-02T00:00:00", "true", "18446744073709551615")
}

// Under a datetime2 override only date cells are accepted.
func TestADateOverrideReadsOnlyDateCellsOfAnUndeclaredColumn(t *testing.T) {
	as := ssas.Reading{As: ssas.AsTime}
	db, err := stageAs(t, cells("dateTime 2024-02-29T13:14:15.123", "", "dateTime 1899-12-31T00:00:00"), as)
	expectStaged(t, db, err, "TIMESTAMP", "2024-02-29 13:14:15.123", "NULL", "1899-12-31 00:00:00")

	for cell, c := range map[string][2]string{
		"double 45000.5":    {"a double", "45000"},
		"long 20240102":     {"an integer", "20240102"},
		"decimal 1.5":       {"a decimal", "1.5"},
		"string 2024-01-02": {"a string", "2024"},
		"boolean false":     {"a boolean", "false"},
		"unsignedLong 1234": {"a cell of a type scoot does not read", "1234"},
	} {
		db, err := stageAs(t, cells("dateTime 2024-02-29T13:14:15", cell), as)
		expectRefused(t, db, err, "2", c[0], c[1])
	}
}

// The recorded mixed-type measure column of Adventure Works, whose four
// cells are a string, a double, a short and a date, under no override and
// under each family of override: only text takes every cell, and every
// other reading fails at the first cell it does not take.
func TestAMixedTypeMeasureColumnUnderEachReading(t *testing.T) {
	recorded, err := os.ReadFile("../xmla/testdata/md-mdx-mixed.xml")
	if err != nil {
		t.Fatal(err)
	}
	const mixed = "[Measures].[mixed]"
	for name, c := range map[string]struct {
		as            ssas.Reading
		row, cellType string
	}{
		"no override": {ssas.Reading{}, "1", "a string cell"},
		"decimal":     {ssas.Reading{As: ssas.AsDecimal, Precision: 19, Scale: 4}, "1", "a string cell"},
		"datetime2":   {ssas.Reading{As: ssas.AsTime}, "1", "a string cell"},
		"nvarchar":    {as: ssas.Reading{As: ssas.AsText}},
	} {
		t.Run(name, func(t *testing.T) {
			db := duckDB(t)
			st := query(t, serve(t, string(recorded)))
			n, err := st.Stage(context.Background(), db, "extract", ssas.Staging{Names: serverNames(st), Readings: []ssas.Reading{{}, c.as}})
			if c.row == "" {
				if err != nil || n != 4 {
					t.Fatalf("Stage read %d rows: %v", n, err)
				}
				want := [][]string{{"Accessories", "text"}, {"Bikes", "1.5"}, {"Clothing", "7"}, {"Components", "2024-01-02T00:00:00"}}
				if got := printed(t, db); !reflect.DeepEqual(got, want) {
					t.Errorf("got %v\nwant %v", got, want)
				}
				return
			}
			if err == nil {
				t.Fatalf("Stage read the column: %v", printed(t, db))
			}
			for _, says := range []string{"column " + mixed, "row " + c.row, c.cellType} {
				if !strings.Contains(err.Error(), says) {
					t.Errorf("the error does not say %q: %v", says, err)
				}
			}
		})
	}
}
