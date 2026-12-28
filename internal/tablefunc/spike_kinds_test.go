package tablefunc_test

// SPIKE (#433): what the hand-off's write costs a value, for each kind of
// column, on generated batches with no source behind them.

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// generated fills batches of several columns of one kind, a batch at a time.
type generated struct {
	rows, columns int
	set           func(b *tablefunc.Batch, col, row int)
	at            int
}

func (g *generated) Read(b *tablefunc.Batch) (bool, error) {
	for !b.Full() && g.at < g.rows {
		for col := range g.columns {
			g.set(b, col, g.at)
		}
		b.Add()
		g.at++
	}
	return g.at < g.rows, nil
}

func (g *generated) Stop() {}

func TestWriteLoopByKind(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_HANDOFF_KIND_ROWS"))
	if rows <= 0 {
		t.Skip("a measurement: set SCOOT_HANDOFF_KIND_ROWS to the rows of each kind's table, 2000000 for the spike's size")
	}
	const columns, rounds = 8, 3
	ctx := context.Background()

	wide := make([]*big.Int, 2048)
	for i := range wide {
		wide[i], _ = new(big.Int).SetString(fmt.Sprintf("12345678901234567890123456%04d", i), 10)
	}
	short, long := make([]string, 2048), make([]string, 2048)
	blobs := make([][]byte, 2048)
	for i := range short {
		short[i] = fmt.Sprintf("ref-%04d", i)
		long[i] = fmt.Sprintf("a longer text value of forty bytes, %04d", i)
		blobs[i] = []byte(long[i])
	}
	kinds := []struct {
		name string
		col  tablefunc.Column
		set  func(b *tablefunc.Batch, col, row int)
	}{
		{"integer", tablefunc.Column{Kind: tablefunc.Integer}, func(b *tablefunc.Batch, col, row int) { b.Int(col, int64(row)) }},
		{"integer, one NULL in four", tablefunc.Column{Kind: tablefunc.Integer}, func(b *tablefunc.Batch, col, row int) {
			if row%4 == 0 {
				b.Null(col)
			} else {
				b.Int(col, int64(row))
			}
		}},
		{"integer, all NULL", tablefunc.Column{Kind: tablefunc.Integer}, func(b *tablefunc.Batch, col, row int) { b.Null(col) }},
		{"double", tablefunc.Column{Kind: tablefunc.Double}, func(b *tablefunc.Batch, col, row int) { b.Double(col, float64(row)/7) }},
		{"boolean", tablefunc.Column{Kind: tablefunc.Boolean}, func(b *tablefunc.Batch, col, row int) { b.Bool(col, row%3 == 0) }},
		{"timestamp", tablefunc.Column{Kind: tablefunc.Timestamp}, func(b *tablefunc.Batch, col, row int) {
			b.Timestamp(col, 1_700_000_000_000_000+int64(row)*1_000_003)
		}},
		{"decimal(9,2)", tablefunc.Column{Kind: tablefunc.Decimal, Precision: 9, Scale: 2}, func(b *tablefunc.Batch, col, row int) { b.Decimal(col, int64(row%100_000_000)) }},
		{"decimal(18,2)", tablefunc.Column{Kind: tablefunc.Decimal, Precision: 18, Scale: 2}, func(b *tablefunc.Batch, col, row int) { b.Decimal(col, int64(row)*1001) }},
		{"decimal(38,10), values of 64 bits", tablefunc.Column{Kind: tablefunc.Decimal, Precision: 38, Scale: 10}, func(b *tablefunc.Batch, col, row int) { b.Decimal(col, int64(row)*1001) }},
		{"decimal(38,10), wide values", tablefunc.Column{Kind: tablefunc.Decimal, Precision: 38, Scale: 10}, func(b *tablefunc.Batch, col, row int) { b.WideDecimal(col, wide[row%2048]) }},
		{"text of 8 bytes", tablefunc.Column{Kind: tablefunc.Text}, func(b *tablefunc.Batch, col, row int) { b.Text(col, short[row%2048]) }},
		{"text of 40 bytes", tablefunc.Column{Kind: tablefunc.Text}, func(b *tablefunc.Batch, col, row int) { b.Text(col, long[row%2048]) }},
		{"bytes of 40", tablefunc.Column{Kind: tablefunc.Bytes}, func(b *tablefunc.Batch, col, row int) { b.Bytes(col, blobs[row%2048]) }},
	}

	report := fmt.Sprintf("## The hand-off's write, by kind\n\nA table of %d rows by %d columns of one kind, landed %d times by each write with `CREATE TABLE … AS SELECT *`. The write is the time inside the function's write alone, which for B is only the pointing of the output at the batch (its values are written by the setters, in the whole statement's time); each figure is the least of the rounds.\n\n"+
		"| kind | today: write | ns a value | whole statement | A: write | ns a value | whole statement | B: write | ns a value | whole statement |\n|---|---|---|---|---|---|---|---|---|---|\n", rows, columns, rounds)
	for _, kind := range kinds {
		cols := make([]tablefunc.Column, columns)
		for i := range cols {
			cols[i] = kind.col
			cols[i].Name = fmt.Sprintf("c%d", i)
		}
		report += "| " + kind.name
		for _, write := range tablefunc.Writes {
			was := tablefunc.SetWrite(write)
			var least, wall time.Duration
			for round := range rounds {
				db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
				before, started := tablefunc.Took(), time.Now()
				n, err := tablefunc.Run(ctx, db, tablefunc.Statement{Table: "landed"}, cols, &generated{rows: rows, columns: columns, set: kind.set})
				took, times := time.Since(started), tablefunc.Took().Since(before)
				_ = db.Close()
				if err != nil || n != int64(rows) {
					t.Fatalf("%s: landed %d rows, %v", kind.name, n, err)
				}
				if round == 0 || times.Write < least {
					least = times.Write
				}
				if round == 0 || took < wall {
					wall = took
				}
			}
			tablefunc.SetWrite(was)
			report += fmt.Sprintf(" | %v | %.1f | %v", least.Round(time.Millisecond), float64(least.Nanoseconds())/float64(rows*columns), wall.Round(time.Millisecond))
		}
		report += " |\n"
	}
	t.Log("\n" + report)
	summarise(t, report)
}

// summarise adds a report to the job's summary on a runner.
func summarise(t *testing.T, report string) {
	t.Helper()
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Errorf("write the job's summary: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(strings.TrimRight(report, "\n") + "\n\n"); err != nil {
		t.Errorf("write the job's summary: %v", err)
	}
}
