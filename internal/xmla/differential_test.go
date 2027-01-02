package xmla_test

// The differential test (the SSAS reader spec, #581, Testing Decisions, "The
// differential test is the gate"): every statement of the type coverage
// (differential_statements_test.go) is read from real SSAS as text and as
// binary XML, and each cell the two readers hand on is compared by type and
// value, after the rulings of the spec's section 6. Its name begins TestLive,
// so it runs where the live suite runs (.github/workflows/ssas.yml), in both
// server modes.
//
// The comparison here is this test's own: it leans on no other test's helper.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// reading is one statement read to its end in one response encoding.
type reading struct {
	columns []xmla.Column
	rows    [][]xmla.Value
	err     error
	// binary says the reply came as binary XML, whatever was asked for.
	binary bool
}

// readStatement reads a statement on a connection of its own: a failed read
// breaks its connection.
func readStatement(cfg xmla.Config, statement string, as xmla.Encoding) (out reading) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	conn, err := xmla.Open(ctx, cfg)
	if err != nil {
		out.err = fmt.Errorf("the connection was not opened: %w", err)
		return out
	}
	defer func() { _ = conn.Close() }()
	rows, err := conn.QueryAs(ctx, statement, as)
	if err != nil {
		out.err = err
		return out
	}
	out.columns, out.binary = rows.Columns(), rows.Binary()
	for rows.Next() {
		out.rows = append(out.rows, append([]xmla.Value(nil), rows.Row()...))
	}
	out.err = rows.Err()
	return out
}

// sameCell reports whether two cells are the same by type and value: a
// double by its bits, so that -0 is not 0, but any NaN the same as any
// other; a decimal and a string by the text handed on. The printed text of
// an undeclared cell (Value.Text) is not a value handed on, and a binary
// reply does not carry it (the spec's section 7).
func sameCell(a, b xmla.Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case xmla.Int:
		return a.Int == b.Int
	case xmla.Float:
		return math.Float64bits(a.Float) == math.Float64bits(b.Float) || a.Float != a.Float && b.Float != b.Float
	case xmla.Time:
		return a.Time.Equal(b.Time)
	case xmla.Bool:
		return a.Bool == b.Bool
	case xmla.Null:
		return true
	}
	return a.Str == b.Str
}

// showCell is a cell as a difference names it: its type and its value, a
// double with its bits and a string quoted and clipped.
func showCell(v xmla.Value) string {
	switch v.Kind {
	case xmla.Null:
		return "null"
	case xmla.Int:
		return fmt.Sprintf("int %d", v.Int)
	case xmla.Float:
		return fmt.Sprintf("float %v (bits %016X)", v.Float, math.Float64bits(v.Float))
	case xmla.Time:
		return "time " + v.Time.Format("2006-01-02T15:04:05.000000000")
	case xmla.Bool:
		return fmt.Sprintf("bool %v", v.Bool)
	}
	s := v.Str
	if r := []rune(s); len(r) > 48 {
		s = string(r[:48]) + "…"
	}
	return fmt.Sprintf("%v %+q (%d bytes)", v.Kind, s, len(v.Str))
}

// notOfItsType says what a cell of a column whose figure moves is not, or
// nothing: a null is allowed; in a column declared xsd:float the cell is a
// double that a 4-byte real widens to, and in any other it is of the
// column's kind.
func notOfItsType(c xmla.Column, v xmla.Value) string {
	switch {
	case v.Kind == xmla.Null:
	case c.XSDType == "xsd:float":
		if f := v.Float; v.Kind != xmla.Float || f == f && float64(float32(f)) != f {
			return "a 4-byte real widened"
		}
	case v.Kind != c.Type:
		return "of the column's type, " + c.XSDType
	}
	return ""
}

// mostDifferences is how many differences of one statement are named.
const mostDifferences = 20

// cellDifferences names each thing the binary read handed on that the text read
// did not hand on the same: a column's name or type, the number of rows, a
// cell. Only the rows both handed on are compared cell by cell. The second
// result is the number of cells compared.
func cellDifferences(text, binary reading, moves ...string) (found []string, cells int) {
	moving := map[string]bool{}
	for _, name := range moves {
		moving[name] = true
	}
	differ := func(format string, args ...any) {
		if len(found) < mostDifferences {
			found = append(found, fmt.Sprintf(format, args...))
		} else if len(found) == mostDifferences {
			found = append(found, "and more")
		}
	}
	if len(text.columns) != len(binary.columns) {
		differ("the text read has %d columns and the binary read %d", len(text.columns), len(binary.columns))
		return found, 0
	}
	for i, c := range text.columns {
		if b := binary.columns[i]; b != c {
			differ("column %d: the text read has %+v and the binary read %+v", i+1, c, b)
		}
	}
	if len(text.rows) != len(binary.rows) {
		differ("the text read handed on %d rows and the binary read %d", len(text.rows), len(binary.rows))
	}
	for n := 0; n < len(text.rows) && n < len(binary.rows); n++ {
		for i := range text.columns {
			cells++
			if c := text.columns[i]; moving[c.Name] {
				for _, side := range []struct {
					read string
					cell xmla.Value
				}{{"text", text.rows[n][i]}, {"binary", binary.rows[n][i]}} {
					if what := notOfItsType(c, side.cell); what != "" {
						differ("row %d, column %q: the %s read handed on %s, which is not %s", n+1, c.Name, side.read, showCell(side.cell), what)
					}
				}
				continue
			}
			if a, b := text.rows[n][i], binary.rows[n][i]; !sameCell(a, b) {
				differ("row %d, column %q: the text read handed on %s and the binary read %s", n+1, text.columns[i].Name, showCell(a), showCell(b))
			}
		}
	}
	return found, cells
}

// sameFailure names what differs between the two reads' errors, or nothing:
// each must be the client's Error, of one kind, code, message, column and
// row.
func sameFailure(text, binary error) []string {
	var te, be *xmla.Error
	if !errors.As(text, &te) || !errors.As(binary, &be) {
		return []string{fmt.Sprintf("an error is not the client's own: the text read gave %v and the binary read %v", text, binary)}
	}
	if te.Kind != be.Kind || te.Code != be.Code || te.Message != be.Message || te.Column != be.Column || te.Row != be.Row {
		return []string{fmt.Sprintf("the text read failed as kind %v, code %q, row %d, column %q, %q, and the binary read as kind %v, code %q, row %d, column %q, %q",
			te.Kind, te.Code, te.Row, te.Column, te.Message, be.Kind, be.Code, be.Row, be.Column, be.Message)}
	}
	return nil
}

// diffOutcome is what a statement of the coverage must come to.
type diffOutcome int

const (
	// bothRead: both readers read it, and every cell is the same.
	bothRead diffOutcome = iota
	// bothFail: both reads fail alike, with the server's error or with a
	// cell the client refuses, and the rows handed on before it are the
	// same.
	bothFail
	// failAfterRows is bothFail with at least one row handed on first.
	failAfterRows
	// xmlCannotCarry is the first allowed difference (the spec's section
	// 6): the text read fails, naming the cell, and the binary read gives
	// the string.
	xmlCannotCarry
	// needsStage5: the binary reader refuses a type pair by name until
	// stage 5 (#598) gives it an entry: a typed value in a column declared
	// a string. The statement is skipped, naming #598, once that refusal is
	// seen; a skip whose statement reads is stale, and fails.
	needsStage5
)

// compared is what the comparison of one statement found.
type compared struct {
	// wrong is every finding that fails the test.
	wrong []string
	// skip is set when the statement is skipped, with why.
	skip  string
	cells int
	// said is what each read came to, for the log: the rows and columns, a
	// failure's words, and the cell of a statement of one cell.
	said string
	// met counts the cells compared by the column's declared type, or
	// "undeclared", and the kind handed on.
	met map[string]int
}

// movingColumns names each column of the statement whose figure moves that
// the text read does not have, and says what each read gave for those it
// has, for the log.
func movingColumns(st diffStatement, text, binary reading) (missing []string, said string) {
	for _, name := range st.moves {
		found := text.err != nil
		for i, c := range text.columns {
			if c.Name != name {
				continue
			}
			found = true
			if len(text.rows) > 0 && len(binary.rows) > 0 && len(binary.columns) == len(text.columns) {
				said += fmt.Sprintf("; %s, which may move: %s and %s", name, showCell(text.rows[0][i]), showCell(binary.rows[0][i]))
			}
		}
		if !found {
			missing = append(missing, fmt.Sprintf("the statement names %q as a column whose figure moves, and the text read has no such column: %+v", name, text.columns))
		}
	}
	return missing, said
}

// compareStatement reads the statement both ways and holds the two reads to
// the statement's outcome.
func compareStatement(cfg xmla.Config, st diffStatement) (out compared) {
	wrong := func(format string, args ...any) { out.wrong = append(out.wrong, fmt.Sprintf(format, args...)) }
	text, binary := readStatement(cfg, st.text, xmla.Text), readStatement(cfg, st.text, xmla.Binary)
	if text.binary {
		wrong("the reply to the text ask came as binary XML")
	}
	// A reply that came as text to the binary ask would make this test
	// compare the text reader with itself. A server's refusal before the
	// first row has no rowset to say what it came as.
	if binary.err == nil && !binary.binary {
		wrong("the reply to the binary ask did not come as binary XML")
	}
	count := func() {
		found, cells := cellDifferences(text, binary, st.moves...)
		out.wrong, out.cells = append(out.wrong, found...), cells
		out.met = map[string]int{}
		for n := 0; n < len(text.rows) && n < len(binary.rows) && len(text.columns) == len(binary.columns); n++ {
			for i, c := range text.columns {
				declared := c.XSDType
				if declared == "" {
					declared = "undeclared"
				}
				out.met[declared+" as "+binary.rows[n][i].Kind.String()]++
			}
		}
	}
	describe := func(r reading) string {
		if r.err != nil {
			return fmt.Sprintf("failed after %d rows: %v", len(r.rows), r.err)
		}
		return fmt.Sprintf("read %d rows of %d columns", len(r.rows), len(r.columns))
	}
	out.said = "the text read " + describe(text) + "; the binary read " + describe(binary)
	if len(text.rows) == 1 && len(text.columns) == 1 && len(binary.rows) == 1 && len(binary.columns) == 1 {
		out.said += "; the cell: " + showCell(text.rows[0][0]) + " and " + showCell(binary.rows[0][0])
	}
	missing, moved := movingColumns(st, text, binary)
	out.wrong, out.said = append(out.wrong, missing...), out.said+moved
	unexpected := func(want string) {
		wrong("want %s; the text read %s; the binary read %s", want, describe(text), describe(binary))
	}

	switch st.outcome {
	case bothRead:
		if text.err != nil || binary.err != nil {
			unexpected("both read")
			return out
		}
		count()
	case bothFail, failAfterRows:
		if text.err == nil || binary.err == nil {
			unexpected("both reads to fail alike")
			return out
		}
		out.wrong = append(out.wrong, sameFailure(text.err, binary.err)...)
		if st.outcome == failAfterRows && (len(text.rows) == 0 || len(binary.rows) == 0) {
			unexpected("rows before the failure")
		}
		count()
	case xmlCannotCarry:
		if binary.err != nil || text.err == nil {
			unexpected("the text read to fail and the binary read to give the string")
		}
		out.wrong = append(out.wrong, notCarried(st, text, binary)...)
	case needsStage5:
		if text.err != nil {
			unexpected("the text read to read it")
			return out
		}
		wrong, skip := waitsForStage5(st, binary)
		out.wrong, out.skip = append(out.wrong, wrong...), skip
	}
	return out
}

// notCarried holds the two reads to the first allowed difference: the text
// read's error names row 1 and the statement's column as text XML does not
// allow, and the binary read's one row holds the string in that column.
func notCarried(st diffStatement, text, binary reading) (wrong []string) {
	var te *xmla.Error
	if text.err != nil && (!errors.As(text.err, &te) || te.Kind != xmla.Response || te.Row != 1 || te.Column != st.column || !strings.Contains(te.Error(), "XML does not allow")) {
		wrong = append(wrong, fmt.Sprintf("the text read's error does not name row 1, column %q, as text XML does not allow: %v", st.column, text.err))
	}
	if binary.err != nil {
		return wrong
	}
	at := -1
	for i, c := range binary.columns {
		if c.Name == st.column {
			at = i
		}
	}
	if at < 0 || len(binary.rows) != 1 {
		return append(wrong, fmt.Sprintf("the binary read has %d rows and columns %+v, want one row with a column %q", len(binary.rows), binary.columns, st.column))
	}
	if got := binary.rows[0][at]; got.Kind != xmla.String || got.Str != st.carried {
		wrong = append(wrong, fmt.Sprintf("the binary read handed on %s, want the string %+q", showCell(got), st.carried))
	}
	return wrong
}

// waitsForStage5 holds the binary read of a statement skipped for stage 5 to
// the refusal by name of a type pair, and gives the skip's words; a read
// that did not fail, or failed another way, is wrong.
func waitsForStage5(st diffStatement, binary reading) (wrong []string, skip string) {
	var be *xmla.Error
	switch {
	case binary.err == nil:
		return []string{fmt.Sprintf("the statement is skipped for stage 5 (#598) and the binary read read it, %d rows: the skip is stale", len(binary.rows))}, ""
	case !errors.As(binary.err, &be) || be.Kind != xmla.Response || !strings.Contains(be.Error(), "which scoot does not read from binary XML"):
		return []string{fmt.Sprintf("the statement is skipped for stage 5 (#598) and the binary read failed another way: %v", binary.err)}, ""
	}
	return nil, fmt.Sprintf("needs stage 5 (#598), %s: %v", st.why, binary.err)
}

// Every statement of the type coverage is read as text and as binary XML
// from real SSAS, and the two readers hand on the same columns, rows and
// cells, by type and value, but for the two differences the spec allows. A
// statement that needs stage 5 is skipped by its name, naming #598.
func TestLiveTheTwoReadersHandOnTheSameValues(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		statements, skipped, cells := 0, 0, 0
		met := map[string]int{}
		for _, st := range differentialStatements(at.mode, at.cube) {
			statements++
			t.Run(st.name, func(t *testing.T) {
				got := compareStatement(at.cfg, st)
				cells += got.cells
				for k, n := range got.met {
					met[k] += n
				}
				t.Log(got.said)
				for _, w := range got.wrong {
					t.Error(w)
				}
				if len(got.wrong) > 0 {
					t.Logf("the statement:\n%s", st.text)
				}
				if got.skip != "" {
					skipped++
					t.Skip(got.skip)
				}
			})
		}
		var kinds []string
		for k, n := range met {
			kinds = append(kinds, fmt.Sprintf("%s: %d", k, n))
		}
		sort.Strings(kinds)
		t.Logf("%d statements, %d of them skipped for stage 5 (#598); %d cells compared; by declared type and the kind handed on:\n  %s",
			statements, skipped, cells, strings.Join(kinds, "\n  "))
		// A verdict with no case is not a pass.
		if cells == 0 {
			t.Error("no cell was compared")
		}
		for _, want := range coverageMet(at.mode) {
			if met[want] == 0 {
				t.Errorf("the coverage met no cell of %s", want)
			}
		}
	})
}

// coverageMet is what a run of the whole coverage must have compared, by the
// column's declared type and the kind handed on: each type in a column that
// declares it, and each kind of cell in a column that declares none.
func coverageMet(xmlatest.ServerKind) []string {
	return []string{
		"xsd:long as int", "xsd:double as float", "xsd:decimal as decimal", "xsd:dateTime as time", "xsd:boolean as bool", "xsd:string as string",
		"xsd:long as null", "xsd:double as null", "xsd:string as null",
		// A column that declares itself a 4-byte real.
		"xsd:float as float",
		"undeclared as int", "undeclared as float", "undeclared as decimal", "undeclared as time", "undeclared as bool", "undeclared as string", "undeclared as null",
	}
}
