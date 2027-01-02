package ssas_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// What the SSAS source stages under the owner's rulings on three values (the
// SSAS reader spec, #581, section 6, and ADR 0030): a 4-byte real as the real
// itself, widened to a double; a NaN as DuckDB's NaN; negative zero as 0.
// DuckDB prints a double in the fewest digits that name it, and -0.0 with
// its sign, so the printed text tells each of them from what was staged
// before.

var ruled = []struct{ name, single, ratio, wantSingle, wantRatio string }{
	// The same nine digits in a column of reals and in one of doubles.
	{"a tenth", "1.00000001E-1", "1.00000001E-1", "0.10000000149011612", "0.100000001"},
	{"a whole number", "1.5E2", "1.5E2", "150.0", "150.0"},
	{"a real's largest", "3.40282347E38", "3.40282347E38", "3.4028234663852886e+38", "3.40282347e+38"},
	{"a real's most negative", "-3.40282347E38", "-3.40282347E38", "-3.4028234663852886e+38", "-3.40282347e+38"},
	{"a real's smallest normal", "1.17549435E-38", "1.17549435E-38", "1.1754943508222875e-38", "1.17549435e-38"},
	{"a real's smallest above zero", "1.40129846E-45", "1.40129846E-45", "1.401298464324817e-45", "1.40129846e-45"},
	{"NaN", "NaN", "NaN", "nan", "nan"},
	{"negative zero", "-0", "-0", "0.0", "0.0"},
	{"negative zero with an exponent", "-0.E0", "-0.E0", "0.0", "0.0"},
	{"a blank", "", "", "NULL", "NULL"},
}

func TestARealANaNAndNegativeZeroAreStagedAsRuled(t *testing.T) {
	fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "t[single]", Type: "xsd:float"}, {Name: "t[ratio]", Type: "xsd:double"}}
	var rows []string
	want := [][]string{}
	for i, c := range ruled {
		rows = append(rows, row(fields, strconv.Itoa(i+1), c.single, c.ratio))
		want = append(want, []string{c.name, c.wantSingle, c.wantRatio})
	}
	db, _, err := stage(t, xmlatest.Rowset(fields, rows...))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}

	if got := table(t, db, "SELECT column_type FROM (DESCRIBE extract) ORDER BY column_name"); !reflect.DeepEqual(got, [][]string{{"BIGINT"}, {"DOUBLE"}, {"DOUBLE"}}) {
		t.Errorf("the extract's column types are %v, want a BIGINT and two DOUBLEs", got)
	}
	got := table(t, db, `SELECT "t[single]"::VARCHAR, "t[ratio]"::VARCHAR FROM extract ORDER BY "t[id]"`)
	if len(got) != len(want) {
		t.Fatalf("staged %d rows, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i][0] != w[1] || got[i][1] != w[2] {
			t.Errorf("%s: staged %v, want a real of %s and a double of %s", w[0], got[i], w[1], w[2])
		}
	}
}

// A cell of a measure column, which declares no type, is ruled by its own
// type: read as a double, a real cell is the real and a negative zero is 0,
// in a decimal cell as in one of the two floating types; read as text, each
// stays as the server printed it.
func TestTheRulingsHoldForAMeasureCell(t *testing.T) {
	document := cells("float 1.00000001E-1", "double 1.00000001E-1", "float -0", "double -0", "float NaN", "double NaN",
		"decimal -0", "decimal -0.0000", "decimal -0.5")

	db, err := stageAs(t, document, ssas.Reading{})
	expectStaged(t, db, err, "DOUBLE", "0.10000000149011612", "0.100000001", "0.0", "0.0", "nan", "nan", "0.0", "0.0", "-0.5")

	db, err = stageAs(t, document, ssas.Reading{As: ssas.AsText})
	expectStaged(t, db, err, "VARCHAR", "1.00000001E-1", "1.00000001E-1", "-0", "-0", "NaN", "NaN", "-0", "-0.0000", "-0.5")
}

// A real cell past the range of a 4-byte real is refused however the measure
// is read, as text too: the cell is read by its own type first. One too small
// for a real is 0, and keeps its printed text.
func TestAMeasureCellPastARealsRangeIsRefusedUnderEveryReading(t *testing.T) {
	for _, as := range []ssas.Reading{{}, {As: ssas.AsText}} {
		t.Run(as.String(), func(t *testing.T) {
			db, err := stageAs(t, cells("float 1.5", "float 1.E39"), as)
			if err == nil {
				t.Fatalf("Stage read the cell: %v", table(t, db, "SELECT * FROM extract"))
			}
			for _, says := range []string{"row 2", `column "` + measure + `"`, "the value is not a 4-byte real"} {
				if !strings.Contains(err.Error(), says) {
					t.Errorf("the error does not say %q: %v", says, err)
				}
			}
			if strings.Contains(err.Error(), "1.E39") {
				t.Errorf("the error holds the value: %v", err)
			}
		})
	}

	db, err := stageAs(t, cells("float 1.E-46"), ssas.Reading{})
	expectStaged(t, db, err, "DOUBLE", "0.0")
	db, err = stageAs(t, cells("float 1.E-46"), ssas.Reading{As: ssas.AsText})
	expectStaged(t, db, err, "VARCHAR", "1.E-46")
}
