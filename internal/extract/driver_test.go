package extract_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// aSourceReadThroughADriver walks the order of the interface over a table of
// the ids 1 to 3: the same for each kind, whatever is under it. No kind is
// read through a DuckDB extension, so the DuckDB has none.
func aSourceReadThroughADriver(t *testing.T, src, wrong *project.Source, table, missing, query string) {
	ctx := context.Background()
	db := duckDB(t)
	connect := func() *extract.Connection {
		t.Helper()
		conn, err := extract.Connect(ctx, db, src, noVariables, extract.ConnectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		return conn
	}

	// Opening holds nothing on the source: closed unread, the connection
	// carries the next source query, and then one extract.
	conn := connect()
	described, err := conn.Open(ctx, extract.Query{Statement: query}, extract.Options{Once: true})
	if err != nil {
		t.Fatal(err)
	}
	if columns := described.Columns(); len(columns) != 1 || !strings.EqualFold(columns[0].Name, "id") {
		t.Errorf("the query's columns = %+v", columns)
	}
	if _, err := conn.Open(ctx, extract.Query{Object: table}, extract.Options{}); err == nil {
		t.Error("a second source query was opened beside the first")
	}
	described.Close()
	for name, q := range map[string]extract.Query{"by_table": {Object: table}, "by_query": {Statement: query}} {
		if conn.Spent() {
			conn = connect()
		}
		opened, err := conn.Open(ctx, q, extract.Options{})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := opened.Extract(ctx, name)
		if err != nil || rows != 3 {
			t.Fatalf("%s: extracted %d rows, %v, want 3", name, rows, err)
		}
		if got := len(staged(t, db, name)); got != 3 {
			t.Errorf("%s: the extract table holds %d rows, want 3", name, got)
		}
		if !conn.Spent() {
			t.Errorf("%s: the connection offers itself for another extract", name)
		}
	}

	// The read of a table can be told where to start, and so can that of a query
	// opened to be. A comment at the query's end is no hindrance, and one not
	// told where to start reads every row.
	commented := query + " -- newest last"
	for name, c := range map[string]struct {
		query extract.Query
		from  string
		want  int64
	}{
		"table_from_two": {extract.Query{Object: table}, "2", 2},
		"query_from_two": {extract.Query{Statement: commented, Startable: true}, "2", 2},
		"query_whole":    {extract.Query{Statement: commented, Startable: true}, "", 3},
	} {
		opened, err := connect().Open(ctx, c.query, extract.Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.from != "" {
			if err := opened.StartAt(source.Start{Column: opened.Columns()[0], Value: c.from}); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if rows, err := opened.Extract(ctx, name); err != nil || rows != c.want {
			t.Errorf("%s: extracted %d rows, %v, want %d", name, rows, err, c.want)
		}
	}
	// A query sent as written cannot.
	opened, err := connect().Open(ctx, extract.Query{Statement: query}, extract.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.StartAt(source.Start{Column: opened.Columns()[0], Value: "2"}); err == nil {
		t.Error("a query as written was told where to start")
	}
	if opened.ReadOnly([]string{opened.Columns()[0].Name}) == nil {
		t.Error("a query as written was told to read some columns only")
	}
	// The read of a table can be told to read some columns only and ranges of
	// one, and so can that of a query opened to be told where to start.
	aSourceQueryReadInPart(ctx, t, db, connect(), extract.Query{Object: table}, "table_in_part")
	wider := strings.Replace(commented, " FROM ", ", 7 AS other FROM ", 1)
	aSourceQueryReadInPart(ctx, t, db, connect(), extract.Query{Statement: wider, Startable: true}, "query_in_part")

	conn = connect()
	if _, err = conn.Open(ctx, extract.Query{Object: missing}, extract.Options{}); !errors.Is(err, extract.ErrNoSuchObject) || !strings.Contains(err.Error(), "does not exist on the source") {
		t.Errorf("a missing object gave %v, want ErrNoSuchObject in the kind's words", err)
	}
	if !conn.Spent() {
		t.Error("the connection is offered again after an error")
	}

	if _, err := extract.Check(ctx, db, src, noVariables); err != nil {
		t.Errorf("a source that answers: %v", err)
	}
	// A driver tells a refused login from a source that is not there.
	if _, err := extract.Check(ctx, db, wrong, noVariables); !errors.Is(err, extract.ErrLoginRefused) || errors.Is(err, extract.ErrUnreachable) {
		t.Errorf("a wrong password gave %v; want ErrLoginRefused alone", err)
	}
	nowhere := *wrong
	unreachable(&nowhere)
	if _, err := extract.Check(ctx, db, &nowhere, noVariables); !errors.Is(err, extract.ErrUnreachable) || errors.Is(err, extract.ErrLoginRefused) {
		t.Errorf("a server that is not there gave %v; want ErrUnreachable alone", err)
	}
}

// unreachable points a copy of a declared source at a port nothing listens
// on: port 1 on loopback refuses at once.
func unreachable(src *project.Source) {
	switch {
	case src.SQLServer != nil:
		moved := *src.SQLServer
		moved.Host, moved.Port = literal("127.0.0.1"), literal(1)
		src.SQLServer = &moved
	case src.Oracle != nil:
		moved := *src.Oracle
		moved.Host, moved.Port = literal("127.0.0.1"), literal(1)
		src.Oracle = &moved
	}
}

func TestASQLServerSourceBehindTheInterface(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2), (3)")
	declared := func(password string) *project.Source {
		cfg := testdb.Target(t)
		return &project.Source{Name: "erp", Type: project.SourceSQLServer, SQLServer: &project.SQLServerSource{
			Host: literal(cfg.Host), Port: literal(cfg.Port), Database: literal(cfg.Database), User: literal(cfg.User),
			Password: literal(password), TrustServerCertificate: project.Value[bool]{Literal: true, Pos: project.Pos{Line: 1}},
		}}
	}
	cfg := testdb.Target(t)
	aSourceReadThroughADriver(t, declared(cfg.Password), declared("not the password"),
		f.Table("src"), f.Table("no_such_table"), "SELECT id FROM "+f.Table("src"))

	// A query that cannot be told where to start is refused when it is opened to
	// be. Sent as written, the same query is no trouble.
	conn, err := extract.Connect(context.Background(), duckDB(t), declared(cfg.Password), noVariables, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	var unwrappable *extract.UnwrappableQueryError
	ordered := extract.Query{Statement: "SELECT id FROM " + f.Table("src") + " ORDER BY id", Startable: true}
	if _, err := conn.Open(context.Background(), ordered, extract.Options{}); !errors.As(err, &unwrappable) {
		t.Errorf("a query with an outer ORDER BY gave %v, want an UnwrappableQueryError", err)
	}
	ordered.Startable = false
	if conn, err = extract.Connect(context.Background(), duckDB(t), declared(cfg.Password), noVariables, extract.ConnectOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	if _, err := conn.Open(context.Background(), ordered, extract.Options{}); err != nil {
		t.Errorf("the same query, sent as written: %v", err)
	}
}

func TestAnOracleSourceBehindTheInterface(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", "ID NUMBER(9) NOT NULL")
	o.Exec("INSERT INTO " + table + " SELECT LEVEL FROM DUAL CONNECT BY LEVEL <= 3")
	declared := func(password string) *project.Source {
		cfg, _ := testdb.Oracle()
		return &project.Source{Name: "ora", Type: project.SourceOracle, Oracle: &project.OracleSource{
			Host: literal(cfg.Host), Port: literal(cfg.Port), ServiceName: literal(cfg.ServiceName), User: literal(cfg.User), Password: literal(password),
		}}
	}
	cfg, _ := testdb.Oracle()
	aSourceReadThroughADriver(t, declared(cfg.Password), declared("not the password"),
		table, o.Table("NO_SUCH_TABLE"), "SELECT ID FROM "+table)
}

// A cancel during a SQL Server read returns promptly, is no named failure,
// and leaves no extract table and a connection of no further use.
func TestACancelledSQLServerExtractReturnsPromptly(t *testing.T) {
	t.Parallel()
	cfg := testdb.Target(t)
	src := &project.Source{Name: "erp", Type: project.SourceSQLServer, SQLServer: &project.SQLServerSource{
		Host: literal(cfg.Host), Port: literal(cfg.Port), Database: literal(cfg.Database), User: literal(cfg.User),
		Password: literal(cfg.Password), TrustServerCertificate: project.Value[bool]{Literal: true, Pos: project.Pos{Line: 1}},
	}}
	for name, statement := range map[string]string{
		// Rows from the first moment, and no end to them.
		"while rows arrive": "SELECT a.object_id AS id FROM sys.all_columns a CROSS JOIN sys.all_columns b CROSS JOIN sys.all_columns c",
		// The server is silent for twenty seconds before its one row.
		"before the first row": "WAITFOR DELAY '00:00:20'; SELECT 1 AS id",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := duckDB(t)
			conn, err := extract.Connect(context.Background(), db, src, noVariables, extract.ConnectOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			// Described, never run: the wait is not waited out here.
			query, err := conn.Open(ctx, extract.Query{Statement: statement}, extract.Options{})
			if err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(500*time.Millisecond, cancel)
			started := time.Now()
			_, err = query.Extract(ctx, "cancelled")
			if took := time.Since(started); took > 3*time.Second {
				t.Errorf("returned %s after starting, want within 3s", took)
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want one that is context.Canceled", err)
			}
			for _, named := range []error{extract.ErrUnreachable, extract.ErrLoginRefused, extract.ErrNoSuchObject, extract.ErrTimeLimit} {
				if errors.Is(err, named) {
					t.Errorf("a cancel is named %v", named)
				}
			}
			if !conn.Spent() {
				t.Error("the connection is offered again after a cancel")
			}
			if got := staged(t, db, "(SELECT table_name FROM information_schema.tables)"); len(got) != 0 {
				t.Errorf("a table was left: %v", got)
			}
		})
	}
}

// aSourceQueryReadInPart is the read of a table, or of a query opened to be
// told where to start, that is told to read its first column only, and ranges
// of it besides the rows from a start. The source holds 1, 2 and 3 there.
func aSourceQueryReadInPart(ctx context.Context, t *testing.T, db *duck.DB, conn *extract.Connection, q extract.Query, name string) {
	t.Helper()
	opened, err := conn.Open(ctx, q, extract.Options{})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	id := opened.Columns()[0]
	if err := opened.ReadOnly([]string{"no_such_column"}); err == nil {
		t.Errorf("%s: the read was told to read a column it does not have", name)
	}
	if err := opened.AlsoRead([]source.Range{{Low: "1", High: "1"}}); err == nil {
		t.Errorf("%s: a read that starts nowhere was told to read a range as well", name)
	}
	if err := opened.ReadOnly([]string{strings.ToLower(id.Name)}); err != nil || len(opened.Columns()) != 1 {
		t.Fatalf("%s: read only %s: %v, columns %+v", name, id.Name, err, opened.Columns())
	}
	if err := opened.StartAt(source.Start{Column: id, Value: "3"}); err != nil {
		t.Fatal(err)
	}
	if err := opened.AlsoRead([]source.Range{{Low: "1", High: "1"}}); err != nil {
		t.Fatal(err)
	}
	if rows, err := opened.Extract(ctx, name); err != nil || rows != 2 {
		t.Errorf("%s: from 3 and the range 1 to 1: extracted %d rows, %v, want 2", name, rows, err)
	}
	// No other column was read: the extract table has the one.
	if got := staged(t, db, "(SELECT column_name FROM information_schema.columns WHERE table_name = '"+name+"')"); len(got) != 1 || !strings.EqualFold(got[0], id.Name) {
		t.Errorf("%s: the extract table has the columns %v, want %s alone", name, got, id.Name)
	}
}
