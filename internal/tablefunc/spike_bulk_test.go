package tablefunc_test

// SPIKE (#433): the bulk write lands what the driver's write lands, for
// every kind and for any select list.

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"runtime"
	"strings"
	"testing"
	"time"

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
	held := settled()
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
		for _, write := range []string{"bulk", "direct"} {
			got := landedBy(t, write, selected)
			if len(got) != len(want) {
				t.Errorf("%q: the %s write landed %d rows, the driver's %d", selected, write, len(got), len(want))
				continue
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%q, row %d: the %s write landed %s, the driver's %s", selected, i, write, got[i], want[i])
					break
				}
			}
		}
	}
	if live := settled() - held; live != 0 {
		t.Errorf("%d chunks are still held", live)
	}
}

// settled is how many chunks the batches still hold once Go's collector has
// let go of the batches nothing holds.
func settled() int64 {
	for range 20 {
		if tablefunc.LiveChunks() == 0 {
			break
		}
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	return tablefunc.LiveChunks()
}

func TestNeitherWriteTakesTextThatIsNotUTF8(t *testing.T) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, write := range []string{"bulk", "direct"} {
		was := tablefunc.SetWrite(write)
		for _, value := range []string{"short \xff", "a value of more than twelve bytes \xc3"} {
			_, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "landed"}, []tablefunc.Column{{Name: "t", Kind: tablefunc.Text}},
				&generated{rows: 5, columns: 1, set: func(b *tablefunc.Batch, col, _ int) { b.Text(col, value) }})
			if err == nil || !strings.Contains(err.Error(), "UTF-8") {
				t.Errorf("%s, %q: error = %v, want one about UTF-8", write, value, err)
			}
			var tables int
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.tables").Scan(&tables); err != nil || tables != 0 {
				t.Errorf("%s, %q: %d tables are left, %v", write, value, tables, err)
			}
		}
		tablefunc.SetWrite(was)
	}
}

// failing reads rows well and then fails, or never ends.
type failing struct {
	generated
	after int
	err   error
}

func (f *failing) Read(b *tablefunc.Batch) (bool, error) {
	if f.err != nil && f.at >= f.after {
		return false, f.err
	}
	return f.generated.Read(b)
}

// A read that fails, one that is cancelled with batches waiting, and one
// whose statement stops asking for rows all let go of every chunk.
func TestEveryChunkIsLetGoOfHoweverTheReadEnds(t *testing.T) {
	defer tablefunc.SetWrite(tablefunc.SetWrite("direct"))
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	gone := errors.New("the source went away")
	// The package's own tests of an attempt's queue never run a statement,
	// so what they leave held is not a read's: it is counted out.
	held := settled()

	_, err = tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "failed"}, everyKind,
		&failing{generated: generated{rows: 1 << 30, columns: 1, set: setEveryKind}, after: 50_000, err: gone})
	if !errors.Is(err, gone) {
		t.Errorf("a failed read: error = %v, want the reader's", err)
	}
	if live := settled() - held; live != 0 {
		t.Errorf("a failed read: %d chunks are still held", live)
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	_, err = tablefunc.Run(ctx, db, tablefunc.Statement{Table: "cancelled"}, everyKind,
		&generated{rows: 1 << 40, columns: 1, set: setEveryKind})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled read: error = %v, want the cancel", err)
	}
	if live := settled() - held; live != 0 {
		t.Errorf("a cancelled read: %d chunks are still held", live)
	}

	_, err = tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: "short", Select: "* FROM (SELECT 1) one, LATERAL (SELECT i LIMIT 0) none --"}, everyKind,
		&generated{rows: 100, columns: 1, set: setEveryKind})
	_ = err
	if live := settled() - held; live != 0 {
		t.Errorf("a read with an odd statement: %d chunks are still held", live)
	}

	var tables int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM information_schema.tables").Scan(&tables); err != nil || tables != 0 {
		t.Errorf("%d tables are left, %v", tables, err)
	}
}
