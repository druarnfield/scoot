package tablefunc_test

// SPIKE (#433): the bulk write lands what the driver's write lands, for
// every kind and for any select list.

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

var everyKind = []tablefunc.Column{
	{Name: "i", Kind: tablefunc.Integer},
	{Name: "f", Kind: tablefunc.Double},
	{Name: "small", Kind: tablefunc.Decimal, Precision: 4, Scale: 1},
	{Name: "mid", Kind: tablefunc.Decimal, Precision: 9, Scale: 2},
	{Name: "big", Kind: tablefunc.Decimal, Precision: 18, Scale: 4},
	{Name: "huge", Kind: tablefunc.Decimal, Precision: 38, Scale: 10},
	{Name: "t", Kind: tablefunc.Text},
	{Name: "b", Kind: tablefunc.Bytes},
	{Name: "flag", Kind: tablefunc.Boolean},
	{Name: "moment", Kind: tablefunc.Timestamp},
}

// setEveryKind sets row n of everyKind: NULLs here and there, negative and
// wide decimals, and text of no bytes, of 12, of 13 and of many.
func setEveryKind(b *tablefunc.Batch, _ int, n int) {
	null := func(col, every int) bool {
		if n%every == col {
			b.Null(col)
			return true
		}
		return false
	}
	if !null(0, 11) {
		b.Int(0, int64(n)*1_000_003-5_000_000)
	}
	if !null(1, 13) {
		b.Double(1, float64(n)/7-100)
	}
	if !null(2, 17) {
		b.Decimal(2, int64(n%19999)-9999)
	}
	if !null(3, 19) {
		b.Decimal(3, int64(n%1_999_999_999)-999_999_999)
	}
	if !null(4, 23) {
		b.Decimal(4, int64(n)*1_000_000_007-999_999_999_999)
	}
	if !null(5, 29) {
		switch n % 3 {
		case 0:
			b.Decimal(5, int64(n)-1500)
		case 1:
			w, _ := new(big.Int).SetString(fmt.Sprintf("1234567890123456789012345678901%06d", n), 10)
			b.WideDecimal(5, w)
		default:
			w, _ := new(big.Int).SetString(fmt.Sprintf("-98765432109876543210%06d", n), 10)
			b.WideDecimal(5, w)
		}
	}
	texts := []string{"", "a", "twelve bytes", "thirteen byte", "naïve café", strings.Repeat("a long value, ", 9)}
	if !null(6, 31) {
		b.Text(6, texts[n%len(texts)]+fmt.Sprint(n%7))
	}
	if !null(7, 37) {
		b.Bytes(7, []byte(texts[(n+2)%len(texts)]+"\x00\xff"))
	}
	if !null(8, 41) {
		b.Bool(8, n%3 == 0)
	}
	if !null(9, 43) {
		b.Timestamp(9, int64(n)*86_400_000_123-1_000_000_000_000_000)
	}
}

// landedBy lands 10,000 rows of everyKind with one write and one select
// list, and returns the rows as text, in the order of the text.
func landedBy(t *testing.T, write, selected string) []string {
	t.Helper()
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	defer tablefunc.SetWrite(tablefunc.SetWrite(write))
	if _, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "landed", Select: selected}, everyKind,
		&generated{rows: 10_000, columns: 1, set: setEveryKind}); err != nil {
		t.Fatalf("%q by write %q: %v", selected, write, err)
	}
	rows, err := db.QueryContext(ctx, "SELECT CAST(l AS VARCHAR) FROM landed l ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		all = append(all, row)
	}
	return all
}

func TestTheBulkWriteLandsWhatTheDriversDoesForAnySelectList(t *testing.T) {
	for _, selected := range []string{
		"*",
		"moment, i, huge",
		"t",
		"huge, huge AS again, t, t AS t2",
		"count(*) AS n",
		"count(b) AS n, max(huge) AS most, min(moment) AS earliest",
		"i, i % 7 AS seven, upper(t) AS shout, CAST(moment AS DATE) AS day, mid * 2 AS twice",
		"flag, b, small, f",
		"big",
	} {
		want := landedBy(t, "", selected)
		got := landedBy(t, "bulk", selected)
		if len(got) != len(want) {
			t.Errorf("%q: the bulk write landed %d rows, the driver's %d", selected, len(got), len(want))
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%q, row %d: the bulk write landed %s, the driver's %s", selected, i, got[i], want[i])
				break
			}
		}
	}
}

func TestTheBulkWriteRefusesTextThatIsNotUTF8(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	defer tablefunc.SetWrite(tablefunc.SetWrite("bulk"))
	for _, value := range []string{"short \xff", "a value of more than twelve bytes \xc3"} {
		_, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "landed"}, []tablefunc.Column{{Name: "t", Kind: tablefunc.Text}},
			&generated{rows: 5, columns: 1, set: func(b *tablefunc.Batch, col, _ int) { b.Text(col, value) }})
		if err == nil || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("%q: error = %v, want one about UTF-8", value, err)
		}
		var tables int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.tables").Scan(&tables); err != nil || tables != 0 {
			t.Errorf("%q: %d tables are left, %v", value, tables, err)
		}
	}
}
