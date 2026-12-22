package mssql_test

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The decoders' seam is bytes in, typed columns out (Go drivers spec #209,
// "Testing Decisions"): a test gives a decoder the bytes of a result, by
// hand or from a server through go-mssqldb's raw row sink, lands its batches
// in a DuckDB table through the shared table function with the decoder's own
// stage expressions, and reads the table.

// decodedTable is the name of the table a result lands in.
const decodedTable = "decoded"

// pushed makes a reader, which tablefunc asks for a batch at a time, of rows
// that are pushed at a sink, as go-mssqldb pushes a response: feed runs on a
// goroutine of its own and waits, at the row that fills a batch, for the
// next.
type pushed struct {
	dec   *mssql.Decoder
	batch *tablefunc.Batch

	ready chan struct{} // closed once the columns are known
	next  chan *tablefunc.Batch
	full  chan struct{}
	end   chan error
	stop  chan struct{}
	once  sync.Once
}

var errStopped = errors.New("the DuckDB statement stopped reading")

// take waits for the batch the next rows go to.
func (p *pushed) take() error {
	select {
	case p.batch = <-p.next:
		p.dec.Into(p.batch)
		return nil
	case <-p.stop:
		return errStopped
	}
}

func (p *pushed) Read(b *tablefunc.Batch) (bool, error) {
	select {
	case p.next <- b:
	case err := <-p.end:
		return false, err
	}
	select {
	case <-p.full:
		return true, nil
	case err := <-p.end:
		return false, err
	}
}

func (p *pushed) Stop() { p.once.Do(func() { close(p.stop) }) }

// landed is the DuckDB table a result was decoded into.
type landed struct {
	t   *testing.T
	db  *duck.DB
	dec *mssql.Decoder
}

// landIn decodes the rows feed pushes into a table of a DuckDB, staged by
// the given decoder's own expressions. The columns are the feed's to say, as
// a server says them: before its first row.
func landIn(db *duck.DB, table string, dec *mssql.Decoder, feed func(sink mssqldb.RawRowSink) error) (*mssql.Decoder, error) {
	p := &pushed{dec: dec, ready: make(chan struct{}), next: make(chan *tablefunc.Batch), full: make(chan struct{}),
		end: make(chan error, 1), stop: make(chan struct{})}
	defer p.Stop()
	dec.Ready = func() error {
		close(p.ready)
		return p.take()
	}
	dec.AfterRow = func() error {
		if !p.batch.Full() {
			return nil
		}
		select {
		case p.full <- struct{}{}:
		case <-p.stop:
			return errStopped
		}
		return p.take()
	}
	go func() { p.end <- feed(dec) }()
	select {
	case <-p.ready:
	case err := <-p.end:
		if err == nil {
			err = errors.New("the feed ended with no result")
		}
		return nil, err
	}
	if _, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: table, Select: dec.Select()}, dec.Columns(), p); err != nil {
		return nil, err
	}
	return dec, nil
}

// openDuck is a DuckDB of the test's own, with no extension, at +00:00.
func openDuck(t *testing.T) *duck.DB {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func land(t *testing.T, feed func(sink mssqldb.RawRowSink) error) (*landed, error) {
	t.Helper()
	db := openDuck(t)
	dec, err := landIn(db, decodedTable, &mssql.Decoder{}, feed)
	if err != nil {
		return nil, err
	}
	return &landed{t: t, db: db, dec: dec}, nil
}

// handMade gives a sink a result made by hand: its columns, then its rows,
// each value the hex of its bytes and a nil a NULL.
func handMade(cols []mssqldb.RawColumn, rows ...[]any) func(mssqldb.RawRowSink) error {
	return func(sink mssqldb.RawRowSink) error {
		if err := sink.RawColumns(cols); err != nil {
			return err
		}
		for _, row := range rows {
			for col, v := range row {
				var err error
				switch v := v.(type) {
				case nil:
					err = sink.RawValue(col, nil, true)
				case string:
					b, bad := hex.DecodeString(v)
					if bad != nil {
						return bad
					}
					err = sink.RawValue(col, b, false)
				case []byte:
					err = sink.RawValue(col, v, false)
				default:
					return fmt.Errorf("a %T is no value", v)
				}
				if err != nil {
					return err
				}
			}
			if err := sink.RawRowEnd(); err != nil {
				return err
			}
		}
		return nil
	}
}

// textOf runs a query on a DuckDB and gives each row as text, its columns
// joined by " | " and a NULL as NULL.
func textOf(t *testing.T, db *duck.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("%s\n%v", query, err)
	}
	defer rows.Close()
	names, _ := rows.Columns()
	var out []string
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		into := make([]any, len(names))
		for i := range cells {
			into[i] = &cells[i]
		}
		if err := rows.Scan(into...); err != nil {
			t.Fatalf("%s\n%v", query, err)
		}
		parts := make([]string, len(cells))
		for i, c := range cells {
			parts[i] = "NULL"
			if c.Valid {
				parts[i] = c.String
			}
		}
		out = append(out, strings.Join(parts, " | "))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s\n%v", query, err)
	}
	return out
}

func (l *landed) text(query string, args ...any) []string {
	l.t.Helper()
	return textOf(l.t, l.db, query, args...)
}

// typesOf is a table's columns, each with its DuckDB type.
func typesOf(t *testing.T, db *duck.DB, table string) []string {
	t.Helper()
	return textOf(t, db, "SELECT column_name || ' ' || data_type FROM information_schema.columns WHERE table_name = ? ORDER BY ordinal_position", table)
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d rows, want %d\n got %q\nwant %q", what, len(got), len(want), got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s, row %d:\n got %s\nwant %s", what, i+1, got[i], want[i])
		}
	}
}

// The TDS type tokens of [MS-TDS] 2.2.5.4 that a test names by hand.
const (
	tInt1, tIntN, tBigVarChar, tNVarChar = 0x30, 0x26, 0xa7, 0xe7
)

func TestADecoderStagesEachColumnInTheTypeTheExtensionStagedIt(t *testing.T) {
	t.Parallel()
	l, err := land(t, handMade(
		[]mssqldb.RawColumn{{Name: "n", TypeID: tIntN, Size: 4}, {Name: "tiny", TypeID: tInt1, Size: 1}},
		[]any{"feffffff", "ff"},
		[]any{nil, "00"},
	))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", typesOf(t, l.db, decodedTable), []string{"n INTEGER", "tiny UTINYINT"})
	same(t, "values", l.text("SELECT * FROM "+decodedTable), []string{"-2 | 255", "NULL | 0"})
}

// The list of types is the mapping's own (definition.SQLServerSourceTypes):
// a type added to the mapping fails here until the round trip has a probe of
// it, which the decoder reads. It needs no database: the probe holds how the
// server describes the column, which the round trip holds against a server.
func TestEveryMappedTypeHasADecoder(t *testing.T) {
	t.Parallel()
	probes := map[string][]probe{}
	for _, p := range mapped {
		probes[p.base()] = append(probes[p.base()], p)
		if p.also != "" {
			probes[p.also] = append(probes[p.also], p)
		}
	}
	types := definition.SQLServerSourceTypes()
	if len(types) < 29 {
		t.Fatalf("the mapping names %d types, and held 29 when this was written: %v", len(types), types)
	}
	for _, typ := range types {
		if len(probes[typ]) == 0 {
			t.Errorf("%s is mapped and the round trip has no probe of it: add one to mapped, and a decoder if it has none", typ)
		}
		for _, p := range probes[typ] {
			wire := p.wire
			wire.Name = p.name
			if err := (&mssql.Decoder{}).RawColumns([]mssqldb.RawColumn{wire}); err != nil {
				t.Errorf("%s is mapped and has no decoder: %v", p.typ, err)
			}
		}
	}
	for typ, of := range probes {
		if !slices.Contains(types, typ) && !of[0].unmapped {
			t.Errorf("the round trip probes %s as a mapped type, and the mapping does not hold it", typ)
		}
	}
}

// A column of a type with no decoder is refused by its name before any row,
// and so is a second result.
func TestADecoderRefusesAColumnItCannotReadByName(t *testing.T) {
	t.Parallel()
	for what, typeID := range map[string]uint8{"a CLR type": 0xf0, "a varchar in a code page": tBigVarChar, "a char in a code page": 0xaf, "a text in a code page": 0x23, "a type that is none": 0x01} {
		err := (&mssql.Decoder{}).RawColumns([]mssqldb.RawColumn{{Name: "id", TypeID: tIntN, Size: 4}, {Name: "shape", TypeID: typeID, Size: 10}})
		if err == nil || !strings.Contains(err.Error(), "column shape") {
			t.Errorf("%s: %v, want an error that names the column", what, err)
		}
	}
	for what, col := range map[string]mssqldb.RawColumn{
		"an integer of three bytes": {TypeID: tIntN, Size: 3}, "a float of two bytes": {TypeID: 0x6d, Size: 2},
		"a money of two bytes": {TypeID: 0x6e, Size: 2}, "a datetime of two bytes": {TypeID: 0x6f, Size: 2},
		"a decimal of 39 digits": {TypeID: 0x6a, Size: 17, Prec: 39}, "a decimal of more scale than digits": {TypeID: 0x6a, Size: 17, Prec: 5, Scale: 6},
		"a time of eight digits": {TypeID: 0x29, Size: 5, Scale: 8},
	} {
		col.Name = "odd"
		if err := (&mssql.Decoder{}).RawColumns([]mssqldb.RawColumn{col}); err == nil || !strings.Contains(err.Error(), "column odd") {
			t.Errorf("%s: %v, want an error that names the column", what, err)
		}
	}

	dec := &mssql.Decoder{}
	cols := []mssqldb.RawColumn{{Name: "id", TypeID: tIntN, Size: 4}}
	if err := dec.RawColumns(cols); err != nil {
		t.Fatal(err)
	}
	if err := dec.RawColumns(cols); !errors.Is(err, mssql.ErrSecondResult) {
		t.Errorf("a second result: %v, want ErrSecondResult", err)
	}
}

// A value a decoder cannot read is an error that names the column and the
// row, and never shows the bytes.
func TestAValueADecoderCannotReadIsRefusedByColumnAndRow(t *testing.T) {
	t.Parallel()
	cases := []struct {
		what  string
		col   mssqldb.RawColumn
		good  string // a value the decoder reads, for the row before
		value string // the hex of one it cannot
	}{
		{"a tinyint of two bytes", mssqldb.RawColumn{TypeID: tInt1, Size: 1}, "07", "a1b2"},
		{"a smallint of one byte", mssqldb.RawColumn{TypeID: tIntN, Size: 2}, "0700", "a1"},
		{"an int of eight bytes", mssqldb.RawColumn{TypeID: tIntN, Size: 4}, "07000000", "a1b2c3d4e5f6a7b8"},
		{"a bigint of four bytes", mssqldb.RawColumn{TypeID: tIntN, Size: 8}, "0700000000000000", "a1b2c3d4"},
		{"a bit of two bytes", mssqldb.RawColumn{TypeID: 0x68, Size: 1}, "01", "a1b2"},
		{"a real of eight bytes", mssqldb.RawColumn{TypeID: 0x6d, Size: 4}, "0000003f", "a1b2c3d4e5f6a7b8"},
		{"a float of four bytes", mssqldb.RawColumn{TypeID: 0x6d, Size: 8}, "000000000000e03f", "a1b2c3d4"},
		{"a decimal of six bytes", mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 9, Scale: 2}, "0139300000", "01a1b2c3d4e5"},
		{"a decimal(18) too big for 18 digits", mssqldb.RawColumn{TypeID: 0x6a, Size: 17, Prec: 18}, "010700000000000000", "01a1b2c3d4e5f6a7f8"},
		{"a decimal past 38 digits", mssqldb.RawColumn{TypeID: 0x6c, Size: 17, Prec: 38}, "0107000000", "01" + strings.Repeat("f1", 16)},
		{"a money of six bytes", mssqldb.RawColumn{TypeID: 0x6e, Size: 8}, "0000000010270000", "a1b2c3d4e5f6"},
		{"a smallmoney of eight bytes", mssqldb.RawColumn{TypeID: 0x6e, Size: 4}, "10270000", "a1b2c3d4e5f6a7b8"},
		{"a date of four bytes", mssqldb.RawColumn{TypeID: 0x28, Size: 3}, "010000", "a1b2c3d4"},
		{"a date past the year 9999", mssqldb.RawColumn{TypeID: 0x28, Size: 3}, "010000", "dbb937"},
		{"a time(7) of three bytes", mssqldb.RawColumn{TypeID: 0x29, Size: 5, Scale: 7}, "0100000000", "a1b2c3"},
		{"a time past its day", mssqldb.RawColumn{TypeID: 0x29, Size: 3}, "010000", "805101"},
		{"a datetime2(0) of eight bytes", mssqldb.RawColumn{TypeID: 0x2a, Size: 6}, "010000010000", "a1b2c3d4e5f6a7b8"},
		{"a datetime2 past its day", mssqldb.RawColumn{TypeID: 0x2a, Size: 6}, "010000010000", "805101010000"},
		{"a datetimeoffset(0) of six bytes", mssqldb.RawColumn{TypeID: 0x2b, Size: 8}, "0100000100000000", "a1b2c3d4e5f6"},
		{"a datetime of four bytes", mssqldb.RawColumn{TypeID: 0x6f, Size: 8}, "0100000001000000", "a1b2c3d4"},
		{"a datetime past its day", mssqldb.RawColumn{TypeID: 0x6f, Size: 8}, "0100000001000000", "0100000000838b01"},
		{"a smalldatetime of eight bytes", mssqldb.RawColumn{TypeID: 0x6f, Size: 4}, "01000100", "a1b2c3d4e5f6a7b8"},
		{"a smalldatetime past its day", mssqldb.RawColumn{TypeID: 0x6f, Size: 4}, "01000100", "0100a005"},
		{"a uniqueidentifier of fifteen bytes", mssqldb.RawColumn{TypeID: 0x24, Size: 16}, strings.Repeat("07", 16), strings.Repeat("a1", 15)},
		{"an nvarchar of an odd number of bytes", mssqldb.RawColumn{TypeID: tNVarChar, Size: 20}, "6100", "a1b2c3"},
		{"an nchar of an odd number of bytes", mssqldb.RawColumn{TypeID: 0xef, Size: 20}, "6100", "a1b2c3"},
	}
	for _, c := range cases {
		c.col.Name = "amount"
		_, err := land(t, handMade(
			[]mssqldb.RawColumn{{Name: "id", TypeID: tIntN, Size: 4}, c.col},
			[]any{"01000000", c.good},
			[]any{"02000000", nil},
			[]any{"03000000", c.value},
		))
		var refused *mssql.DecodeError
		if !errors.As(err, &refused) {
			t.Errorf("%s: got %v, want the value refused", c.what, err)
			continue
		}
		if refused.Column != "amount" || refused.Row != 3 {
			t.Errorf("%s: refused column %q row %d, want amount, 3", c.what, refused.Column, refused.Row)
		}
		text := strings.ToLower(err.Error())
		if !strings.Contains(text, "column amount, row 3") {
			t.Errorf("%s: the error does not say the column and the row: %s", c.what, text)
		}
		for i := 0; i+2 <= len(c.value); i += 2 {
			if b := c.value[i : i+2]; b != "01" && strings.Contains(text, b) {
				t.Errorf("%s: the error shows a byte of the value, %s: %s", c.what, b, text)
			}
		}
	}
}

// A server's second result reaches the decoder as one: a statement that
// returns rows twice fails, and lands nothing.
func TestAStatementOfTwoResultsFailsTheRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	db := openDuck(t)
	_, err := landIn(db, decodedTable, &mssql.Decoder{}, func(sink mssqldb.RawRowSink) error {
		return readRaw(context.Background(), f.Conn(), sink, "SELECT 1 AS a; SELECT 2 AS a")
	})
	if !errors.Is(err, mssql.ErrSecondResult) {
		t.Errorf("got %v, want ErrSecondResult", err)
	}
	same(t, "tables", textOf(t, db, "SELECT table_name FROM information_schema.tables"), nil)
}
