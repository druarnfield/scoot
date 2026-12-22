package mssql_test

import (
	"context"
	"database/sql"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/testdb"
)

// These tests hold the bulk copy of rows already encoded that scoot adds to
// go-mssqldb (ADR 0014, third_party/go-mssqldb.patches/0002). Nothing in the
// product uses it yet.

// utf16le is text as nvarchar goes on the wire.
func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// bulk copies rows already encoded into a table and returns the columns the
// copy declared and the rows the server counted.
func bulk(conn *sql.Conn, table string, names []string, options mssqldb.BulkOptions, wire func(*mssqldb.EncodedColumn), rows ...[]byte) (cols []mssqldb.EncodedColumn, n int64, err error) {
	err = conn.Raw(func(dc any) error {
		b := dc.(*mssqldb.Conn).CreateBulkContext(context.Background(), table, names)
		b.Options = options
		if cols, err = b.StartEncoded(wire); err != nil {
			return err
		}
		for _, row := range rows {
			if err := b.WriteEncoded(row); err != nil {
				return err
			}
		}
		n, err = b.Done()
		return err
	})
	return cols, n, err
}

func TestABulkCopyTakesRowsAlreadyEncoded(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	table := "[" + f.Schema + "].[loaded]"
	f.Exec(`CREATE TABLE ` + table + ` (
		id int NOT NULL, city varchar(20) COLLATE Latin1_General_CI_AS NULL, amount decimal(9, 2) NULL,
		at datetime2(0) NULL, note nvarchar(max) NULL DEFAULT N'the default')`)

	// The columns in an order that is not the table's, and city sent as
	// nvarchar, which the server converts to the column's code page.
	names := []string{"city", "id", "at", "amount", "note"}
	var asked []mssqldb.EncodedColumn
	wire := func(c *mssqldb.EncodedColumn) {
		asked = append(asked, *c)
		switch c.Name {
		case "city":
			c.TypeID, c.Size = 0xe7, 40
		case "at":
			c.Scale, c.Size = 3, 7
		}
	}

	// Rows as [MS-TDS] 2.2.7.19 has them: a ROW token, then each value behind
	// its length.
	long := strings.Repeat("é", 30000)
	first := []byte{0xd1}
	first = append(append(first, 12, 0), utf16le("Zürich")...)
	first = append(first, 1, 0, 0, 0)
	first = append(first, 7, 0xdc, 0x05, 0, 0, 1, 0, 0) // 1500 ms, 0001-01-02
	first = append(first, 5, 1, 0x39, 0x30, 0, 0)       // 123.45
	// A bulk copy takes a (max) value only with its whole length unsaid.
	first = binary.LittleEndian.AppendUint64(first, 0xfffffffffffffffe)
	first = binary.LittleEndian.AppendUint32(first, 60000)
	first = append(append(first, utf16le(long)...), 0, 0, 0, 0)
	second := []byte{0xd1, 0xff, 0xff, 2, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

	conn := f.Conn()
	// A row may be cut anywhere: a chunk need not end where a row does.
	cols, n, err := bulk(conn, table, names, mssqldb.BulkOptions{Tablock: true, KeepNulls: true}, wire,
		first[:5000], append(first[5000:len(first):len(first)], second...))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("the server counted %d rows, want 2", n)
	}

	brief := func(cols []mssqldb.EncodedColumn) (out [][5]int) {
		for _, c := range cols {
			out = append(out, [5]int{int(c.TypeID), int(c.ColumnTypeID), c.Size, int(c.Prec), int(c.Scale)})
		}
		return out
	}
	if got, want := brief(asked), [][5]int{{0xa7, 0xa7, 20}, {0x38, 0x38, 4}, {0x2a, 0x2a, 6}, {0x6a, 0x6a, 17, 9, 2}, {0xe7, 0xe7, 0xffff}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the caller was asked about %v, want %v", got, want)
	}
	if got, want := brief(cols), [][5]int{{0xe7, 0xa7, 40}, {0x38, 0x38, 4}, {0x2a, 0x2a, 7, 0, 3}, {0x6a, 0x6a, 17, 9, 2}, {0xe7, 0xe7, 0xffff}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the copy declared %v, want %v", got, want)
	}

	got := f.Query(`SELECT id, CAST(city AS nvarchar(20)), CAST(CAST(city AS varbinary(20)) AS varbinary(20)),
		CONVERT(varchar(30), at, 126), CAST(amount AS varchar(20)), LEN(note), CASE WHEN note = REPLICATE(CAST(N'é' AS nvarchar(max)), 30000) THEN 1 ELSE 0 END
		FROM ` + table + ` ORDER BY id`)
	want := [][]any{
		// 1.5 s is rounded to the column's whole seconds by the server.
		{int64(1), "Zürich", []byte("Z\xfcrich"), "0001-01-02T00:00:02", "123.45", int64(30000), int64(1)},
		{int64(2), nil, nil, nil, nil, nil, int64(0)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the table holds\n%#v, want\n%#v", got, want)
	}

	// The copy is over and the connection is whole.
	var x int
	if err := conn.QueryRowContext(context.Background(), "SELECT 42").Scan(&x); err != nil || x != 42 {
		t.Errorf("the next query on the connection: %d, %v; want 42", x, err)
	}
}

// Every option of the driver's bulk copy is asked for as AddRow would ask.
func TestAnEncodedBulkCopyKeepsTheCopysOptions(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	table := "[" + f.Schema + "].[checked]"
	f.Exec("CREATE TABLE " + table + " (n int NULL DEFAULT 7 CHECK (n < 10))")
	eleven, null := []byte{0xd1, 4, 11, 0, 0, 0}, []byte{0xd1, 0}

	if _, _, err := bulk(f.Conn(), table, []string{"n"}, mssqldb.BulkOptions{CheckConstraints: true}, nil, eleven); err == nil || !strings.Contains(err.Error(), "CHECK") {
		t.Errorf("error = %v, want the broken CHECK constraint", err)
	}
	options := mssqldb.BulkOptions{Order: []string{"n"}, RowsPerBatch: 2, FireTriggers: true}
	if _, n, err := bulk(f.Conn(), table, []string{"n"}, options, nil, null, eleven); err != nil || n != 2 {
		t.Fatalf("%d rows, %v; want 2", n, err)
	}
	if got, want := f.Query("SELECT n FROM "+table+" ORDER BY n"), [][]any{{int64(7)}, {int64(11)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the table holds %v, want %v: the default for the NULL and no check", got, want)
	}
}

func TestAnEncodedBulkCopyNamesAColumnTheTableLacks(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	table := "[" + f.Schema + "].[narrow]"
	f.Exec("CREATE TABLE " + table + " (n int NULL)")
	_, _, err := bulk(f.Conn(), table, []string{"n", "missing"}, mssqldb.BulkOptions{}, nil)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("error = %v, want one that names the column", err)
	}
}
