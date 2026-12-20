package ssas_test

// The seam: a statement sent to the fake server and staged into a DuckDB
// table, read back with SQL (SSAS spec #123, sections 8 and 10).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const statement = "EVALUATE t"

// config is how to reach the fake as the account it knows, written as a
// source file writes it.
func config(srv *xmlatest.Server) ssas.Config {
	return ssas.Config{
		Host: srv.Host(), Port: srv.Port(), Database: "Sales",
		User: xmlatest.Domain + `\` + xmlatest.User, Password: xmlatest.Password,
	}
}

// serve starts a fake that answers the statement with the document.
func serve(t *testing.T, document string) *xmlatest.Server {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(statement, document)
	return srv
}

func open(t *testing.T, srv *xmlatest.Server) *ssas.Connection {
	t.Helper()
	conn, err := ssas.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(conn.Close)
	return conn
}

func duckDB(t *testing.T) *duck.DB {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// empty is a cell that holds the empty string.
const empty = "''"

// row writes one row of a rowset: each given cell under its field's element.
// A cell given as "" is left out, which is how a blank arrives.
func row(fields []xmlatest.Field, cells ...string) string {
	var b strings.Builder
	for i, cell := range cells {
		name := xmlatest.ElementName(fields[i].Name)
		switch cell {
		case "":
		case empty:
			b.WriteString("<" + name + "/>")
		default:
			b.WriteString("<" + name + ">" + cell + "</" + name + ">")
		}
	}
	return b.String()
}

// query sends the statement on a new connection and returns it at its schema
// block.
func query(t *testing.T, srv *xmlatest.Server) *ssas.Statement {
	t.Helper()
	st, err := open(t, srv).Query(context.Background(), statement, time.Hour)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	return st
}

// serverNames are the statement's columns under the names the server gave.
func serverNames(st *ssas.Statement) []string {
	return source.Names(st.Columns())
}

// stage stages the document's rows into a new table of a new DuckDB.
func stage(t *testing.T, document string) (*duck.DB, int64, error) {
	t.Helper()
	db := duckDB(t)
	st := query(t, serve(t, document))
	n, err := st.Stage(context.Background(), db, "extract", ssas.Staging{Names: serverNames(st)})
	return db, n, err
}

// table reads a query's rows, every value as DuckDB prints it and a NULL as
// "NULL".
func table(t *testing.T, db *duck.DB, query string) [][]string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		line := make([]string, len(cols))
		for i, v := range vals {
			line[i] = "NULL"
			if v != nil {
				line[i] = fmt.Sprint(v)
			}
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// printed selects every column of the extract as text, in the order of a
// leading id column.
func printed(t *testing.T, db *duck.DB) [][]string {
	t.Helper()
	return table(t, db, "SELECT CAST(COLUMNS(*) AS VARCHAR) FROM extract ORDER BY 1")
}

var everyType = []xmlatest.Field{
	{Name: "t[id]", Type: "xsd:long"},
	{Name: "t[small]", Type: "xsd:int"},
	{Name: "t[ratio]", Type: "xsd:double"},
	{Name: "t[single]", Type: "xsd:float"},
	{Name: "t[amount]", Type: "xsd:decimal"},
	{Name: "t[name]", Type: "xsd:string"},
	{Name: "t[at]", Type: "xsd:dateTime"},
	{Name: "t[ok]", Type: "xsd:boolean"},
}

// The tracer: the extract table's columns come from the schema block, each
// declared type as the DuckDB type of the spec's table, in schema order, and
// every value arrives as the server printed it.
func TestAStatementIsStagedWithTheDuckDBTypeOfEachDeclaredType(t *testing.T) {
	db, n, err := stage(t, xmlatest.Rowset(everyType,
		row(everyType, "1", "-7", "1.E-1", "2.5", "1234.5678", "héllo &lt;&amp;&gt; 日本", "2024-02-29T13:14:15.123", "true"),
		row(everyType, "2"),
		row(everyType, "9007199254740993", "0", "-1.5E300", "0", "-0.0001", empty, "1899-12-31T00:00:00", "false"),
	))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if n != 3 {
		t.Errorf("Stage read %d rows, want 3", n)
	}

	wantTypes := [][]string{
		{"t[id]", "BIGINT"}, {"t[small]", "BIGINT"}, {"t[ratio]", "DOUBLE"}, {"t[single]", "DOUBLE"},
		{"t[amount]", "DECIMAL(19,4)"}, {"t[name]", "VARCHAR"}, {"t[at]", "TIMESTAMP"}, {"t[ok]", "BOOLEAN"},
	}
	if got := table(t, db, "SELECT column_name, column_type FROM (DESCRIBE extract)"); !reflect.DeepEqual(got, wantTypes) {
		t.Errorf("the extract table's columns:\n got %v\nwant %v", got, wantTypes)
	}
	want := [][]string{
		{"1", "-7", "0.1", "2.5", "1234.5678", "héllo <&> 日本", "2024-02-29 13:14:15.123", "true"},
		{"2", "NULL", "NULL", "NULL", "NULL", "NULL", "NULL", "NULL"},
		{"9007199254740993", "0", "-1.5e+300", "0.0", "-0.0001", "", "1899-12-31 00:00:00", "false"},
	}
	if got := printed(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("the extract table's rows:\n got %v\nwant %v", got, want)
	}
}

// The extract table's columns have the names Stage is given, and an error
// names a column by them; a name too few or too many stages nothing.
func TestAStatementIsStagedUnderTheNamesGiven(t *testing.T) {
	ctx, db := context.Background(), duckDB(t)
	good := xmlatest.Rowset(amounts, row(amounts, "1", "2.5"))
	if n, err := query(t, serve(t, good)).Stage(ctx, db, "extract", ssas.Staging{Names: []string{"Id", "Total [net]"}}); n != 1 || err != nil {
		t.Fatalf("Stage: %d, %v", n, err)
	}
	got := table(t, db, `SELECT CAST("Id" AS VARCHAR), CAST("Total [net]" AS VARCHAR) FROM extract`)
	if want := [][]string{{"1", "2.5000"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the extract table's rows: got %v, want %v", got, want)
	}

	long := xmlatest.Rowset(amounts, row(amounts, "1", "0.12345"))
	_, err := query(t, serve(t, long)).Stage(ctx, db, "long", ssas.Staging{Names: []string{"Id", "Total"}})
	if err == nil || !strings.Contains(err.Error(), "column Total") {
		t.Errorf("got %v, want an error naming column Total", err)
	}
	if _, err := query(t, serve(t, good)).Stage(ctx, db, "short", ssas.Staging{Names: []string{"Id"}}); err == nil {
		t.Error("two columns were staged under one name")
	}
}

var amounts = []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "Sales[Amount]", Type: "xsd:decimal"}}

// A decimal is read from its printed text into DECIMAL(19,4) exactly: the
// values here are ones no double holds.
func TestADecimalIsStagedExactlyWithoutPassingThroughADouble(t *testing.T) {
	printed := []string{
		"0.1", "-0.0001", "1234.5678", "7", "-7.", ".5", "+12.50", "1.50000000", "0", "-0.00000",
		// The largest Tabular fixed decimal, which is the largest 64-bit
		// count of ten-thousandths, and the widest DECIMAL(19,4).
		"922337203685477.5807", "-922337203685477.5808", "999999999999999.9999", "-999999999999999.9999",
		"000000000000000000001.25",
	}
	want := []string{
		"0.1000", "-0.0001", "1234.5678", "7.0000", "-7.0000", "0.5000", "12.5000", "1.5000", "0.0000", "0.0000",
		"922337203685477.5807", "-922337203685477.5808", "999999999999999.9999", "-999999999999999.9999",
		"1.2500",
	}
	var rows []string
	for i, text := range printed {
		rows = append(rows, row(amounts, fmt.Sprint(i), text))
	}
	db, _, err := stage(t, xmlatest.Rowset(amounts, rows...))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	got := table(t, db, `SELECT CAST("Sales[Amount]" AS VARCHAR) FROM extract ORDER BY "t[id]"`)
	for i, w := range want {
		if got[i][0] != w {
			t.Errorf("%s was staged as %s, want %s", printed[i], got[i][0], w)
		}
	}
}

// tables are the tables of a DuckDB.
func tables(t *testing.T, db *duck.DB) []string {
	t.Helper()
	var names []string
	for _, line := range table(t, db, "SELECT table_name FROM duckdb_tables()") {
		names = append(names, line[0])
	}
	return names
}

// A value that decimal(19,4) does not hold exactly fails the read, naming
// the column and not the value. It is not rounded, and nothing is staged.
func TestADecimalThatDoesNotFitFailsTheReadNamingTheColumn(t *testing.T) {
	for printed, says := range map[string]string{
		"1.23456":              "more than four decimal places",
		"-0.00001":             "more than four decimal places",
		"1234567890123456.5":   "more than fifteen digits",
		"99999999999999999999": "more than fifteen digits",
	} {
		t.Run(printed, func(t *testing.T) {
			db, _, err := stage(t, xmlatest.Rowset(amounts, row(amounts, "1", "1.5"), row(amounts, "2", printed)))
			if err == nil {
				t.Fatalf("Stage read the value: %v", table(t, db, "SELECT * FROM extract"))
			}
			for _, text := range []string{"Sales[Amount]", says} {
				if !strings.Contains(err.Error(), text) {
					t.Errorf("the error does not say %q: %v", text, err)
				}
			}
			if strings.Contains(err.Error(), printed) {
				t.Errorf("the error holds the value: %v", err)
			}
			if got := tables(t, db); len(got) != 0 {
				t.Errorf("the failed statement left %v", got)
			}
		})
	}
}

// INF and NaN are staged as DuckDB's own: what becomes of them is the check
// stage's to say.
func TestInfinityAndNaNAreStagedAsDuckDBs(t *testing.T) {
	fields := []xmlatest.Field{{Name: "id", Type: "xsd:long"}, {Name: "ratio", Type: "xsd:double"}}
	db, _, err := stage(t, xmlatest.Rowset(fields, row(fields, "1", "INF"), row(fields, "2", "-INF"), row(fields, "3", "NaN")))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	want := [][]string{{"1", "true", "false", "false"}, {"2", "true", "true", "false"}, {"3", "false", "false", "true"}}
	if got := table(t, db, "SELECT id, isinf(ratio), ratio < 0, isnan(ratio) FROM extract ORDER BY id"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

var ids = []xmlatest.Field{{Name: "id", Type: "xsd:long"}}

// manyRows is a rowset of n rows of one integer column.
func manyRows(n int) string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = row(ids, fmt.Sprint(i))
	}
	return xmlatest.Rowset(ids, rows...)
}

// Rows cross in batches of one DuckDB vector, however many there are: none
// is lost or repeated at a batch's edge.
func TestEveryRowOfALongResultIsStagedOnce(t *testing.T) {
	for _, n := range []int{0, 1, 2047, 2048, 2049, 4096, 50_000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			db, read, err := stage(t, manyRows(n))
			if err != nil {
				t.Fatalf("Stage: %v", err)
			}
			if read != int64(n) {
				t.Errorf("Stage read %d rows, want %d", read, n)
			}
			want := [][]string{{fmt.Sprint(n), fmt.Sprint(n), "NULL"}}
			if n > 0 {
				want[0][2] = fmt.Sprint(n * (n - 1) / 2)
			}
			if got := table(t, db, "SELECT count(*), count(DISTINCT id), sum(id) FROM extract"); !reflect.DeepEqual(got, want) {
				t.Errorf("count, distinct and sum: got %v, want %v", got, want)
			}
		})
	}
}

// A statement that ends in error fails its DuckDB statement, which leaves
// none of its rows, wherever the error falls: part-way through, or after the
// last row.
func TestAStatementThatEndsInErrorLeavesNoTable(t *testing.T) {
	whole := manyRows(5000)
	for name, document := range map[string]string{
		"an error after the last row": strings.Replace(whole, "</root>",
			`<Exception xmlns="urn:schemas-microsoft-com:xml-analysis:exception"/></root>`, 1),
		"a reply that stops part-way":    whole[:strings.Index(whole, "<row><id>4000</id>")],
		"a value that is not its type":   strings.Replace(whole, "<id>4999</id>", "<id>many</id>", 1),
		"an error after no row":          strings.Replace(manyRows(0), "</root>", `<Exception/></root>`, 1),
		"an error after one whole batch": strings.Replace(manyRows(2048), "</root>", `<Exception/></root>`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			db, n, err := stage(t, document)
			if err == nil {
				t.Fatalf("Stage read %d rows and reported no error", n)
			}
			var xe *xmla.Error
			if !errors.As(err, &xe) {
				t.Errorf("the error is not the XMLA client's: %T %v", err, err)
			}
			if got := tables(t, db); len(got) != 0 {
				t.Errorf("the failed statement left %v", got)
			}
		})
	}
}

// A statement the server refuses before any schema block has no rows to
// stage: Query fails, and there is no statement to start a DuckDB one from.
func TestAStatementRefusedBeforeItsSchemaBlockFailsQuery(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	st, err := open(t, srv).Query(context.Background(), "EVALUATE nothing", time.Hour)
	if err == nil {
		st.Close()
		t.Fatal("Query returned a statement")
	}
	var xe *xmla.Error
	if !errors.As(err, &xe) || xe.Kind != xmla.Statement {
		t.Errorf("the error is not a statement error of the XMLA client's: %T %v", err, err)
	}
}

// The table function is the engine's own. SQL that names it, with an
// argument or without, is refused, also on a DuckDB that has staged a
// statement through it.
func TestNothingButStageCanCallTheTableFunction(t *testing.T) {
	db, _, err := stage(t, manyRows(3))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	for _, sql := range []string{
		"SELECT * FROM scoot_ssas_rows()",
		"SELECT * FROM scoot_ssas_rows('')",
		"SELECT * FROM scoot_ssas_rows('00000000000000000000000000000000')",
		"SELECT * FROM scoot_ssas_rows(NULL)",
		"CREATE TABLE mine AS SELECT * FROM scoot_ssas_rows('extract')",
	} {
		rows, err := db.QueryContext(context.Background(), sql)
		if err == nil {
			rows.Close()
			t.Errorf("%s ran", sql)
		}
	}
	if got := tables(t, db); !reflect.DeepEqual(got, []string{"extract"}) {
		t.Errorf("the tables are %v, want only the extract", got)
	}
}

// A statement's rows are staged once, and a connection takes its next
// statement when the one before was read to its end.
func TestAConnectionRunsOneStatementAfterAnother(t *testing.T) {
	srv := serve(t, manyRows(3))
	srv.Reply("EVALUATE u", manyRows(5))
	conn, db, ctx := open(t, srv), duckDB(t), context.Background()

	first, err := conn.Query(ctx, statement, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Query(ctx, "EVALUATE u", time.Hour); err == nil {
		t.Error("a second statement was sent while the first was open")
	}
	if n, err := first.Stage(ctx, db, "first", ssas.Staging{Names: serverNames(first)}); n != 3 || err != nil {
		t.Fatalf("Stage: %d rows, %v", n, err)
	}
	if _, err := first.Stage(ctx, db, "again", ssas.Staging{Names: serverNames(first)}); err == nil {
		t.Error("the statement was staged twice")
	}
	second, err := conn.Query(ctx, "EVALUATE u", time.Hour)
	if err != nil {
		t.Fatalf("the second statement: %v", err)
	}
	if n, err := second.Stage(ctx, db, "second", ssas.Staging{Names: serverNames(second)}); n != 5 || err != nil {
		t.Fatalf("Stage: %d rows, %v", n, err)
	}
	if got := srv.Stats().Connections; got != 1 {
		t.Errorf("%d connections were opened, want 1", got)
	}
}

// The source's one user value is split as Windows writes an account:
// DOMAIN\user into the two the login takes, user@domain as one name.
func TestTheUserIsSplitIntoUserAndDomain(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	for user, admitted := range map[string]bool{
		xmlatest.Domain + `\` + xmlatest.User: true,
		xmlatest.User + "@" + xmlatest.Domain: true,
		xmlatest.User:                         false,
		`OTHER\` + xmlatest.User:              false,
		xmlatest.Domain + "/" + xmlatest.User: false,
	} {
		cfg := config(srv)
		cfg.User = user
		conn, err := ssas.Open(context.Background(), cfg)
		if err == nil {
			conn.Close()
		}
		if (err == nil) != admitted {
			t.Errorf("user %q: admitted %v, want %v (%v)", user, err == nil, admitted, err)
		}
	}
}

// relay stands between a client and the fake and passes on only the first
// budget bytes the server sends: a server that stops talking part-way
// through a reply, with the socket left open. It reports how many bytes the
// server sent.
type relay struct {
	ln     net.Listener
	budget int64
	sent   atomic.Int64
}

func newRelay(t *testing.T, srv *xmlatest.Server, budget int64) *relay {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &relay{ln: ln, budget: budget}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", net.JoinHostPort(srv.Host(), fmt.Sprint(srv.Port())))
			if err != nil {
				_ = client.Close()
				return
			}
			t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
			go func() { _, _ = io.Copy(server, client) }()
			go func() {
				buf := make([]byte, 4096)
				for {
					n, err := server.Read(buf)
					if left := r.budget - r.sent.Load(); int64(n) > left {
						// The rest is never sent, and the socket stays open.
						_, _ = client.Write(buf[:left])
						r.sent.Add(int64(n))
						_, _ = io.Copy(io.Discard, server)
						return
					}
					r.sent.Add(int64(n))
					if _, werr := client.Write(buf[:n]); werr != nil || err != nil {
						return
					}
				}
			}()
		}
	}()
	return r
}

func (r *relay) config(srv *xmlatest.Server) ssas.Config {
	cfg := config(srv)
	cfg.Port = r.ln.Addr().(*net.TCPAddr).Port
	return cfg
}

// Cancelling the context ends a stage that is waiting for rows the server
// has not sent, and leaves no table.
func TestCancellingEndsAStageThatWaitsOnTheServer(t *testing.T) {
	srv := serve(t, manyRows(10_000))
	// How many bytes the whole exchange is, read once to its end.
	whole := newRelay(t, srv, math.MaxInt64)
	conn, err := ssas.Open(context.Background(), whole.config(srv))
	if err != nil {
		t.Fatal(err)
	}
	st, err := conn.Query(context.Background(), statement, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Stage(context.Background(), duckDB(t), "extract", ssas.Staging{Names: serverNames(st)}); err != nil {
		t.Fatal(err)
	}
	total := whole.sent.Load()
	conn.Close()

	// The same exchange through a server that stops inside the last rows.
	silent := newRelay(t, srv, total-5000)
	conn, err = ssas.Open(context.Background(), silent.config(srv))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if st, err = conn.Query(context.Background(), statement, time.Hour); err != nil {
		t.Fatal(err)
	}
	db := duckDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := st.Stage(ctx, db, "extract", ssas.Staging{Names: serverNames(st)})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("Stage returned while the server was silent: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the error is not the cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Stage did not return within 5 seconds of the cancel")
	}
	if got := tables(t, db); len(got) != 0 {
		t.Errorf("the cancelled statement left %v", got)
	}
}
