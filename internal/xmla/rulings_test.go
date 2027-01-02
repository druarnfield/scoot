package xmla_test

// The owner's rulings on three values (the SSAS reader spec, #581, section 6,
// and ADR 0030), in both readers through the one helper (both_test.go): a
// 4-byte real is handed on as the real itself, widened to a double; a NaN is
// a plain NaN; negative zero is 0.

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// plainNaN is the bits of the one NaN handed on, whatever the server sent.
const plainNaN = 0x7FF8000000000001

// The expected doubles are written out as literals: each is the 4-byte real
// nearest the printed text, in the 17 digits that name one double.
var rulingCases = []struct {
	name    string
	xsdType string
	printed string
	want    float64
}{
	// A 4-byte real, which SSAS prints in nine digits.
	{"a real, a tenth", "xsd:float", "1.00000001E-1", 0.10000000149011612},
	{"a real, a whole number", "xsd:float", "1.5E2", 150},
	{"a real, the largest", "xsd:float", "3.40282347E38", 3.4028234663852886e+38},
	{"a real, the most negative", "xsd:float", "-3.40282347E38", -3.4028234663852886e+38},
	{"a real, the smallest normal", "xsd:float", "1.17549435E-38", 1.1754943508222875e-38},
	{"a real, the smallest above zero", "xsd:float", "1.40129846E-45", 1.401298464324817e-45},
	{"a real, the nearest below zero", "xsd:float", "-1.40129846E-45", -1.401298464324817e-45},
	{"a real, infinity", "xsd:float", "INF", math.Inf(1)},
	{"a real, negative infinity", "xsd:float", "-INF", math.Inf(-1)},
	// A double of the same text is the double the text names.
	{"a double, a tenth in nine digits", "xsd:double", "1.00000001E-1", 0.100000001},
	{"a double, a real's largest in nine digits", "xsd:double", "3.40282347E38", 3.40282347e+38},

	{"a real, NaN", "xsd:float", "NaN", math.Float64frombits(plainNaN)},
	{"a double, NaN", "xsd:double", "NaN", math.Float64frombits(plainNaN)},

	{"a real, negative zero", "xsd:float", "-0", 0},
	{"a real, negative zero with an exponent", "xsd:float", "-0.E0", 0},
	{"a real, a number too small for a real", "xsd:float", "1.E-46", 0},
	{"a real, a negative too small for a real", "xsd:float", "-1.E-46", 0},
	{"a double, negative zero", "xsd:double", "-0", 0},
	{"a double, negative zero with an exponent", "xsd:double", "-0.E0", 0},
	{"a double, negative zero with a fraction", "xsd:double", "-0.0", 0},
	{"a double, a negative too small for a double", "xsd:double", "-1.E-400", 0},
	{"a double, zero", "xsd:double", "0", 0},
}

// noServerPrints are the printed forms of the cases that the text reader
// alone is held to: in binary XML the value is its bits, so the fake would
// do the reading of the text that the case is about. A negative zero's own
// bits are sent for "-0", and that case runs in both.
var noServerPrints = map[string]bool{"-0.E0": true, "-0.0": true, "1.E-46": true, "-1.E-46": true, "-1.E-400": true}

// wantBits fails unless the value is a Float of exactly the bits of want: a
// comparison of doubles takes -0 for 0 and no NaN for any other.
func wantBits(t *testing.T, got xmla.Value, want float64) {
	t.Helper()
	if got.Kind != xmla.Float {
		t.Fatalf("the value is of kind %v, want a float", got.Kind)
	}
	if g, w := math.Float64bits(got.Float), math.Float64bits(want); g != w {
		t.Errorf("got %v (bits %016X), want %v (bits %016X)", got.Float, g, want, w)
	}
}

func TestTheRulingsOnARealANaNAndNegativeZeroInADeclaredColumn(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for _, tc := range rulingCases {
			t.Run(tc.name, func(t *testing.T) {
				if noServerPrints[tc.printed] {
					as.textOnly(t, roundedByTheFake)
				}
				fields := []xmlatest.Field{{Name: "t[v]", Type: tc.xsdType}}
				all := readAll(t, as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, tc.printed))))
				if len(all) != 1 {
					t.Fatalf("read %d rows, want 1", len(all))
				}
				wantBits(t, all[0][0], tc.want)
			})
		}
	})
}

// A column that declares no type, an MDX measure, is read cell by cell, and
// the rulings hold for each cell by its own type. The printed text is kept
// as the server wrote it.
func TestTheRulingsHoldForACellOfAnUndeclaredColumn(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for _, tc := range rulingCases {
			t.Run(tc.name, func(t *testing.T) {
				if noServerPrints[tc.printed] {
					as.textOnly(t, roundedByTheFake)
				}
				fields := []xmlatest.Field{{Name: "[Measures].[m]"}}
				name := xmlatest.ElementName(fields[0].Name)
				all := readAll(t, as.mustQuery(t, xmlatest.Rowset(fields,
					"<"+name+` xsi:type="`+tc.xsdType+`">`+tc.printed+"</"+name+">")))
				if len(all) != 1 {
					t.Fatalf("read %d rows, want 1", len(all))
				}
				wantBits(t, all[0][0], tc.want)
				// Binary XML does not carry the printed text.
				if got, want := all[0][0].Text, as.printed(xmla.Value{}, tc.printed).Text; got != want {
					t.Errorf("the printed text is %q, want %q", got, want)
				}
			})
		}
	})
}

// A number no 4-byte real holds is not read as one: the first real past the
// largest is refused, where the same text in a column of doubles is a
// double. The error names the column and the row, never the value.
func TestANumberPastARealsRangeIsAnErrorInAColumnOfReals(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		// A 4-byte real of binary XML is one by its bytes.
		as.textOnly(t, neverPrinted)
		for _, printed := range []string{"3.4028236E38", "-3.4028236E38", "1.E39"} {
			t.Run(printed, func(t *testing.T) {
				fields := []xmlatest.Field{{Name: "t[single]", Type: "xsd:float"}, {Name: "t[ratio]", Type: "xsd:double"}}
				rows := as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, "-", printed)))
				if all := readAll(t, rows); len(all) != 1 || all[0][1].Kind != xmla.Float {
					t.Fatalf("a column of doubles read %+v, want the one double", all)
				}

				rows = as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, printed, "-")))
				for rows.Next() {
					t.Errorf("a row was read: %+v", rows.Row())
				}
				var xe *xmla.Error
				if err := rows.Err(); !errors.As(err, &xe) || xe.Kind != xmla.Response || xe.Column != "t[single]" || xe.Row != 1 {
					t.Fatalf("Rows.Err: %v, want a response error naming t[single] and row 1", err)
				}
				if msg := rows.Err().Error(); !strings.Contains(msg, "the value is not a 4-byte real") || strings.Contains(msg, printed) {
					t.Errorf("the error is %q: it says what the value is not, and never holds it", msg)
				}
			})
		}
	})
}
