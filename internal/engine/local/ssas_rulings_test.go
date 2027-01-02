package local_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// What a pipeline lands from an SSAS source under the owner's rulings on
// three values (the SSAS reader spec, #581, section 6, and ADR 0030).

var singleAndRatio = []xmlatest.Field{
	{Name: "Id", Type: "xsd:long"}, {Name: "Single", Type: "xsd:float"}, {Name: "Ratio", Type: "xsd:double"},
}

// floatBits is a float column's eight bytes as SQL Server prints them, which
// tells a real from the double of its nine digits, and -0 from 0.
func floatBits(column string) string {
	return "CONVERT(varchar(18), CONVERT(binary(8), " + bracketed(column) + "), 1)"
}

// A 4-byte real lands in its float column as the real itself, widened: not
// the double its nine printed digits name, which is what the same text lands
// as in a column of doubles. Negative zero lands as 0 in both.
func TestAPipelineLandsA4ByteRealWidenedAndNegativeZeroAsZero(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve(singleAndRatio,
		[]string{"1", "1.00000001E-1", "1.00000001E-1"},
		[]string{"2", "3.40282347E38", "3.40282347E38"},
		[]string{"3", "-3.40282347E38", "-3.40282347E38"},
		[]string{"4", "1.17549435E-38", "1.17549435E-38"},
		[]string{"5", "1.40129846E-45", "1.40129846E-45"},
		[]string{"6", "-0", "-0"},
		[]string{"7", "-0.E0", "-0.E0"},
		[]string{"8", "1.5E2", "1.5E2"},
	)

	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 8, 8, 0)
	if got, want := targetColumns(t, c.f, "sales"), []string{"Id bigint NULL", "Single float NULL", "Ratio float NULL"}; !slices.Equal(got, want) {
		t.Errorf("the target's columns: got %q, want %q", got, want)
	}
	// Each pair of bits is written out: the real nearest the text, widened,
	// and the double nearest the same text.
	want := []string{
		"1|0x3FB99999A0000000|0x3FB999999DE51C94",
		"2|0x47EFFFFFE0000000|0x47EFFFFFE091FF3D",
		"3|0xC7EFFFFFE0000000|0xC7EFFFFFE091FF3D",
		"4|0x3810000000000000|0x380FFFFFFF9FDBA8",
		"5|0x36A0000000000000|0x369FFFFFFE57D2BC",
		"6|0x0000000000000000|0x0000000000000000",
		"7|0x0000000000000000|0x0000000000000000",
		"8|0x4062C00000000000|0x4062C00000000000",
	}
	if got := c.landed("Id", floatBits("Single"), floatBits("Ratio")); !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}
}

// A NaN in a column of reals is read as a NaN, and it is the check before
// writing that refuses it, as it refuses one in a column of doubles.
func TestANaNInAColumnOfRealsIsLeftToTheCheckStage(t *testing.T) {
	t.Parallel()
	for _, column := range []string{"Single", "Ratio"} {
		t.Run(column, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "strategy: full\n")
			row := map[string][]string{"Single": {"2", "NaN", "1.5"}, "Ratio": {"2", "1.5", "NaN"}}[column]
			c.serve(singleAndRatio, []string{"1", "1.5", "1.5"}, row)

			result, err := c.run(t)
			p := failedPipeline(t, result, err, engine.FailCheckFailed)
			says(t, p.Error.Message, column)
			if p.RowsExtracted == nil || *p.RowsExtracted != 2 {
				t.Errorf("the extract read %v rows, want 2", p.RowsExtracted)
			}
			if exists(t, c.f, "sales") {
				t.Error("the target was created")
			}
		})
	}
}

// A number no 4-byte real holds, in a column of reals, fails the read: the
// error names the source, the column and the row, and never holds the value.
func TestANumberPastARealsRangeFailsTheExtract(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve(singleAndRatio, []string{"1", "1.5", "1.5"}, []string{"2", "3.4028236E38", "3.4028236E38"})

	result, err := c.run(t)
	message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
	says(t, message, "cube", `column "Single"`, "row 2", "the value is not a 4-byte real")
	if strings.Contains(message, "3.4028236E38") {
		t.Errorf("the error holds the value: %s", message)
	}
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}
