package ssas_test

import (
	"reflect"
	"strconv"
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
	for i, w := range want {
		if i >= len(got) || got[i][0] != w[1] || got[i][1] != w[2] {
			t.Errorf("%s: staged %v, want a real of %s and a double of %s", w[0], got[i], w[1], w[2])
		}
	}
	if len(got) != len(want) {
		t.Errorf("staged %d rows, want %d", len(got), len(want))
	}
}

// A cell of a measure column, which declares no type, is ruled by its own
// type: read as a double, a real cell is the real and a negative zero is 0;
// read as text, each stays as the server printed it.
func TestTheRulingsHoldForAMeasureCell(t *testing.T) {
	document := cells("float 1.00000001E-1", "double 1.00000001E-1", "float -0", "double -0", "float NaN", "double NaN")

	db, err := stageAs(t, document, ssas.Reading{})
	expectStaged(t, db, err, "DOUBLE", "0.10000000149011612", "0.100000001", "0.0", "0.0", "nan", "nan")

	db, err = stageAs(t, document, ssas.Reading{As: ssas.AsText})
	expectStaged(t, db, err, "VARCHAR", "1.00000001E-1", "1.00000001E-1", "-0", "-0", "NaN", "NaN")
}
