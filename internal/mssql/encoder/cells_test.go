package encoder_test

import (
	"bufio"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/mssql/encoder"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The cell list of the prototype for issue #185 (spikes/go-bulk-write/types.go
// on branch prototype/encoder-type-round-trip): every type a target
// definition can hold, with the DuckDB type scoot stages for it and values
// at the edges of its range, among them values the check before writing
// rejects. Each case runs with its column nullable and NOT NULL, and with a
// NULL added.

// cellCase is one target column type and the values handed to it.
type cellCase struct {
	// column is the target column's type as the DDL writes it, and duck the
	// DuckDB type scoot stages for it.
	column, duck string
	// values are DuckDB expressions.
	values []string
}

func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

var cellTexts = []string{"plain ascii", "café", "naïve Zoë", "price €5", "Ærøskøbing", "", "日本語 text", "smile 😀 end", "Привет",
	"Ā best fit", "ｆｕｌｌ", "trail  ", "¥5 ‾ 〜", "Ω√∞", " lead", "it's \"q\""}

func textValues() []string {
	var out []string
	for _, t := range cellTexts {
		out = append(out, quoted(t))
	}
	return append(out, `'a' || chr(0) || 'b'`, `'a\' || chr(10) || 'b'`, `'a\' || chr(13) || chr(10) || 'b'`, `chr(128) || 'c1'`, `'\'`)
}

func cellCases() []cellCase {
	var cases []cellCase
	add := func(column, duck string, values ...[]string) {
		cases = append(cases, cellCase{column: column, duck: duck, values: slices.Concat(values...)})
	}
	v := func(values ...string) []string { return values }
	add("bit", "BOOLEAN", v("true", "false"))
	add("tinyint", "UTINYINT", v("0", "1", "127", "128", "255"))
	add("smallint", "SMALLINT", v("-32768", "-1", "0", "1", "32767"))
	add("int", "INTEGER", v("-2147483648", "-1", "0", "1", "2147483647"))
	add("bigint", "BIGINT", v("-9223372036854775808", "-1", "0", "1", "9223372036854775807"))

	nines := func(n int) string { return strings.Repeat("9", n) }
	for _, d := range [][2]int{{1, 0}, {4, 0}, {4, 4}, {9, 2}, {9, 9}, {10, 0}, {18, 0}, {18, 4}, {18, 18}, {19, 0}, {19, 4}, {28, 10}, {28, 28}, {29, 0}, {38, 0}, {38, 10}, {38, 38}} {
		p, s := d[0], d[1]
		most := nines(p-s) + "." + nines(s)
		if s == 0 {
			most = nines(p)
		}
		if p == s {
			most = "0." + nines(s)
		}
		small := "1"
		if s > 0 {
			small = "0." + strings.Repeat("0", s-1) + "1"
		}
		for _, name := range []string{"decimal", "numeric"} {
			if name == "numeric" && p != 18 && p != 38 {
				continue
			}
			add(fmt.Sprintf("%s(%d,%d)", name, p, s), fmt.Sprintf("DECIMAL(%d,%d)", p, s), v("0", quoted(small), quoted("-"+small), quoted(most), quoted("-"+most)))
		}
	}
	add("money", "DECIMAL(19,4)", v("0", "0.0001", "-0.0001", "1.5", "-1.5", "214748.3647", "214748.3648", "-214748.3649", "429496.7296",
		"922337203685477.5807", "-922337203685477.5808", "922337203685477.5808", "-922337203685477.5809", "999999999999999.9999", "-999999999999999.9999"))
	add("smallmoney", "DECIMAL(10,4)", v("0", "0.0001", "-0.0001", "1.5", "214748.3647", "-214748.3648", "214748.3648", "-214748.3649", "999999.9999", "-999999.9999"))

	add("float", "DOUBLE", v("0", "'-0.0'", "0.1", "-0.1", "4.9406564584124654e-324", "-4.9406564584124654e-324", "2.2250738585072014e-308", "2.2250738585072009e-308",
		"1.7976931348623157e308", "-1.7976931348623157e308", "1.0000000000000002", "123456789.123456789", "'nan'", "'inf'", "'-inf'"))
	add("real", "FLOAT", v("0", "'-0.0'", "0.1", "-0.1", "1e-45", "-1e-45", "1.17549435e-38", "1.17549421e-38", "3.4028235e38", "-3.4028235e38", "16777217", "1.0000001",
		"'nan'", "'inf'", "'-inf'"))

	add("date", "DATE", v("'0001-01-01'", "'0001-01-02'", "'1582-10-04'", "'1582-10-15'", "'1752-12-31'", "'1753-01-01'", "'1899-12-31'", "'1900-01-01'", "'1969-12-31'", "'1970-01-01'",
		"'2024-02-29'", "'2079-06-06'", "'9999-12-31'",
		"'0001-01-01'::DATE - 1", "'10000-01-01'", "'0044-03-15 (BC)'", "'infinity'", "'-infinity'", "'5877641-06-10'", "'32768-01-01'", "'47937-06-25'"))

	stamps := v("'0001-01-01 00:00:00'", "'0001-01-01 00:00:00.000001'", "'1969-12-31 23:59:59.999999'", "'1970-01-01 00:00:00'", "'1600-06-15 12:34:56.654321'",
		"'2024-02-29 12:34:56.123456'", "'2024-02-29 12:34:56.5'", "'2024-02-29 12:34:57.5'", "'2024-02-29 12:34:56.499999'", "'2024-02-29 12:34:56.500001'",
		"'2024-02-29 12:34:56.05'", "'2024-02-29 12:34:56.15'", "'2024-02-29 12:34:56.25'", "'2024-02-29 12:34:56.005'", "'2024-02-29 12:34:56.015'", "'2024-02-29 12:34:56.0005'", "'2024-02-29 12:34:56.0015'",
		"'2024-02-29 12:34:56.00005'", "'2024-02-29 12:34:56.00015'", "'2024-02-29 12:34:56.000005'", "'2024-02-29 12:34:56.000015'", "'2024-02-29 12:34:56.000004'", "'2024-02-29 12:34:56.000006'",
		"'1960-02-29 12:34:56.5'", "'1960-02-29 12:34:56.499999'", "'1960-02-29 12:34:56.000005'", "'0001-01-01 00:00:00.5'",
		"'2024-12-31 23:59:59.999999'", "'2024-02-28 23:59:59.5'", "'9999-12-31 23:59:59'")
	for n := 0; n <= 6; n++ {
		last := "9999-12-31 23:59:59"
		if n > 0 {
			last += "." + nines(n)
		}
		values := slices.Concat(stamps, v("'"+last+"'"))
		if n < 6 {
			// What rounds into year 10000.
			half := "5"
			if n == 0 {
				half = ".5"
			}
			values = append(values, "'"+last+half+"'", "'9999-12-31 23:59:59.999999'")
		}
		values = append(values, "'0001-01-01 00:00:00'::TIMESTAMP - INTERVAL 1 MICROSECOND", "'10000-01-01 00:00:00'", "'0044-03-15 (BC) 00:00:00'", "'infinity'", "'-infinity'",
			"'294247-01-10 04:00:54.775806'", "'290309-12-22 (BC) 00:00:00'")
		add(fmt.Sprintf("datetime2(%d)", n), "TIMESTAMP", values)
	}
	add("datetime", "TIMESTAMP", v("'1753-01-01 00:00:00'", "'1899-12-31 23:59:59.997'", "'1900-01-01 00:00:00'", "'1969-12-31 23:59:59.999'", "'2024-02-29 12:34:56'",
		"'2024-02-29 12:34:56.001'", "'2024-02-29 12:34:56.002'", "'2024-02-29 12:34:56.003'", "'2024-02-29 12:34:56.004'", "'2024-02-29 12:34:56.005'", "'2024-02-29 12:34:56.006'",
		"'2024-02-29 12:34:56.007'", "'2024-02-29 12:34:56.008'", "'2024-02-29 12:34:56.009'", "'2024-02-29 12:34:56.0015'", "'2024-02-29 12:34:56.001666'", "'2024-02-29 12:34:56.001667'",
		"'2024-02-29 12:34:56.004999'", "'2024-02-29 12:34:56.0085'", "'2024-02-29 12:34:56.123456'", "'2024-02-29 12:34:56.9985'", "'2024-02-29 12:34:56.998333'", "'2024-02-29 12:34:56.998334'",
		"'2024-02-29 12:34:56.999'", "'2024-12-31 23:59:59.999'", "'1800-06-15 12:34:56.123456'", "'1800-06-15 12:34:56.0015'", "'9999-12-31 23:59:59.997'", "'9999-12-31 23:59:59.998'",
		"'9999-12-31 23:59:59.999'", "'9999-12-31 23:59:59.998001'", "'1752-12-31 23:59:59.999'", "'1752-12-31 00:00:00'", "'0001-01-01 00:00:00'", "'10000-01-01 00:00:00'", "'infinity'", "'-infinity'"))
	add("smalldatetime", "TIMESTAMP", v("'1900-01-01 00:00:00'", "'1900-01-01 00:00:29.998'", "'1900-01-01 00:00:29.999'", "'1900-01-01 00:00:30'", "'2024-02-29 12:34:56'",
		"'2024-02-29 12:34:29.998'", "'2024-02-29 12:34:29.999'", "'2024-02-29 12:34:29.999999'", "'2024-02-29 12:34:29.9985'", "'2024-02-29 12:34:29.998333'", "'2024-02-29 12:34:29.998334'", "'2024-02-29 12:34:30'", "'2024-02-29 12:35:30'", "'2024-02-29 23:59:30'", "'2024-12-31 23:59:59.999999'",
		"'1960-02-29 12:34:29.999'", "'1960-02-29 12:34:30'", "'2079-06-06 23:59:00'", "'2079-06-06 23:59:29.499999'", "'2079-06-06 23:59:29.5'", "'2079-06-06 23:59:29.998'", "'2079-06-06 23:59:29.999'", "'2079-06-06 23:59:29.999999'",
		"'2079-06-06 23:59:30'", "'2079-06-07 00:00:00'", "'1899-12-31 23:59:59.999999'", "'1899-12-31 23:59:30'", "'1899-12-31 23:59:29'", "'1899-12-31 00:00:00'", "'0001-01-01 00:00:00'", "'9999-12-31 00:00:00'", "'infinity'", "'-infinity'"))
	for n := 0; n <= 7; n++ {
		add(fmt.Sprintf("time(%d)", n), "TIME", v("'00:00:00'", "'00:00:00.000001'", "'12:34:56.123456'", "'12:34:56.5'", "'12:34:57.5'", "'12:34:56.499999'", "'12:34:56.05'", "'12:34:56.15'",
			"'12:34:56.005'", "'12:34:56.015'", "'12:34:56.0005'", "'12:34:56.0015'", "'12:34:56.00005'", "'12:34:56.00015'", "'12:34:56.000005'", "'12:34:56.000015'",
			"'23:59:59'", "'23:59:59.4'", "'23:59:59.5'", "'23:59:59.95'", "'23:59:59.995'", "'23:59:59.9995'", "'23:59:59.99995'", "'23:59:59.999995'", "'23:59:59.999999'",
			"'24:00:00'"))
	}
	add("datetimeoffset(6)", "TIMESTAMPTZ", v("'0001-01-01 00:00:00+00'", "'1969-12-31 23:59:59.999999+00'", "'1970-01-01 00:00:00+00'", "'2024-02-29 12:34:56.123456+00'",
		"'2024-02-29 12:34:56.123456+05:30'", "'2024-02-29 23:30:00-08:00'", "'9999-12-31 23:59:59.999999+00'",
		"'0001-01-01 00:00:00+00'::TIMESTAMPTZ - INTERVAL 1 MICROSECOND", "'10000-01-01 00:00:00+00'", "'infinity'", "'-infinity'"))
	add("uniqueidentifier", "UUID", v("'00000000-0000-0000-0000-000000000000'", "'ffffffff-ffff-ffff-ffff-ffffffffffff'", "'00112233-4455-6677-8899-aabbccddeeff'",
		"'80000000-0000-0000-0000-000000000000'", "'7fffffff-ffff-ffff-ffff-ffffffffffff'", "'00000000-0000-0000-0000-000000000001'", "'01000000-0000-0000-0000-000000000000'"))

	rep := func(s string, n int) string { return fmt.Sprintf("repeat(%s, %d)", quoted(s), n) }
	long := v(rep("x", 4001), rep("é", 8001), rep("日本", 50000), rep("😀", 40000), rep("abcdefghij", 300000))
	add("nvarchar(40)", "VARCHAR", textValues(), v(rep("x", 40), rep("é", 40), rep("😀", 20), rep("x", 41), rep("😀", 21), rep("x", 5000), rep("x", 40000)))
	add("nvarchar(4000)", "VARCHAR", textValues(), v(rep("x", 4000), rep("日", 4000), rep("😀", 2000), rep("x", 4001), rep("😀", 2001)))
	add("nvarchar(max)", "VARCHAR", textValues(), long)
	add("nchar(10)", "VARCHAR", textValues()[:11], v(rep("x", 10), rep("😀", 5), rep("x", 11), rep("😀", 6)))

	// char and varchar: a single-byte code page, the old SQL collation of
	// the same code page, two more single-byte ones, two double-byte ones
	// and a UTF-8 collation.
	for _, c := range []struct {
		collation string
		wide      string // a character that takes two or more bytes in the code page, if it has one
	}{
		{"Latin1_General_CI_AS", ""},
		{"SQL_Latin1_General_CP1_CI_AS", ""},
		{"Cyrillic_General_CI_AS", ""},
		{"Thai_CI_AS", ""},
		{"Japanese_CI_AS", "日"},
		{"Chinese_PRC_CI_AS", "日"},
		{utf8Collation, "é"},
	} {
		var wide40, wideMax []string
		if c.wide != "" {
			// Within the bound in characters and over it in bytes: the
			// check counts characters.
			wide40 = v(rep(c.wide, 20), rep(c.wide, 21), rep(c.wide, 40))
			wideMax = v(rep(c.wide, 4000), rep(c.wide, 4001), rep(c.wide, 8000))
		}
		with := func(typ string, values ...[]string) { add(typ+" COLLATE "+c.collation, "VARCHAR", values...) }
		with("varchar(40)", textValues(), v(rep("x", 40)), wide40, v(rep("x", 41), rep("x", 5000), rep("x", 70000)))
		with("char(10)", textValues()[:11], v(rep("x", 10), rep("x", 11)))
		with("varchar(8000)", textValues()[:11], v(rep("x", 4000), rep("x", 4001), rep("x", 8000)), wideMax, v(rep("x", 8001)))
		with("varchar(max)", textValues(), long)
	}

	blob := func(hex string) string { return "from_hex('" + hex + "')" }
	add("binary(8)", "BLOB", v(blob(""), blob("00"), blob("FF00AB"), blob("0102030405060708"), blob("0000000000000000"), blob("010203040506070809")))
	add("varbinary(16)", "BLOB", v(blob(""), blob("00"), blob("FF00AB"), blob("000102030405060708090A0B0C0D0E0F"), blob("000102030405060708090A0B0C0D0E0F10")))
	add("varbinary(8000)", "BLOB", v(blob(""), blob("00"), "repeat('x', 8000)::BLOB", "repeat('x', 8001)::BLOB", "repeat('x', 70000)::BLOB"))
	add("varbinary(max)", "BLOB", v(blob(""), blob("00"), blob("FF00AB"), "repeat('x', 8001)::BLOB", "repeat('abcdefghij', 300000)::BLOB"))
	return cases
}

// utf8Collation is the UTF-8 collation of the cases. SQL Server 2017 has none.
const utf8Collation = "Latin1_General_100_CI_AS_SC_UTF8"

// What becomes of a cell that did not land.
const (
	// refused: the copy failed and the table holds nothing of the cell.
	refused = "refused"
	// unheld: DuckDB cannot hold the value, so no extract can.
	unheld = "DuckDB cannot hold it"
)

// cellRun is one case with its column nullable or NOT NULL, as the record of
// what the mssql extension landed has it: testdata/cells.jsonl, a line a run.
type cellRun struct {
	Column  string `json:"column"`
	NotNull bool   `json:"not_null"`
	// Sent are the values, as DuckDB expressions, the last a NULL.
	Sent []string `json:"sent"`
	// Check is, for each value, the test of the check before writing that
	// rejects it; empty for a value the check lets through.
	Check []string `json:"check_rejects"`
	// Extension is, for each value, what the mssql extension v0.3.0 landed
	// on SQL Server 2019, driven as scoot drives it: the cell's bytes in hex
	// (a long one's length and hash), NULL, or that the load was refused.
	Extension []string `json:"extension_landed"`
	// EncoderRefuses are the values the extension landed and the encoder's
	// copy is refused for, by the encoder or by the server.
	EncoderRefuses []int `json:"encoder_refused,omitempty"`
}

func (r cellRun) name() string {
	if r.NotNull {
		return r.Column + " NOT NULL"
	}
	return r.Column
}

const cellsFile = "testdata/cells.jsonl"

// recordCells, when set to 1, makes the test of the extension write
// testdata/cells.jsonl from what the extension lands, and not compare with
// it. It can only be done while scoot still loads the mssql extension.
const recordCells = "SCOOT_RECORD_ENCODER_CELLS"

func readCells(t *testing.T) map[string]cellRun {
	t.Helper()
	f, err := os.Open(filepath.FromSlash(cellsFile))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]cellRun{}
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<24)
	for lines.Scan() {
		var r cellRun
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		out[r.name()] = r
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// target is the SQL Server a test loads into: 2019 or 2017.
type target struct {
	schema string
	exec   func(tsql string)
	query  func(tsql string) [][]any
	conn   func() *sql.Conn
	// utf8 says the server has UTF-8 collations.
	utf8 bool
}

func target2019(f *testdb.Fixture) *target {
	return &target{schema: f.Schema, exec: f.Exec, query: f.Query, conn: f.Conn, utf8: true}
}

func target2017(f *testdb.Fixture) *target {
	old := f.SQLServer2017()
	return &target{schema: f.Schema, exec: old.Exec, query: old.Query, conn: old.Conn}
}

func (tg *target) table(name string) string { return "[" + tg.schema + "].[" + name + "]" }

func cellText(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}

// copyRows sends the rows of a DuckDB query into a table by the encoder, as
// one atomic copy on a connection of its own, declared and asked for as the
// spec says the load does (#209, change 7).
func (tg *target) copyRows(db *sql.DB, table string, names []string, query string) error {
	// Which columns have a UTF-8 collation is the caller's to say.
	utf8 := map[string]bool{}
	for _, row := range tg.query("SELECT name FROM sys.columns WHERE object_id = OBJECT_ID(N'" + table + "') AND collation_name LIKE '%[_]UTF8'") {
		utf8[cellText(row[0])] = true
	}
	conn := tg.conn()
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		b := dc.(*mssqldb.Conn).CreateBulkContext(context.Background(), table, names)
		b.Options = mssqldb.BulkOptions{Tablock: true, KeepNulls: true, CheckConstraints: true, FireTriggers: true}
		var own []encoder.Column
		_, err := b.StartEncoded(func(c *mssqldb.EncodedColumn) {
			col := encoder.Column{Name: c.Name, TypeID: c.TypeID, Size: c.Size, Prec: c.Prec, Scale: c.Scale, UTF8: utf8[c.Name]}
			own = append(own, col)
			wire := encoder.Wire(col)
			c.TypeID, c.Size, c.Prec, c.Scale = wire.TypeID, wire.Size, wire.Prec, wire.Scale
		})
		if err != nil {
			return err
		}
		sent, err := encodeQuery(db, own, query, b.WriteEncoded)
		if err != nil {
			// A copy given up: ending it would commit what was sent, so the
			// connection goes.
			return errors.Join(err, driver.ErrBadConn)
		}
		n, err := b.Done()
		if err == nil && n != sent {
			err = fmt.Errorf("%d rows were sent and the server counted %d", sent, n)
		}
		return err
	})
}

// landedBytes prints a cell's own bytes, so nothing between the server and
// the test can round them: a long one as its length and hash.
const landedBytes = `CASE WHEN v IS NULL THEN 'NULL' WHEN DATALENGTH(v) <= 64 THEN CONVERT(varchar(200), CAST(v AS varbinary(64)), 2)
	ELSE CAST(DATALENGTH(v) AS varchar(20)) + ' bytes, sha256 ' + CONVERT(varchar(64), HASHBYTES('SHA2_256', CAST(v AS varbinary(max))), 2) END`

// cells is every cell of the list on one server.
type cells struct {
	tg   *target
	db   *sql.DB
	runs []*stagedRun
}

type stagedRun struct {
	cellRun
	n int
	// held says DuckDB holds the value: the others are never sent.
	held []bool
}

func (r *stagedRun) stage() string { return fmt.Sprintf("cells_%d", r.n) }

// stageCells makes, for every case the server can hold, its table on the
// server and its values in DuckDB, and runs the check before writing's own
// tests over them.
func stageCells(t *testing.T, tg *target, db *sql.DB) *cells {
	t.Helper()
	c := &cells{tg: tg, db: db}
	for _, cc := range cellCases() {
		if strings.Contains(cc.column, "_UTF8") && !tg.utf8 {
			continue
		}
		for _, notNull := range []bool{false, true} {
			r := &stagedRun{cellRun: cellRun{Column: cc.column, NotNull: notNull, Sent: append(slices.Clone(cc.values), "NULL")}, n: len(c.runs)}
			c.runs = append(c.runs, r)
			null := "NULL"
			if notNull {
				null = "NOT NULL"
			}
			tg.exec(fmt.Sprintf("CREATE TABLE %s (id int NOT NULL, v %s %s)", tg.table(r.stage()), cc.column, null))
			if _, err := db.Exec(fmt.Sprintf("CREATE TABLE %s (id INTEGER, v %s)", r.stage(), cc.duck)); err != nil {
				t.Fatal(err)
			}
			r.held, r.Check = make([]bool, len(r.Sent)), make([]string, len(r.Sent))
			row := func(id int) string { return fmt.Sprintf("(%d, CAST(%s AS %s))", id, r.Sent[id], cc.duck) }
			rows := make([]string, len(r.Sent))
			for id := range r.Sent {
				rows[id], r.held[id] = row(id), true
			}
			// All at once; a value at a time only when DuckDB cannot hold one.
			if _, err := db.Exec("INSERT INTO " + r.stage() + " VALUES " + strings.Join(rows, ", ")); err != nil {
				for id := range r.Sent {
					_, err := db.Exec("INSERT INTO " + r.stage() + " VALUES " + row(id))
					r.held[id] = err == nil
				}
			}
			// The check before writing's own tests of the column, as the
			// definition gives them.
			typ, _, _ := strings.Cut(cc.column, " COLLATE ")
			def := definition.Definition{Columns: []definition.Column{{Name: "v", Type: typ, Nullable: !notNull}}}
			for _, check := range def.Checks(nil) {
				rows, err := db.Query(fmt.Sprintf("SELECT id FROM %s WHERE %s", r.stage(), check.Offends))
				if err != nil {
					t.Fatalf("%s: %s: %v", r.name(), check.Offends, err)
				}
				for rows.Next() {
					var id int
					if err := rows.Scan(&id); err != nil {
						t.Fatal(err)
					}
					if r.Check[id] == "" {
						r.Check[id] = string(check.Kind)
					}
				}
				if err := rows.Err(); err != nil {
					t.Fatal(err)
				}
				rows.Close()
			}
		}
	}
	return c
}

// land sends every cell of a run by load and returns what became of each.
// The values the check lets through go as one copy; if that fails, and for
// the values the check rejects, a copy a value, so that what becomes of each
// is known.
func (c *cells) land(t *testing.T, r *stagedRun, load func(query string, rows int64) error) []string {
	t.Helper()
	query := func(ids ...int) string {
		list := make([]string, len(ids))
		for i, id := range ids {
			list[i] = fmt.Sprint(id)
		}
		return fmt.Sprintf("SELECT id, v FROM %s WHERE id IN (%s) ORDER BY id", r.stage(), strings.Join(list, ", "))
	}
	var clean, alone []int
	for id := range r.Sent {
		switch {
		case !r.held[id]:
		case r.Check[id] != "":
			alone = append(alone, id)
		default:
			clean = append(clean, id)
		}
	}
	failed := map[int]error{}
	if len(clean) > 0 {
		if err := load(query(clean...), int64(len(clean))); err != nil {
			c.tg.exec("TRUNCATE TABLE " + c.tg.table(r.stage()))
			alone = append(clean, alone...)
		}
	}
	for _, id := range alone {
		if err := load(query(id), 1); err != nil {
			failed[id] = err
		}
	}
	landed := map[int]string{}
	for _, row := range c.tg.query(fmt.Sprintf("SELECT id, %s FROM %s", landedBytes, c.tg.table(r.stage()))) {
		id := int(row[0].(int64))
		if _, twice := landed[id]; twice {
			t.Errorf("%s: %s landed twice", r.name(), r.Sent[id])
		}
		landed[id] = cellText(row[1])
	}
	out := make([]string, len(r.Sent))
	for id := range r.Sent {
		bytes, ok := landed[id]
		switch {
		case !r.held[id]:
			out[id] = unheld
		case ok && failed[id] != nil:
			t.Errorf("%s: %s landed as %s and its load failed: %v", r.name(), r.Sent[id], bytes, failed[id])
		case ok:
			out[id] = bytes
		case failed[id] == nil:
			t.Errorf("%s: %s did not land and no load failed", r.name(), r.Sent[id])
		default:
			out[id] = refused
		}
	}
	return out
}

// each runs do for every run, several at a time: a copy is mostly waiting for
// the server. A fixture that fails the test ends the goroutine it is called
// on, and the runs left to that one are done by the others.
func (c *cells) each(do func(r *stagedRun)) {
	var wg sync.WaitGroup
	next := make(chan *stagedRun, len(c.runs))
	for _, r := range c.runs {
		next <- r
	}
	close(next)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range next {
				do(r)
			}
		}()
	}
	wg.Wait()
}

// landByEncoder is what becomes of every cell of a run sent by the encoder.
func (c *cells) landByEncoder(t *testing.T, r *stagedRun) []string {
	t.Helper()
	return c.land(t, r, func(query string, _ int64) error {
		return c.tg.copyRows(c.db, c.tg.table(r.stage()), []string{"id", "v"}, query)
	})
}

// The required test that holds the check before writing and the encoder
// together (Go drivers spec #209, change 7; decided on #194), and the one
// that the encoder lands what the mssql extension landed:
//
//   - every value the check rejects, handed straight to the encoder, is
//     refused by the encoder or the server and never lands as something
//     else;
//   - every value the check lets through lands byte for byte as the
//     extension's, or the encoder's copy is refused: never another value.
//
// What the extension landed is the record in testdata/cells.jsonl.
func TestEveryCellLandsAsTheExtensionsOrIsRefused(t *testing.T) {
	t.Parallel()
	for name, server := range map[string]func(*testdb.Fixture) *target{"SQL Server 2019": target2019, "SQL Server 2017": target2017} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tg := server(testdb.New(t))
			record := readCells(t)
			c := stageCells(t, tg, openDuck(t))
			if tg.utf8 && len(c.runs) != len(record) {
				t.Errorf("the cell list has %d runs and the record %d: record it again (%s=1)", len(c.runs), len(record), recordCells)
			}
			var cellCount, rejected atomic.Int64
			c.each(func(r *stagedRun) {
				want, ok := record[r.name()]
				if !ok || !slices.Equal(want.Sent, r.Sent) {
					t.Errorf("%s: the record does not have these values: record it again (%s=1)", r.name(), recordCells)
					return
				}
				if !slices.Equal(want.Check, r.Check) {
					t.Errorf("%s: the check before writing rejects\n%q, and when the cells were recorded it rejected\n%q", r.name(), r.Check, want.Check)
				}
				got := c.landByEncoder(t, r)
				for id, sent := range r.Sent {
					cellCount.Add(1)
					wants := want.Extension[id]
					if slices.Contains(want.EncoderRefuses, id) {
						wants = refused
					}
					if got[id] != wants {
						t.Errorf("%s: %s lands as %s, want %s (the extension: %s)", r.name(), sent, got[id], wants, want.Extension[id])
					}
					if r.Check[id] == "" {
						continue
					}
					rejected.Add(1)
					// A value the check rejects lands only where #194 says
					// it may: a datetime or smalldatetime that the server
					// rounds into the type's range, the same value on both
					// paths. It stays rejected.
					if got[id] != refused && !(r.Check[id] == string(definition.CheckRange) && (r.Column == "datetime" || r.Column == "smalldatetime")) {
						t.Errorf("%s: the check rejects %s (%s) and the encoder landed it as %s", r.name(), sent, r.Check[id], got[id])
					}
				}
			})
			t.Logf("%d cells, %d of them rejected by the check before writing", cellCount.Load(), rejected.Load())
			if rejected.Load() < 300 {
				t.Errorf("the check rejects %d of the cells; the list holds more than 300 it rejects", rejected.Load())
			}
		})
	}
}

// What the record itself says: wherever the encoder's path and the extension
// part, the encoder's is refused, and for a value the check lets through
// only in the class the spec names (the extension cut a value over its
// column's bytes in a UTF-8 collation, with no error; the server refuses it
// under the encoder).
func TestTheRecordedCellsPartOnlyWhereTheEncodersCopyIsRefused(t *testing.T) {
	t.Parallel()
	var through, same, bothRefused, onlyEncoderRefused int
	for _, r := range readCells(t) {
		if len(r.Check) != len(r.Sent) || len(r.Extension) != len(r.Sent) {
			t.Fatalf("%s: the record is uneven", r.name())
		}
		for _, id := range r.EncoderRefuses {
			if r.Extension[id] == refused || r.Extension[id] == unheld {
				t.Errorf("%s: %s is marked as refused only for the encoder, and the extension's is %s", r.name(), r.Sent[id], r.Extension[id])
			}
			if r.Check[id] == "" && !strings.Contains(r.Column, "_UTF8") {
				t.Errorf("%s: the check lets %s through, the extension landed it and the encoder's copy is refused", r.name(), r.Sent[id])
			}
		}
		for id := range r.Sent {
			switch {
			case r.Check[id] != "" || r.Extension[id] == unheld:
			case slices.Contains(r.EncoderRefuses, id):
				through, onlyEncoderRefused = through+1, onlyEncoderRefused+1
			case r.Extension[id] == refused:
				through, bothRefused = through+1, bothRefused+1
			default:
				through, same = through+1, same+1
			}
		}
	}
	t.Logf("of %d cells the check lets through, %d land as the extension's, both paths refuse %d and only the encoder's is refused for %d", through, same, bothRefused, onlyEncoderRefused)
	if same < 2500 {
		t.Errorf("%d cells land as the extension's; the list holds more than 2,500 that do", same)
	}
}

// extensionServer is scoot's own way to SQL Server 2019 while it is still
// the mssql extension, on a DuckDB of the test's own.
func extensionServer(t *testing.T) (*duck.DB, *mssql.Server) {
	t.Helper()
	ctx := context.Background()
	dir, _ := testdb.ExtensionDir()
	ext, ok := engine.LockedExtension("mssql")
	if !ok {
		t.Fatal("the mssql extension is not in the lock")
	}
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{ext}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.ExecContext(ctx, "SET GLOBAL threads = 1; SET GLOBAL TimeZone = 'UTC'"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := testdb.MSSQL(testdb.Database())
	srv, err := mssql.Connect(ctx, db, "cells", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return db, srv
}

// TO DELETE with the mssql extension (the SQL Server load cutover, #224):
// it holds the record of testdata/cells.jsonl to what the extension lands
// for as long as there is an extension to ask. With SCOOT_RECORD_ENCODER_CELLS=1
// it writes the record instead.
func TestTheExtensionLandsTheRecordedCells(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	db, srv := extensionServer(t)
	tg := target2019(f)
	c := stageCells(t, tg, db.DB)
	if err := srv.InvalidateCache(ctx); err != nil {
		t.Fatal(err)
	}
	byExtension := func(r *stagedRun) []string {
		return c.land(t, r, func(query string, rows int64) error {
			// The extension will not send one row by its bulk path, so scoot
			// writes a single row twice and deletes one of the two. Its own
			// deletion is for a table that was empty; this one is not.
			single := rows == 1
			if single {
				query, rows = "SELECT q.* FROM ("+query+") AS q, range(2)", 2
			}
			_, err := srv.BulkInsert(ctx, testdb.Database(), f.Schema, r.stage(), []string{"id", "v"}, query, rows)
			if err == nil && single {
				tg.exec("DELETE TOP (1) FROM " + tg.table(r.stage()) + " WHERE id = (SELECT id FROM " + tg.table(r.stage()) + " GROUP BY id HAVING COUNT(*) = 2)")
			}
			return err
		})
	}
	if os.Getenv(recordCells) == "1" {
		out, err := os.Create(filepath.FromSlash(cellsFile))
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		c.each(func(r *stagedRun) {
			r.Extension = byExtension(r)
			tg.exec("TRUNCATE TABLE " + tg.table(r.stage()))
			for id, got := range c.landByEncoder(t, r) {
				switch got {
				case r.Extension[id]:
				case refused:
					r.EncoderRefuses = append(r.EncoderRefuses, id)
				default:
					t.Errorf("%s: %s lands as %s by the encoder and as %s by the extension", r.name(), r.Sent[id], got, r.Extension[id])
				}
			}
		})
		for _, r := range c.runs {
			if err := enc.Encode(r.cellRun); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	record := readCells(t)
	c.each(func(r *stagedRun) {
		want, ok := record[r.name()]
		if !ok || !slices.Equal(want.Sent, r.Sent) {
			t.Errorf("%s: the record does not have these values: record it again (%s=1)", r.name(), recordCells)
			return
		}
		got := byExtension(r)
		for id := range got {
			if got[id] != want.Extension[id] {
				t.Errorf("%s: the extension lands %s as %s, and the record says %s", r.name(), r.Sent[id], got[id], want.Extension[id])
			}
		}
	})
}
