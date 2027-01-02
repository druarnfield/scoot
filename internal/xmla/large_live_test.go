package xmla_test

// A large result beside the differential test (the SSAS reader spec, #581,
// Testing Decisions, "From Linux"; ticket #596): the coverage's statements
// are a row or a few, but for one column of 299,998 rows, and production
// reads millions. Its name begins TestLive, so it runs where the live suite
// runs, and scripts/ssas-runner/differential-linux.sh runs it from Linux by
// its name.

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
)

// largeRows is how many rows the large result has.
const largeRows = 1_000_000

// largeStatement makes its rows on the server, so it reads no database's
// data and is the same in both server modes: an integer, a string, a double,
// a currency, a date and time, and an integer that is blank in every tenth
// row, in the order of the first.
const largeStatement = `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 1000000),
  "n", [Value],
  "s", "row " & [Value],
  "d", [Value] / 7,
  "c", CURRENCY([Value]) / 4,
  "t", DATE(2020, 1, 1) + [Value] / 1440,
  "z", IF(MOD([Value], 10) = 0, BLANK(), [Value]))
ORDER BY [n]`

// A result of a million rows and six columns is the same read as text and as
// binary XML: the two are read in step, on a connection each, and every cell
// is compared by type and value as the differential test compares one. The
// first column is also held to the row's number, so that two reads that lost
// the same rows do not pass.
func TestLiveALargeResultIsTheSameReadAsTextAndAsBinaryXML(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		ask := func(as xmla.Encoding) *xmla.Rows {
			t.Helper()
			rows, err := openConfig(t, at.cfg).QueryAs(ctx, largeStatement, as)
			if err != nil {
				t.Fatalf("asked as %v: %v", as, err)
			}
			return rows
		}
		text, binary := ask(xmla.Text), ask(xmla.Binary)
		if text.Binary() || !binary.Binary() {
			t.Fatalf("the reply to the text ask is binary XML: %v; the reply to the binary ask is: %v", text.Binary(), binary.Binary())
		}
		columns := text.Columns()
		if got := binary.Columns(); len(got) != len(columns) || len(columns) != 6 {
			t.Fatalf("the text read has the columns %+v and the binary read %+v, want six", columns, got)
		}
		for i, c := range columns {
			if b := binary.Columns()[i]; b != c {
				t.Errorf("column %d: the text read has %+v and the binary read %+v", i+1, c, b)
			}
		}

		rows, cells, differ := 0, 0, 0
		for text.Next() && binary.Next() {
			rows++
			a, b := text.Row(), binary.Row()
			if a[0].Kind != xmla.Int || a[0].Int != int64(rows) {
				t.Fatalf("row %d: the text read's first cell is %s, want the row's number", rows, showCell(a[0]))
			}
			for i := range columns {
				cells++
				if !sameCell(a[i], b[i]) {
					if differ++; differ <= mostDifferences {
						t.Errorf("row %d, column %q: the text read handed on %s and the binary read %s", rows, columns[i].Name, showCell(a[i]), showCell(b[i]))
					}
				}
			}
		}
		if err := text.Err(); err != nil {
			t.Errorf("the text read failed after %d rows: %v", rows, err)
		}
		if err := binary.Err(); err != nil {
			t.Errorf("the binary read failed after %d rows: %v", rows, err)
		}
		// Whichever stopped the loop, neither has a row left.
		if text.Next() || binary.Next() {
			t.Errorf("one read ended after %d rows and the other has more", rows)
		}
		if rows != largeRows {
			t.Errorf("read %d rows, want %d", rows, largeRows)
		}
		t.Logf("%d rows, %d cells compared, %d of them different", rows, cells, differ)
	})
}
