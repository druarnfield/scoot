package xmla_test

// The differential test must be able to fail (the SSAS reader spec, #581,
// Testing Decisions): with the rulings of section 6 switched off, by a
// switch only a test reaches, its comparison names the negative zeros and
// the 4-byte reals. Shown here on hand-made reads and on the fake server,
// and against real SSAS over the whole coverage.

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// floatOfBits is a double by its bits.
func floatOfBits(bits uint64) xmla.Value {
	return xmla.Value{Kind: xmla.Float, Float: math.Float64frombits(bits)}
}

func TestTheComparisonOfTwoReadsNamesEachCellThatDiffers(t *testing.T) {
	column := []xmla.Column{{Name: "[v]", Type: xmla.Float, XSDType: "xsd:double"}}
	one := func(cols []xmla.Column, cells ...xmla.Value) reading {
		r := reading{columns: cols}
		for _, c := range cells {
			r.rows = append(r.rows, []xmla.Value{c})
		}
		return r
	}
	negativeZero := floatOfBits(0x8000000000000000)
	for _, tc := range []struct {
		name         string
		text, binary reading
		want         string // a part of the one difference, or empty for none
	}{
		{name: "the same double", text: one(column, floatOfBits(0x3FB999999999999A)), binary: one(column, floatOfBits(0x3FB999999999999A))},
		{name: "a NaN of other bits", text: one(column, floatOfBits(0x7FF8000000000001)), binary: one(column, floatOfBits(0xFFF8000000000000))},
		{name: "negative zero and zero", text: one(column, floatOfBits(0)), binary: one(column, negativeZero),
			want: `row 1, column "[v]": the text read handed on float 0 (bits 0000000000000000) and the binary read float -0 (bits 8000000000000000)`},
		{name: "a real read as a double", text: one(column, floatOfBits(0x3FB999999DE51C94)), binary: one(column, floatOfBits(0x3FB99999A0000000)),
			want: "bits 3FB999999DE51C94) and the binary read float 0.10000000149011612 (bits 3FB99999A0000000)"},
		{name: "a NaN and a number", text: one(column, floatOfBits(0x7FF8000000000001)), binary: one(column, floatOfBits(0)), want: "float NaN"},
		{name: "another type", text: one(column, xmla.Value{Kind: xmla.Int, Int: 1}), binary: one(column, xmla.Value{Kind: xmla.Float, Float: 1}),
			want: "the text read handed on int 1 and the binary read float 1"},
		{name: "a null and a value", text: one(column, xmla.Value{Kind: xmla.Null}), binary: one(column, xmla.Value{Kind: xmla.String}), want: "handed on null"},
		{name: "a decimal spelled otherwise", text: one(column, xmla.Value{Kind: xmla.Decimal, Str: "1.5"}), binary: one(column, xmla.Value{Kind: xmla.Decimal, Str: "1.50"}),
			want: `decimal "1.5" (3 bytes) and the binary read decimal "1.50" (4 bytes)`},
		{name: "another string", text: one(column, xmla.Value{Kind: xmla.String, Str: "a b"}), binary: one(column, xmla.Value{Kind: xmla.String, Str: "a  b"}), want: `string "a  b"`},
		{name: "another instant", text: one(column, at(2024, 1, 1, 0, 0, 0, 3333000)), binary: one(column, at(2024, 1, 1, 0, 0, 0, 3000000)), want: "time 2024-01-01T00:00:00.003000000"},
		{name: "a row more", text: one(column, integer(1)), binary: one(column, integer(1), integer(2)), want: "the text read handed on 1 rows and the binary read 2"},
		{name: "another declared type", text: one(column, integer(1)), binary: one([]xmla.Column{{Name: "[v]", Type: xmla.Float, XSDType: "xsd:float"}}, integer(1)), want: "column 1: the text read has"},
		{name: "a column more", text: one(column), binary: one(append(column[:1:1], column[0])), want: "the text read has 1 columns and the binary read 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, _ := cellDifferences(tc.text, tc.binary)
			switch {
			case tc.want == "" && len(found) > 0:
				t.Errorf("differences were found, want none: %q", found)
			case tc.want != "" && (len(found) != 1 || !strings.Contains(found[0], tc.want)):
				t.Errorf("found %q, want one difference holding %q", found, tc.want)
			}
		})
	}
}

// ruledReads reads one statement in both encodings from the fake, which
// answers a binary ask with the same cells in binary XML: a 4-byte real, a
// NaN and a negative zero.
func ruledReads(t *testing.T) (text, binary reading) {
	t.Helper()
	const statement = `EVALUATE ruled`
	srv := xmlatest.Start(t, xmlatest.Options{Databases: []string{"Sales"}})
	fields := []xmlatest.Field{{Name: "t[real]", Type: "xsd:float"}, {Name: "t[nan]", Type: "xsd:double"}, {Name: "t[zero]", Type: "xsd:double"}}
	srv.Reply(statement, xmlatest.Rowset(fields, cells(fields, "1.00000001E-1", "NaN", "-0")))
	text, binary = readStatement(config(srv), statement, xmla.Text), readStatement(config(srv), statement, xmla.Binary)
	if text.err != nil || binary.err != nil || text.binary || !binary.binary {
		t.Fatalf("the text read: %+v; the binary read: %+v", text, binary)
	}
	return text, binary
}

func TestTheComparisonFindsNothingUnderTheRulingsAndTheRealWithThemSwitchedOff(t *testing.T) {
	text, binary := ruledReads(t)
	if found, cells := cellDifferences(text, binary); len(found) > 0 || cells != 3 {
		t.Errorf("under the rulings %d cells were compared and differences found, want 3 and none: %q", cells, found)
	}

	xmla.SwitchTheRulingsOff(t)
	text, binary = ruledReads(t)
	found, _ := cellDifferences(text, binary)
	if len(found) != 1 || !strings.Contains(found[0], `row 1, column "t[real]": the text read handed on float 0.100000001 (bits 3FB999999DE51C94) and the binary read float 0.10000000149011612 (bits 3FB99999A0000000)`) {
		t.Errorf("with the rulings switched off found %q, want the one difference of the 4-byte real", found)
	}
	// The fake prints a negative zero with its sign, which real SSAS does
	// not, so the two reads agree on it here: each kept the sign.
	for _, r := range []reading{text, binary} {
		if got := math.Float64bits(r.rows[0][2].Float); got != 0x8000000000000000 {
			t.Errorf("with the rulings switched off a negative zero was handed on as bits %016X, want its sign kept (binary reply: %v)", got, r.binary)
		}
	}
	if got := math.Float64bits(binary.rows[0][1].Float); got == plainNaN {
		t.Errorf("with the rulings switched off the binary reader handed on the plain NaN, want the bits the server sent")
	}
}

// The switch is a variable of the package that no file of a build sets: the
// product gains no key or flag for it.
func TestNothingButATestSwitchesTheRulingsOff(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the package's files: %v, %v", files, err)
	}
	read := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for n, line := range strings.Split(string(source), "\n") {
			code, _, _ := strings.Cut(line, "//")
			if !strings.Contains(code, "rulingsOff") {
				continue
			}
			switch strings.TrimSpace(code) {
			case "var rulingsOff bool":
			case "if rulingsOff {":
				read++
			default:
				t.Errorf("%s:%d: %q does more with the switch than declare it or read it", file, n+1, strings.TrimSpace(code))
			}
		}
	}
	if read != 2 {
		t.Errorf("the switch is read in %d places, want 2: where each reader rules on a number", read)
	}
}

// The statements whose cells the rulings change: a negative zero or a
// 4-byte real. Each must differ with the rulings switched off, and no other
// statement may.
var ruledStatements = map[string]bool{
	"dax-alone-d_negzero": true, "mdx-alone-p_negzero": true,
	"mdx-alone-p_csng": true, "mdx-alone-p_real_max": true, "mdx-alone-p_real_min": true, "mdx-alone-p_real_third": true,
	"mdx-mixed-made": true,
}

// With the rulings switched off the differential test fails: over the whole
// coverage, the comparison names a difference in each statement that holds
// a negative zero or a 4-byte real, and in no other.
func TestLiveTheComparisonFailsWithTheRulingsSwitchedOff(t *testing.T) {
	xmla.SwitchTheRulingsOff(t)
	onLive(t, func(t *testing.T, at target) {
		differ := 0
		for _, st := range differentialStatements(at.mode, at.cube) {
			t.Run(st.name, func(t *testing.T) {
				got := compareStatement(at.cfg, st)
				switch {
				case ruledStatements[st.name] && len(got.wrong) == 0:
					t.Errorf("with the rulings switched off the comparison found nothing in %d cells, want a difference", got.cells)
				case len(st.moves) > 0:
					// A 4-byte real that is not zero differs here too, and
					// the server's figure may be either.
				case !ruledStatements[st.name] && len(got.wrong) > 0:
					t.Errorf("with the rulings switched off the comparison found, in a statement the rulings do not reach: %q", got.wrong)
				}
				if len(got.wrong) > 0 {
					differ++
					t.Logf("with the rulings switched off:\n  %s", strings.Join(got.wrong, "\n  "))
				}
			})
		}
		t.Logf("with the rulings switched off %d statements differ", differ)
	})
}

// The coverage names each statement once in each server mode, says why a
// statement waits for stage 5 and which cell XML cannot carry, and holds
// every statement the rulings reach.
func TestTheCoverageNamesEachStatementOnce(t *testing.T) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			seen := map[string]bool{}
			for _, st := range differentialStatements(mode, "Model") {
				if seen[st.name] {
					t.Errorf("%s is there twice", st.name)
				}
				seen[st.name] = true
				if (st.outcome == needsStage5) != (st.why != "") {
					t.Errorf("%s: a statement says why it waits for stage 5 exactly when it does", st.name)
				}
				if (st.outcome == xmlCannotCarry) != (st.column != "" && st.carried != "") {
					t.Errorf("%s: a statement names the cell XML cannot carry exactly when it has one", st.name)
				}
				if !strings.Contains(st.text, "Model") && strings.Contains(st.text, "FROM [") {
					t.Errorf("%s does not read the cube it was given:\n%s", st.name, st.text)
				}
			}
			for name := range ruledStatements {
				if !seen[name] {
					t.Errorf("the coverage has no statement %s, which the rulings reach", name)
				}
			}
		})
	}
}

// A column whose figure the server keeps about use may move between the two
// reads: its cells are held to their type, and a 4-byte real to being one,
// widened, and not to one value.
func TestAColumnWhoseFigureMovesIsHeldToItsTypeAndNotItsValue(t *testing.T) {
	columns := []xmla.Column{{Name: "POPULARITY", Type: xmla.Float, XSDType: "xsd:float"}, {Name: "NAME", Type: xmla.String, XSDType: "xsd:string"}}
	read := func(real xmla.Value, name string) reading {
		return reading{columns: columns, rows: [][]xmla.Value{{real, {Kind: xmla.String, Str: name}}}}
	}
	tenth, third := floatOfBits(0x3FB99999A0000000), floatOfBits(0x3FD5555560000000)
	for _, tc := range []struct {
		name         string
		text, binary reading
		want         string
	}{
		{name: "the figure moved", text: read(tenth, "a"), binary: read(third, "a")},
		{name: "the figure is null in one read", text: read(xmla.Value{Kind: xmla.Null}, "a"), binary: read(third, "a")},
		{name: "the text read as a double", text: read(floatOfBits(0x3FB999999DE51C94), "a"), binary: read(tenth, "a"),
			want: `row 1, column "POPULARITY": the text read handed on float 0.100000001 (bits 3FB999999DE51C94), which is not a 4-byte real widened`},
		{name: "another type", text: read(tenth, "a"), binary: read(integer(1), "a"), want: `the binary read handed on int 1, which is not a 4-byte real widened`},
		{name: "a column beside it differs", text: read(tenth, "a"), binary: read(tenth, "b"), want: `row 1, column "NAME"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, cells := cellDifferences(tc.text, tc.binary, "POPULARITY")
			switch {
			case cells != 2:
				t.Errorf("%d cells were compared, want 2", cells)
			case tc.want == "" && len(found) > 0:
				t.Errorf("differences were found, want none: %q", found)
			case tc.want != "" && (len(found) != 1 || !strings.Contains(found[0], tc.want)):
				t.Errorf("found %q, want one difference holding %q", found, tc.want)
			}
		})
	}
	// Without the column named, the figure that moved is a difference.
	if found, _ := cellDifferences(read(tenth, "a"), read(third, "a")); len(found) != 1 {
		t.Errorf("found %q, want the one difference", found)
	}
}
