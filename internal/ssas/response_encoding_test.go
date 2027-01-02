package ssas_test

// What a connection asks each statement's reply to come as (the SSAS reader
// spec #581, sections 7 and 8): a pipeline's statement and the fixed
// statement as the source says, a values statement and a read of columns as
// text whatever it says.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// binary is how to reach the fake with each statement asked as binary XML.
func binary(srv *xmlatest.Server) ssas.Config {
	cfg := config(srv)
	cfg.ResponseEncoding = ssas.ResponseBinary
	return cfg
}

// The two values are named, and text is what a Config that says nothing
// asks for.
func TestTheResponseEncodingsAreNamedAsASourceFileWritesThem(t *testing.T) {
	var unsaid ssas.ResponseEncoding
	if unsaid != ssas.ResponseText || ssas.ResponseText.String() != "text" || ssas.ResponseBinary.String() != "binary" {
		t.Errorf("unsaid is %s; the two are %s and %s", unsaid, ssas.ResponseText, ssas.ResponseBinary)
	}
}

func openAs(t *testing.T, cfg ssas.Config) *ssas.Connection {
	t.Helper()
	conn, err := ssas.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(conn.Close)
	return conn
}

// binaryReplies fails unless the fake answered this many statements in
// binary XML.
func binaryReplies(t *testing.T, srv *xmlatest.Server, want int) {
	t.Helper()
	if got := srv.Stats(); got.BinaryReplies != want {
		t.Errorf("the server answered %d of %d statements in binary XML, want %d", got.BinaryReplies, got.Statements, want)
	}
}

func TestAStatementIsAskedAsTheConnectionSays(t *testing.T) {
	document := xmlatest.Rowset(ids, row(ids, "1"), row(ids, "2"))
	for name, tc := range map[string]struct {
		config func(*xmlatest.Server) ssas.Config
		want   int
	}{
		"nothing said": {config, 0},
		"binary":       {binary, 1},
	} {
		t.Run(name, func(t *testing.T) {
			srv := serve(t, document)
			st, err := openAs(t, tc.config(srv)).Query(context.Background(), statement, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			db := duckDB(t)
			if n, err := st.Stage(context.Background(), db, "extract", ssas.Staging{Names: serverNames(st)}); err != nil || n != 2 {
				t.Fatalf("staged %d rows, %v; want 2", n, err)
			}
			binaryReplies(t, srv, tc.want)
		})
	}
}

func TestTheFixedStatementIsAskedAsTheConnectionSays(t *testing.T) {
	ok := []xmlatest.Field{{Name: "[ok]", Type: "xsd:long"}}
	for name, tc := range map[string]struct {
		config func(*xmlatest.Server) ssas.Config
		want   int
	}{
		"nothing said": {config, 0},
		"binary":       {binary, 1},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply(`EVALUATE ROW("ok", 1)`, xmlatest.Rowset(ok, row(ok, "1")))
			if err := openAs(t, tc.config(srv)).Check(context.Background(), time.Hour); err != nil {
				t.Fatal(err)
			}
			binaryReplies(t, srv, tc.want)
		})
	}
}

// A chunk value is an identity, and must not change with a key on the
// source: its statement is asked as text.
func TestAValuesStatementIsAlwaysAskedAsText(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(valuesStatement, valuesOf("xsd:long", "202601", "202602"))
	values, err := openAs(t, binary(srv)).ChunkValues(context.Background(), valuesStatement, time.Hour)
	if err != nil || len(values) != 2 {
		t.Fatalf("chunk values %v, %v", values, err)
	}
	binaryReplies(t, srv, 0)
}

// A read of a statement's columns hands on no cell: it is asked as text,
// chunked or not.
func TestAReadOfColumnsIsAlwaysAskedAsText(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(chunkOf(0), rowsFrom(0, 2))
	c := chunked(srv, 1)
	c.ColumnsOnly = true
	st, err := c.Begin(context.Background(), openAs(t, binary(srv)))
	if err != nil {
		t.Fatal(err)
	}
	if got := serverNames(st); len(got) != 1 {
		t.Errorf("the columns read are %q", got)
	}
	st.Close()
	binaryReplies(t, srv, 0)
}

// Every chunk's statement is asked as the source says, on the first
// connection and on those the extract opens.
func TestEveryChunksStatementIsAskedAsTheConnectionSays(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	for i := range 3 {
		srv.Reply(chunkOf(i), rowsFrom(10*i, 2))
	}
	c := chunked(srv, 3)
	c.Open = func(ctx context.Context) (*ssas.Connection, error) { return ssas.Open(ctx, binary(srv)) }
	db := duckDB(t)
	first, err := c.Begin(context.Background(), openAs(t, binary(srv)))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.Stage(context.Background(), first, db, "extract", ssas.Staging{Names: serverNames(first)}); err != nil || n != 6 {
		t.Fatalf("staged %d rows, %v; want 6", n, err)
	}
	binaryReplies(t, srv, 3)
}

// Binary XML does not carry the text the server printed. Where a cell's
// printed text would be landed, a cell that came in a binary XML reply fails
// the read by name: an empty text is never landed in its place.
func TestThePrintedTextOfACellIsNeverLandedFromABinaryReply(t *testing.T) {
	asText := func(t *testing.T, srv *xmlatest.Server) (rows [][]string, err error) {
		t.Helper()
		db := duckDB(t)
		st, err := openAs(t, binary(srv)).Query(context.Background(), statement, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Stage(context.Background(), db, "extract", ssas.Staging{Names: serverNames(st), Readings: []ssas.Reading{{}, {As: ssas.AsText}}}); err != nil {
			return nil, err
		}
		return table(t, db, `SELECT "`+measure+`" FROM extract ORDER BY 1`), nil
	}

	t.Run("a cell with a value", func(t *testing.T) {
		srv := serve(t, cells("", "double 1.E-1", "short 007"))
		_, err := asText(t, srv)
		binaryReplies(t, srv, 1)
		const want = "column " + measure + ", row 2: the cell came in a binary XML reply, which does not carry the text the server printed, " +
			"and the column is read as text: set `response_encoding: text` on the source to read it as text"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("the read ended with %v\nwant %s", err, want)
		}
		for _, value := range []string{"1.E-1", "0.1", "007"} {
			if strings.Contains(err.Error(), value) {
				t.Errorf("the error holds the cell's value %s: %v", value, err)
			}
		}
	})
	t.Run("only blanks", func(t *testing.T) {
		srv := serve(t, cells("", ""))
		rows, err := asText(t, srv)
		binaryReplies(t, srv, 1)
		if err != nil || len(rows) != 2 || rows[0][0] != "NULL" || rows[1][0] != "NULL" {
			t.Errorf("two blanks landed as %v, %v; want two NULLs", rows, err)
		}
	})
	t.Run("a server that answers in text", func(t *testing.T) {
		srv := xmlatest.Start(t, xmlatest.Options{NoBinaryXML: true})
		srv.Reply(statement, cells("double 1.E-1", "short 007"))
		rows, err := asText(t, srv)
		binaryReplies(t, srv, 0)
		if err != nil || len(rows) != 2 || rows[0][0] != "007" || rows[1][0] != "1.E-1" {
			t.Errorf("the cells landed as %v, %v; want them as printed", rows, err)
		}
	})
}
