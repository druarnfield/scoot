package encoder_test

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"

	"github.com/druarnfield/scoot/internal/mssql/encoder"
)

// TDS type tokens ([MS-TDS] 2.2.5.4), as a bulk copy's metadata names a
// table's columns.
const (
	tBit, tInt1, tInt2, tInt4, tInt8, tFlt4, tFlt8 = 0x32, 0x30, 0x34, 0x38, 0x7f, 0x3b, 0x3e
	tIntN, tBitN, tFltN, tMoneyN, tDateTimeN       = 0x26, 0x68, 0x6d, 0x6e, 0x6f
	tMoney, tMoney4, tDateTime, tDateTim4          = 0x3c, 0x7a, 0x3d, 0x3a
	tDecimalN, tNumericN, tGuid                    = 0x6a, 0x6c, 0x24
	tDateN, tTimeN, tDateTime2N, tDateTimeOffsetN  = 0x28, 0x29, 0x2a, 0x2b
	tBigVarBin, tBigVarChar, tBigBinary, tBigChar  = 0xa5, 0xa7, 0xad, 0xaf
	tNVarChar, tNChar                              = 0xe7, 0xef
)

// openDuck is an in-memory DuckDB of the test's own, in UTC.
func openDuck(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// One thread: the queries here are tiny, and waking a thread a core for
	// each costs more than the query.
	if _, err := db.Exec("SET GLOBAL threads = 1; SET GLOBAL TimeZone = 'UTC'"); err != nil {
		t.Fatal(err)
	}
	return db
}

// encodeQuery hands every chunk of a DuckDB query to an encoder for the given
// target columns, and each chunk's rows to write. It returns the rows encoded.
func encodeQuery(db *sql.DB, cols []encoder.Column, query string, write func(rows []byte) error) (int64, error) {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var sent int64
	err = conn.Raw(func(dc any) error {
		return duckdb.WithNativeConnection(dc.(driver.Conn), func(c mapping.Connection) error {
			var res mapping.Result
			defer mapping.DestroyResult(&res)
			if mapping.Query(c, query, &res) == mapping.StateError {
				return fmt.Errorf("DuckDB: %s", mapping.ResultError(&res))
			}
			types := make([]mapping.LogicalType, mapping.ColumnCount(&res))
			for i := range types {
				types[i] = mapping.ColumnLogicalType(&res, mapping.IdxT(i))
				defer mapping.DestroyLogicalType(&types[i])
			}
			enc, err := encoder.New(cols, types)
			if err != nil {
				return err
			}
			var buf []byte
			for {
				chunk := mapping.FetchChunk(res)
				if chunk.Ptr == nil {
					return nil
				}
				n := int64(mapping.DataChunkGetSize(chunk))
				buf, err = enc.Append(buf[:0], chunk)
				mapping.DestroyDataChunk(&chunk)
				if err != nil {
					return err
				}
				if n == 0 {
					return nil
				}
				if err := write(buf); err != nil {
					return err
				}
				sent += n
			}
		})
	})
	return sent, err
}

// encode is the rows of a DuckDB query as the encoder writes them.
func encode(t *testing.T, db *sql.DB, cols []encoder.Column, query string) ([]byte, error) {
	t.Helper()
	var out []byte
	_, err := encodeQuery(db, cols, query, func(rows []byte) error {
		out = append(out, rows...)
		return nil
	})
	return out, err
}

func TestAChunkIsEncodedAsOneRowTokenARow(t *testing.T) {
	t.Parallel()
	db := openDuck(t)
	cols := []encoder.Column{
		{Name: "id", TypeID: tInt4, Size: 4},
		{Name: "n", TypeID: tIntN, Size: 8},
		{Name: "s", TypeID: tNVarChar, Size: 40},
	}
	got, err := encode(t, db, cols, `SELECT * FROM (VALUES (1, 258::BIGINT, 'né'), (2, NULL, NULL)) AS v(id, n, s) ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	// [MS-TDS] 2.2.7.19: a ROW token, then each value; a nullable fixed type
	// and a string behind its length.
	want := []byte{
		0xd1, 1, 0, 0, 0, 8, 2, 1, 0, 0, 0, 0, 0, 0, 4, 0, 'n', 0, 0xe9, 0,
		0xd1, 2, 0, 0, 0, 0, 0xff, 0xff,
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the rows are\n% x, want\n% x", got, want)
	}
}

func TestTheCopyDeclaresTheExtensionsWireTypes(t *testing.T) {
	t.Parallel()
	// Go drivers spec #209, change 7, "the encoder": what the mssql
	// extension declares, read from its own log of each INSERT BULK.
	for _, c := range []struct {
		what      string
		own, wire encoder.Column
	}{
		{"money", encoder.Column{TypeID: tMoneyN, Size: 8, Prec: 19, Scale: 4}, encoder.Column{TypeID: tDecimalN, Size: 9, Prec: 19, Scale: 4}},
		{"money NOT NULL", encoder.Column{TypeID: tMoney, Size: 8}, encoder.Column{TypeID: tDecimalN, Size: 9, Prec: 19, Scale: 4}},
		{"smallmoney", encoder.Column{TypeID: tMoneyN, Size: 4, Prec: 10, Scale: 4}, encoder.Column{TypeID: tDecimalN, Size: 9, Prec: 10, Scale: 4}},
		{"smallmoney NOT NULL", encoder.Column{TypeID: tMoney4, Size: 4}, encoder.Column{TypeID: tDecimalN, Size: 9, Prec: 10, Scale: 4}},
		{"datetime", encoder.Column{TypeID: tDateTimeN, Size: 8, Scale: 3}, encoder.Column{TypeID: tDateTime2N, Scale: 3}},
		{"datetime NOT NULL", encoder.Column{TypeID: tDateTime, Size: 8}, encoder.Column{TypeID: tDateTime2N, Scale: 3}},
		{"smalldatetime", encoder.Column{TypeID: tDateTimeN, Size: 4}, encoder.Column{TypeID: tDateTime2N, Scale: 0}},
		{"smalldatetime NOT NULL", encoder.Column{TypeID: tDateTim4, Size: 4}, encoder.Column{TypeID: tDateTime2N, Scale: 0}},
		{"char(10)", encoder.Column{TypeID: tBigChar, Size: 10}, encoder.Column{TypeID: tNVarChar, Size: 20}},
		{"varchar(4000)", encoder.Column{TypeID: tBigVarChar, Size: 4000}, encoder.Column{TypeID: tNVarChar, Size: 8000}},
		{"varchar(4001)", encoder.Column{TypeID: tBigVarChar, Size: 4001}, encoder.Column{TypeID: tNVarChar, Size: 0xffff}},
		{"varchar(max)", encoder.Column{TypeID: tBigVarChar, Size: 0xffff}, encoder.Column{TypeID: tNVarChar, Size: 0xffff}},
		{"nchar(10)", encoder.Column{TypeID: tNChar, Size: 20}, encoder.Column{TypeID: tNVarChar, Size: 20}},
		{"binary(8)", encoder.Column{TypeID: tBigBinary, Size: 8}, encoder.Column{TypeID: tBigVarBin, Size: 8}},
		{"numeric(18,4)", encoder.Column{TypeID: tNumericN, Size: 9, Prec: 18, Scale: 4}, encoder.Column{TypeID: tDecimalN, Size: 9, Prec: 18, Scale: 4}},
		{"char(10) in a UTF-8 collation", encoder.Column{TypeID: tBigChar, Size: 10, UTF8: true}, encoder.Column{TypeID: tBigVarChar, Size: 10, UTF8: true}},
		{"varchar(8000) in a UTF-8 collation", encoder.Column{TypeID: tBigVarChar, Size: 8000, UTF8: true}, encoder.Column{TypeID: tBigVarChar, Size: 8000, UTF8: true}},
		{"varchar(max) in a UTF-8 collation", encoder.Column{TypeID: tBigVarChar, Size: 0xffff, UTF8: true}, encoder.Column{TypeID: tBigVarChar, Size: 0xffff, UTF8: true}},
		// Every other column goes as itself.
		{"int NOT NULL", encoder.Column{TypeID: tInt4, Size: 4}, encoder.Column{TypeID: tInt4, Size: 4}},
		{"datetime2(6)", encoder.Column{TypeID: tDateTime2N, Size: 8, Scale: 6}, encoder.Column{TypeID: tDateTime2N, Size: 8, Scale: 6}},
		{"nvarchar(max)", encoder.Column{TypeID: tNVarChar, Size: 0xffff}, encoder.Column{TypeID: tNVarChar, Size: 0xffff}},
		{"varbinary(16)", encoder.Column{TypeID: tBigVarBin, Size: 16}, encoder.Column{TypeID: tBigVarBin, Size: 16}},
	} {
		c.own.Name, c.wire.Name = "v", "v"
		if got := encoder.Wire(c.own); got != c.wire {
			t.Errorf("%s is declared %+v, want %+v", c.what, got, c.wire)
		}
	}
}

// stamp reads one row holding one datetime2 or time value, as the wire has
// it, back into text.
func stamp(t *testing.T, row []byte, scale int, date bool) string {
	t.Helper()
	timeW := 5
	switch {
	case scale <= 2:
		timeW = 3
	case scale <= 4:
		timeW = 4
	}
	want := 2 + timeW
	if date {
		want += 3
	}
	if len(row) != want || row[0] != 0xd1 || int(row[1]) != want-2 {
		t.Fatalf("the row is % x, not one value of scale %d", row, scale)
	}
	var units int64
	for i := timeW - 1; i >= 0; i-- {
		units = units<<8 | int64(row[2+i])
	}
	perSecond := int64(1)
	for range scale {
		perSecond *= 10
	}
	s := fmt.Sprintf("%02d:%02d:%02d", units/perSecond/3600, units/perSecond/60%60, units/perSecond%60)
	if scale > 0 {
		s += fmt.Sprintf(".%0*d", scale, units%perSecond)
	}
	if !date {
		return s
	}
	days := int(row[2+timeW]) | int(row[3+timeW])<<8 | int(row[4+timeW])<<16
	return time.Date(1, 1, 1+days, 0, 0, 0, 0, time.UTC).Format("2006-01-02") + " " + s
}

// The rounding the encoder copies from the mssql extension, around every
// tie (Go drivers spec #209, change 7; the prototype's README-types.md, "A
// time finer than the column holds", is the record of what the extension
// was measured to land).
func TestATimeFinerThanItsColumnIsRoundedAsTheExtensionRoundsIt(t *testing.T) {
	t.Parallel()
	db := openDuck(t)
	datetime2 := func(n uint8) encoder.Column { return encoder.Column{TypeID: tDateTime2N, Scale: n} }
	timeOf := func(n uint8) encoder.Column { return encoder.Column{TypeID: tTimeN, Scale: n} }
	datetime, smalldatetime := encoder.Column{TypeID: tDateTimeN, Size: 8}, encoder.Column{TypeID: tDateTimeN, Size: 4}
	type tie struct{ value, want string }
	for _, c := range []struct {
		what  string
		col   encoder.Column
		scale int // of the wire
		ties  []tie
	}{
		// To the second, counted from 1970, a tie away from 1970.
		{"datetime2(0)", datetime2(0), 0, []tie{
			{"2024-02-29 12:34:56.499999", "2024-02-29 12:34:56"},
			{"2024-02-29 12:34:56.5", "2024-02-29 12:34:57"},
			{"2024-02-29 12:34:57.5", "2024-02-29 12:34:58"},
			{"1960-02-29 12:34:56.5", "1960-02-29 12:34:56"},
			{"1960-02-29 12:34:56.500001", "1960-02-29 12:34:57"},
			{"1960-02-29 12:34:56.499999", "1960-02-29 12:34:56"},
			{"1969-12-31 23:59:59.5", "1969-12-31 23:59:59"},
			{"1970-01-01 00:00:00.5", "1970-01-01 00:00:01"},
			{"2024-12-31 23:59:59.5", "2025-01-01 00:00:00"},
			{"0001-01-01 00:00:00.5", "0001-01-01 00:00:00"},
			{"9999-12-31 23:59:59.499999", "9999-12-31 23:59:59"},
		}},
		// To the millisecond, the same way.
		{"datetime2(3)", datetime2(3), 3, []tie{
			{"2024-02-29 12:34:56.000499", "2024-02-29 12:34:56.000"},
			{"2024-02-29 12:34:56.0005", "2024-02-29 12:34:56.001"},
			{"2024-02-29 12:34:56.0015", "2024-02-29 12:34:56.002"},
			{"1960-02-29 12:34:56.0005", "1960-02-29 12:34:56.000"},
			{"1960-02-29 12:34:56.000501", "1960-02-29 12:34:56.001"},
			{"1960-02-29 12:34:56.9995", "1960-02-29 12:34:56.999"},
			{"2024-02-29 23:59:59.9995", "2024-03-01 00:00:00.000"},
		}},
		// Twice: to the millisecond as above, then to the scale with a tie
		// to the later value.
		{"datetime2(1)", datetime2(1), 1, []tie{
			{"2024-02-29 12:34:56.049499", "2024-02-29 12:34:56.0"},
			{"2024-02-29 12:34:56.0495", "2024-02-29 12:34:56.1"},
			{"2024-02-29 12:34:56.05", "2024-02-29 12:34:56.1"},
			{"2024-02-29 12:34:56.15", "2024-02-29 12:34:56.2"},
			{"1960-02-29 12:34:56.0495", "1960-02-29 12:34:56.0"},
			{"1960-02-29 12:34:56.05", "1960-02-29 12:34:56.1"},
			{"2024-02-29 12:34:56.9495", "2024-02-29 12:34:57.0"},
		}},
		{"datetime2(2)", datetime2(2), 2, []tie{
			{"2024-02-29 12:34:56.004499", "2024-02-29 12:34:56.00"},
			{"2024-02-29 12:34:56.0045", "2024-02-29 12:34:56.01"},
			{"2024-02-29 12:34:56.005", "2024-02-29 12:34:56.01"},
			{"2024-02-29 12:34:56.015", "2024-02-29 12:34:56.02"},
			{"1960-02-29 12:34:56.0045", "1960-02-29 12:34:56.00"},
			{"1960-02-29 12:34:56.005", "1960-02-29 12:34:56.01"},
		}},
		// Once, a tie to the later value, before 1970 as after.
		{"datetime2(4)", datetime2(4), 4, []tie{
			{"2024-02-29 12:34:56.000049", "2024-02-29 12:34:56.0000"},
			{"2024-02-29 12:34:56.00005", "2024-02-29 12:34:56.0001"},
			{"2024-02-29 12:34:56.00015", "2024-02-29 12:34:56.0002"},
			{"1960-02-29 12:34:56.00005", "1960-02-29 12:34:56.0001"},
			{"1960-02-29 12:34:56.000049", "1960-02-29 12:34:56.0000"},
		}},
		{"datetime2(5)", datetime2(5), 5, []tie{
			{"2024-02-29 12:34:56.000004", "2024-02-29 12:34:56.00000"},
			{"2024-02-29 12:34:56.000005", "2024-02-29 12:34:56.00001"},
			{"2024-02-29 12:34:56.000015", "2024-02-29 12:34:56.00002"},
			{"1960-02-29 12:34:56.000005", "1960-02-29 12:34:56.00001"},
			{"1960-02-29 12:34:56.000004", "1960-02-29 12:34:56.00000"},
		}},
		// Nothing to round.
		{"datetime2(6)", datetime2(6), 6, []tie{
			{"2024-02-29 12:34:56.123456", "2024-02-29 12:34:56.123456"},
			{"1960-02-29 12:34:56.999999", "1960-02-29 12:34:56.999999"},
			{"0001-01-01 00:00:00.000001", "0001-01-01 00:00:00.000001"},
			{"9999-12-31 23:59:59.999999", "9999-12-31 23:59:59.999999"},
		}},
		// Sent as datetime2(3), rounded once to the millisecond, a tie to
		// the later one before 1970 too; the server rounds again.
		{"datetime", datetime, 3, []tie{
			{"2024-02-29 12:34:56.000499", "2024-02-29 12:34:56.000"},
			{"2024-02-29 12:34:56.0005", "2024-02-29 12:34:56.001"},
			{"2024-02-29 12:34:56.0015", "2024-02-29 12:34:56.002"},
			{"1960-02-29 12:34:56.0005", "1960-02-29 12:34:56.001"},
			{"1800-06-15 12:34:56.0015", "1800-06-15 12:34:56.002"},
			{"1960-02-29 12:34:56.000499", "1960-02-29 12:34:56.000"},
		}},
		// Sent as datetime2(0), rounded once to the second.
		{"smalldatetime", smalldatetime, 0, []tie{
			{"2024-02-29 12:34:29.499999", "2024-02-29 12:34:29"},
			{"2024-02-29 12:34:29.5", "2024-02-29 12:34:30"},
			{"1960-02-29 12:34:29.5", "1960-02-29 12:34:30"},
			{"1960-02-29 12:34:29.499999", "1960-02-29 12:34:29"},
			{"2079-06-06 23:59:29.5", "2079-06-06 23:59:30"},
		}},
		// A time is rounded once, a tie to the later value; one that rounds
		// to 24:00:00 lands as the last time the column holds.
		{"time(0)", timeOf(0), 0, []tie{
			{"12:34:56.499999", "12:34:56"}, {"12:34:56.5", "12:34:57"}, {"12:34:57.5", "12:34:58"},
			{"23:59:59.499999", "23:59:59"}, {"23:59:59.5", "23:59:59"}, {"23:59:59.999999", "23:59:59"},
		}},
		{"time(1)", timeOf(1), 1, []tie{
			{"12:34:56.0495", "12:34:56.0"}, {"12:34:56.049999", "12:34:56.0"}, {"12:34:56.05", "12:34:56.1"}, {"12:34:56.15", "12:34:56.2"},
			{"23:59:59.95", "23:59:59.9"}, {"23:59:59.949999", "23:59:59.9"},
		}},
		{"time(2)", timeOf(2), 2, []tie{
			{"12:34:56.0045", "12:34:56.00"}, {"12:34:56.005", "12:34:56.01"}, {"12:34:56.015", "12:34:56.02"}, {"23:59:59.995", "23:59:59.99"},
		}},
		{"time(3)", timeOf(3), 3, []tie{
			{"12:34:56.000499", "12:34:56.000"}, {"12:34:56.0005", "12:34:56.001"}, {"12:34:56.0015", "12:34:56.002"}, {"23:59:59.9995", "23:59:59.999"},
		}},
		{"time(4)", timeOf(4), 4, []tie{
			{"12:34:56.000049", "12:34:56.0000"}, {"12:34:56.00005", "12:34:56.0001"}, {"12:34:56.00015", "12:34:56.0002"}, {"23:59:59.99995", "23:59:59.9999"},
		}},
		{"time(5)", timeOf(5), 5, []tie{
			{"12:34:56.000004", "12:34:56.00000"}, {"12:34:56.000005", "12:34:56.00001"}, {"12:34:56.000015", "12:34:56.00002"}, {"23:59:59.999995", "23:59:59.99999"},
		}},
		{"time(6)", timeOf(6), 6, []tie{{"12:34:56.123456", "12:34:56.123456"}, {"23:59:59.999999", "23:59:59.999999"}, {"00:00:00", "00:00:00.000000"}}},
		{"time(7)", timeOf(7), 7, []tie{{"12:34:56.123456", "12:34:56.1234560"}, {"23:59:59.999999", "23:59:59.9999990"}}},
	} {
		c.col.Name = "v"
		cast, date := "TIMESTAMP", true
		if c.col.TypeID == tTimeN {
			cast, date = "TIME", false
		}
		for _, tie := range c.ties {
			row, err := encode(t, db, []encoder.Column{c.col}, fmt.Sprintf("SELECT CAST('%s' AS %s)", tie.value, cast))
			if err != nil {
				t.Errorf("%s: %s: %v", c.what, tie.value, err)
				continue
			}
			if got := stamp(t, row, c.scale, date); got != tie.want {
				t.Errorf("%s: %s is sent as %s, want %s", c.what, tie.value, got, tie.want)
			}
		}
	}
}

// The encoder sends the value it was handed, after its rounding, or fails:
// what it will not send is an error that names the column and the kind of
// value and never the value (Go drivers spec #209, change 7).
func TestAValueTheEncoderRefusesIsAnErrorNamingTheColumnAndTheKindNeverTheValue(t *testing.T) {
	t.Parallel()
	db := openDuck(t)
	for _, c := range []struct {
		col   encoder.Column
		value string // a DuckDB expression
		kind  encoder.Kind
		// shown are texts of the value, none of which the error may hold.
		shown []string
	}{
		{encoder.Column{TypeID: tDateN}, "DATE '10000-01-01'", encoder.DateOutOfRange, []string{"10000"}},
		{encoder.Column{TypeID: tDateN}, "DATE '0001-01-01' - 1", encoder.DateOutOfRange, []string{"0000", "BC"}},
		{encoder.Column{TypeID: tDateN}, "DATE '47937-06-25'", encoder.DateOutOfRange, []string{"47937", "2003"}},
		{encoder.Column{TypeID: tDateN}, "DATE 'infinity'", encoder.DateOutOfRange, []string{"infinity", "1969"}},
		{encoder.Column{TypeID: tDateN}, "DATE '-infinity'", encoder.DateOutOfRange, []string{"infinity"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 6}, "TIMESTAMP '10000-01-01 00:00:00'", encoder.DateOutOfRange, []string{"10000"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 6}, "TIMESTAMP '0001-01-01 00:00:00' - INTERVAL 1 MICROSECOND", encoder.DateOutOfRange, []string{"BC", "999999"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 6}, "TIMESTAMP 'infinity'", encoder.DateOutOfRange, []string{"infinity"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 6}, "TIMESTAMP '-infinity'", encoder.DateOutOfRange, []string{"infinity"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 6}, "TIMESTAMP '294247-01-10 04:00:54.775806'", encoder.DateOutOfRange, []string{"294247", "775806"}},
		// One microsecond before year 1 is not rounded into it.
		{encoder.Column{TypeID: tDateTime2N, Scale: 0}, "TIMESTAMP '0001-01-01 00:00:00' - INTERVAL 1 MICROSECOND", encoder.DateOutOfRange, []string{"BC", "999999"}},
		// A value that rounds into year 10000.
		{encoder.Column{TypeID: tDateTime2N, Scale: 0}, "TIMESTAMP '9999-12-31 23:59:59.5'", encoder.DateOutOfRange, []string{"23:59", "10000"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 3}, "TIMESTAMP '9999-12-31 23:59:59.9995'", encoder.DateOutOfRange, []string{"23:59", "10000"}},
		{encoder.Column{TypeID: tDateTime2N, Scale: 5}, "TIMESTAMP '9999-12-31 23:59:59.999995'", encoder.DateOutOfRange, []string{"23:59", "10000"}},
		// A datetime or smalldatetime is sent as a datetime2, which holds no
		// other years either.
		{encoder.Column{TypeID: tDateTimeN, Size: 8}, "TIMESTAMP '10000-01-01 00:00:00'", encoder.DateOutOfRange, []string{"10000"}},
		{encoder.Column{TypeID: tDateTimeN, Size: 4}, "TIMESTAMP 'infinity'", encoder.DateOutOfRange, []string{"infinity"}},
		{encoder.Column{TypeID: tDateTimeOffsetN, Scale: 6}, "TIMESTAMPTZ '10000-01-01 00:00:00+00'", encoder.DateOutOfRange, []string{"10000"}},
		{encoder.Column{TypeID: tDateTimeOffsetN, Scale: 6}, "TIMESTAMPTZ 'infinity'", encoder.DateOutOfRange, []string{"infinity"}},
		{encoder.Column{TypeID: tDateTimeOffsetN, Scale: 6}, "TIMESTAMPTZ '-infinity'", encoder.DateOutOfRange, []string{"infinity"}},
		{encoder.Column{TypeID: tTimeN, Scale: 6}, "TIME '24:00:00'", encoder.TimeOutOfRange, []string{"24:00"}},
		{encoder.Column{TypeID: tTimeN, Scale: 0}, "TIME '24:00:00'", encoder.TimeOutOfRange, []string{"24:00"}},
		// A NOT NULL bit, integer, float or real has no NULL on the wire.
		{encoder.Column{TypeID: tBit, Size: 1}, "CAST(NULL AS BOOLEAN)", encoder.Null, nil},
		{encoder.Column{TypeID: tInt1, Size: 1}, "CAST(NULL AS UTINYINT)", encoder.Null, nil},
		{encoder.Column{TypeID: tInt2, Size: 2}, "CAST(NULL AS SMALLINT)", encoder.Null, nil},
		{encoder.Column{TypeID: tInt4, Size: 4}, "CAST(NULL AS INTEGER)", encoder.Null, nil},
		{encoder.Column{TypeID: tInt8, Size: 8}, "CAST(NULL AS BIGINT)", encoder.Null, nil},
		{encoder.Column{TypeID: tFlt8, Size: 8}, "CAST(NULL AS DOUBLE)", encoder.Null, nil},
		{encoder.Column{TypeID: tFlt4, Size: 4}, "CAST(NULL AS FLOAT)", encoder.Null, nil},
		// A number its column's wire form cannot say is never cut to fit.
		{encoder.Column{TypeID: tIntN, Size: 1}, "CAST(256 AS INTEGER)", encoder.NumberOutOfRange, []string{"256"}},
		{encoder.Column{TypeID: tIntN, Size: 1}, "CAST(-1 AS SMALLINT)", encoder.NumberOutOfRange, []string{"-1", "255"}},
		{encoder.Column{TypeID: tIntN, Size: 2}, "CAST(32768 AS INTEGER)", encoder.NumberOutOfRange, []string{"32768"}},
		{encoder.Column{TypeID: tIntN, Size: 4}, "CAST(2147483648 AS BIGINT)", encoder.NumberOutOfRange, []string{"2147483648"}},
		{encoder.Column{TypeID: tDecimalN, Size: 5, Prec: 9, Scale: 0}, "CAST(1000000000 AS DECIMAL(18,0))", encoder.NumberOutOfRange, []string{"1000000000"}},
		{encoder.Column{TypeID: tDecimalN, Size: 5, Prec: 9, Scale: 2}, "CAST(-12345678.91 AS DECIMAL(38,2))", encoder.NumberOutOfRange, []string{"12345678"}},
		{encoder.Column{TypeID: tDecimalN, Size: 17, Prec: 20, Scale: 0}, "CAST('100000000000000000000' AS DECIMAL(38,0))", encoder.NumberOutOfRange, []string{"1000000"}},
		{encoder.Column{TypeID: tDecimalN, Size: 5, Prec: 4, Scale: 0}, "CAST(10000 AS INTEGER)", encoder.NumberOutOfRange, []string{"10000"}},
		// A length the wire cannot say: 0xffff is the NULL.
		{encoder.Column{TypeID: tNVarChar, Size: 8000}, "repeat('x', 32768)", encoder.TooLong, []string{"xxx", "32768", "65536"}},
		{encoder.Column{TypeID: tBigVarChar, Size: 8000, UTF8: true}, "repeat('x', 65535)", encoder.TooLong, []string{"xxx", "65535"}},
		{encoder.Column{TypeID: tBigVarBin, Size: 8000}, "CAST(repeat('x', 65535) AS BLOB)", encoder.TooLong, []string{"xxx", "65535"}},
	} {
		c.col.Name = "the_column"
		_, err := encode(t, db, []encoder.Column{{Name: "id", TypeID: tInt4, Size: 4}, c.col}, "SELECT 1, "+c.value)
		var refused *encoder.Refused
		if !errors.As(err, &refused) {
			t.Errorf("%s into TDS type %#x: error = %v, want a refusal", c.value, c.col.TypeID, err)
			continue
		}
		if refused.Column != "the_column" || refused.Kind != c.kind {
			t.Errorf("%s: refused as %+v, want the column and %q", c.value, *refused, c.kind)
		}
		if !strings.Contains(err.Error(), "the_column") || !strings.Contains(err.Error(), string(c.kind)) {
			t.Errorf("%s: the error is %q, which does not name the column and the kind of value", c.value, err)
		}
		for _, shown := range c.shown {
			if strings.Contains(err.Error(), shown) {
				t.Errorf("%s: the error is %q, which holds %q of the value", c.value, err, shown)
			}
		}
	}
}

// The largest values the wire can say are sent, not refused.
func TestAValueAtTheEdgeOfItsWireFormIsSent(t *testing.T) {
	t.Parallel()
	db := openDuck(t)
	for _, c := range []struct {
		col   encoder.Column
		value string
	}{
		{encoder.Column{TypeID: tIntN, Size: 1}, "CAST(255 AS INTEGER)"},
		{encoder.Column{TypeID: tIntN, Size: 2}, "CAST(-32768 AS INTEGER)"},
		{encoder.Column{TypeID: tDecimalN, Size: 5, Prec: 9, Scale: 0}, "CAST(-999999999 AS DECIMAL(18,0))"},
		{encoder.Column{TypeID: tDecimalN, Size: 17, Prec: 20, Scale: 0}, "CAST('99999999999999999999' AS DECIMAL(38,0))"},
		{encoder.Column{TypeID: tDecimalN, Size: 17, Prec: 38, Scale: 0}, "CAST('-99999999999999999999999999999999999999' AS DECIMAL(38,0))"},
		{encoder.Column{TypeID: tNVarChar, Size: 8000}, "repeat('x', 32767)"},
		{encoder.Column{TypeID: tDateTime2N, Scale: 0}, "TIMESTAMP '9999-12-31 23:59:59.499999'"},
		{encoder.Column{TypeID: tDateN}, "DATE '0001-01-01'"},
	} {
		c.col.Name = "v"
		if _, err := encode(t, db, []encoder.Column{c.col}, "SELECT "+c.value); err != nil {
			t.Errorf("%s into TDS type %#x: %v", c.value, c.col.TypeID, err)
		}
	}
}

func TestADuckDBTypeWithNoEncodingIntoItsColumnIsRefusedBeforeAnyRow(t *testing.T) {
	t.Parallel()
	db := openDuck(t)
	for _, c := range []struct {
		col   encoder.Column
		value string
	}{
		{encoder.Column{TypeID: tIntN, Size: 4}, "'1'"},
		{encoder.Column{TypeID: tFltN, Size: 4}, "CAST(1 AS DOUBLE)"},
		{encoder.Column{TypeID: tDecimalN, Size: 5, Prec: 9, Scale: 2}, "CAST(1 AS DECIMAL(9,3))"},
		{encoder.Column{TypeID: tDateTime2N, Scale: 6}, "DATE '2024-02-29'"},
		{encoder.Column{TypeID: tNVarChar, Size: 40}, "CAST('x' AS BLOB)"},
		// How the extension rounds into a coarser datetimeoffset was never
		// measured, and no target definition has one but (3), that of a
		// Parquet timestamp in whole milliseconds.
		{encoder.Column{TypeID: tDateTimeOffsetN, Scale: 4}, "TIMESTAMPTZ '2024-02-29 12:34:56+00'"},
		// xml: no target definition has it.
		{encoder.Column{TypeID: 0xf1}, "'<a/>'"},
	} {
		c.col.Name = "the_column"
		_, err := encode(t, db, []encoder.Column{c.col}, "SELECT "+c.value+" WHERE false")
		if err == nil || !strings.Contains(err.Error(), "the_column") {
			t.Errorf("%s into TDS type %#x: error = %v, want one that names the column", c.value, c.col.TypeID, err)
		}
	}
	if _, err := encode(t, db, []encoder.Column{{Name: "a", TypeID: tIntN, Size: 4}}, "SELECT 1, 2"); err == nil {
		t.Error("two columns of rows for one column of the table gave no error")
	}
}
