package extract_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const statement = "EVALUATE Sales"

var ids = []xmlatest.Field{{Name: "Id", Type: "xsd:long"}}

func rowset(ids_ ...int) string {
	rows := make([]string, len(ids_))
	for i, id := range ids_ {
		rows[i] = fmt.Sprintf("<Id>%d</Id>", id)
	}
	return xmlatest.Rowset(ids, rows...)
}

func literal[T string | int](v T) project.Value[T] {
	return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}}
}

// cube is the declaration of a source that is the fake server.
func cube(srv *xmlatest.Server, password string) *project.Source {
	return &project.Source{Name: "cube", Type: project.SourceSSAS, SSAS: &project.SSASSource{
		Host: literal(srv.Host()), Port: literal(srv.Port()), Database: literal("Sales"),
		User: literal(xmlatest.Domain + `\` + xmlatest.User), Password: literal(password),
	}}
}

func noVariables(string) (string, bool) { return "", false }

func duckDB(t *testing.T) *duck.DB {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func connectCube(t *testing.T, srv *xmlatest.Server, db *duck.DB) *extract.Connection {
	t.Helper()
	conn, err := extract.Connect(context.Background(), db, cube(srv, xmlatest.Password), noVariables, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	return conn
}

func staged(t *testing.T, db *duck.DB, table string) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "SELECT CAST(COLUMNS(*) AS VARCHAR) FROM "+table+" ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

// The order of every kind: connect, open a source query, which gives its
// columns, then extract from it into a named table, which gives the count.
func TestAnExtractFillsTheNamedTableAndGivesItsRowCount(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(statement, rowset(1, 2, 3))
	db := duckDB(t)
	conn := connectCube(t, srv, db)

	query, err := conn.Open(context.Background(), extract.Query{Statement: statement}, extract.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []source.Column{{Name: "Id", Type: "xsd:long", Nullable: true}}; !reflect.DeepEqual(query.Columns(), want) {
		t.Errorf("columns = %+v, want %+v", query.Columns(), want)
	}
	rows, err := query.Extract(context.Background(), "extract")
	if err != nil || rows != 3 {
		t.Fatalf("extracted %d rows, %v, want 3", rows, err)
	}
	if got := strings.Join(staged(t, db, "extract"), " "); got != "1 2 3" {
		t.Errorf("the extract table holds %s", got)
	}
	// The connection was one pipeline run's.
	if !conn.Spent() {
		t.Error("the connection offers itself for another extract")
	}
	if _, err := conn.Open(context.Background(), extract.Query{Statement: statement}, extract.Options{}); err == nil {
		t.Error("a second source query was opened on a connection that is spent")
	}
}

// A plan is open, read the columns, close. The rows an SSAS server is
// already sending go with the connection.
func TestClosingAnUnreadSourceQueryGivesUpAnSSASConnection(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(statement, rowset(1))
	conn := connectCube(t, srv, duckDB(t))

	query, err := conn.Open(context.Background(), extract.Query{Statement: statement}, extract.Options{Once: true})
	if err != nil {
		t.Fatal(err)
	}
	// Nor can it be told where to start: nothing is added to a statement.
	if err := query.StartAt(source.Start{Column: query.Columns()[0], Value: "1"}); err == nil {
		t.Error("an SSAS source query was told where to start")
	}
	// Or to read some columns only, or a range of one.
	if query.ReadOnly([]string{query.Columns()[0].Name}) == nil || query.AlsoRead([]source.Range{{Low: "1", High: "1"}}) == nil {
		t.Error("an SSAS source query was told to read some columns only, or a range")
	}
	query.Close()
	srv.AwaitDisconnect(t)
	if !conn.Spent() {
		t.Error("the connection is closed and does not say it is spent")
	}
	if _, err := query.Extract(context.Background(), "extract"); err == nil {
		t.Error("a closed source query was extracted from")
	}
}

// The failures named in common are told apart by name, whatever the kind,
// and keep the kind's own text.
func TestTheNamedFailuresOfAnSSASSource(t *testing.T) {
	named := []error{extract.ErrUnreachable, extract.ErrLoginRefused, extract.ErrNoSuchObject, extract.ErrTimeLimit}
	check := func(t *testing.T, err, want error, text string) {
		t.Helper()
		for _, name := range named {
			if errors.Is(err, name) != (name == want) {
				t.Errorf("errors.Is(err, %q) = %v; the error is %v", name, errors.Is(err, name), err)
			}
		}
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("err = %v, want the kind's text, with %q", err, text)
		}
	}
	connect := func(t *testing.T, src *project.Source) error {
		conn, err := extract.Connect(context.Background(), duckDB(t), src, noVariables, extract.ConnectOptions{})
		conn.Close()
		return err
	}
	t.Run("could not connect", func(t *testing.T) {
		src := cube(xmlatest.Start(t, xmlatest.Options{}), xmlatest.Password)
		src.SSAS.Port = literal(1)
		check(t, connect(t, src), extract.ErrUnreachable, "could not connect to 127.0.0.1:1")
	})
	t.Run("the login was refused", func(t *testing.T) {
		check(t, connect(t, cube(xmlatest.Start(t, xmlatest.Options{}), "wrong")), extract.ErrLoginRefused, "during login")
	})
	t.Run("the time limit", func(t *testing.T) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		whole := rowset(1, 2)
		srv.Stall(statement, whole[:strings.LastIndex(whole, "<row>")])
		conn := connectCube(t, srv, duckDB(t))
		query, err := conn.Open(context.Background(), extract.Query{Statement: statement}, extract.Options{TimeLimit: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		_, err = query.Extract(context.Background(), "extract")
		check(t, err, extract.ErrTimeLimit, "time limit")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("the time limit is not a deadline: %v", err)
		}
		if !conn.Spent() {
			t.Error("the connection is offered again after an error")
		}
	})
	t.Run("anything else has no name", func(t *testing.T) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply(statement, xmlatest.Fault(xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}))
		conn := connectCube(t, srv, duckDB(t))
		_, err := conn.Open(context.Background(), extract.Query{Statement: statement}, extract.Options{})
		check(t, err, nil, "Salez")
		if !conn.Spent() {
			t.Error("the connection is offered again after an error")
		}
	})
}

// Cancel is the context alone, and is no failure of the source.
func TestACancelledExtractIsNoNamedFailure(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	whole := rowset(1, 2)
	srv.Stall(statement, whole[:strings.LastIndex(whole, "<row>")])
	conn := connectCube(t, srv, duckDB(t))
	ctx, cancel := context.WithCancel(context.Background())
	query, err := conn.Open(ctx, extract.Query{Statement: statement}, extract.Options{})
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err = query.Extract(ctx, "extract")
	if !errors.Is(err, context.Canceled) || errors.Is(err, extract.ErrTimeLimit) || errors.Is(err, extract.ErrUnreachable) {
		t.Errorf("err = %v, want a cancel and no named failure", err)
	}
	if !conn.Spent() {
		t.Error("the connection is offered again after a cancel")
	}
}

// Chunks, renames and overrides are extras a kind may read. What the chunks
// come to is told through the common progress hook.
func TestAChunkedExtractTellsOfItsChunksAndRetries(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.InTurn("EVALUATE c1", xmlatest.Turn{Cut: true}, xmlatest.Turn{Document: rowset(1, 2)})
	srv.Reply("EVALUATE c2", rowset(3))
	db := duckDB(t)
	conn := connectCube(t, srv, db)

	var mu sync.Mutex
	var told []string
	progress := extract.Progress{
		ChunkFinished: func(c extract.Chunk) {
			mu.Lock()
			defer mu.Unlock()
			told = append(told, fmt.Sprintf("%s: %d rows", c.Value, c.Rows))
		},
		Retried: func(r extract.Retry) {
			mu.Lock()
			defer mu.Unlock()
			told = append(told, fmt.Sprintf("%s: attempt %d of %d failed", *r.Chunk, r.Attempt, r.Of))
		},
	}
	query, err := conn.Open(context.Background(), extract.Query{
		Statement: "EVALUATE c<<chunk>>", Language: "dax",
		Rename:    map[string]string{"Id": "sale"},
		Overrides: []definition.Override{{Column: "sale", Type: "int"}},
		Chunks:    &extract.Chunks{Type: "integer", Values: []string{"1", "2"}},
	}, extract.Options{Progress: progress})
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := query.Extract(context.Background(), "extract"); err != nil || rows != 3 {
		t.Fatalf("extracted %d rows, %v, want 3", rows, err)
	}
	var column, typ string
	if err := db.QueryRowContext(context.Background(), "SELECT column_name, column_type FROM (DESCRIBE extract)").Scan(&column, &typ); err != nil {
		t.Fatal(err)
	}
	if column != "sale" || typ != "INTEGER" {
		t.Errorf("the extract table's column is %s %s, want sale INTEGER", column, typ)
	}
	if want := []string{"1: attempt 1 of 3 failed", "1: 2 rows", "2: 1 rows"}; !reflect.DeepEqual(told, want) {
		t.Errorf("told of %q, want %q", told, want)
	}
}

// What a values statement returned that cannot be chunk values is a fault of
// the pipeline, not a failure of the source.
func TestInvalidChunkValuesAreAnErrorOfTheirOwn(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE v", rowset())
	conn := connectCube(t, srv, duckDB(t))
	_, err := conn.Open(context.Background(), extract.Query{
		Statement: "EVALUATE c<<chunk>>", Language: "dax", Chunks: &extract.Chunks{Statement: "EVALUATE v"},
	}, extract.Options{})
	var invalid *extract.InvalidChunkValuesError
	if !errors.As(err, &invalid) || !strings.Contains(invalid.Error(), "no chunk value") {
		t.Errorf("err = %v, want an *InvalidChunkValuesError", err)
	}
}

func TestCheckAsksAnSSASSourceItsFixedStatement(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	src := cube(srv, xmlatest.Password)
	const fixed = `EVALUATE ROW("ok", 1)`
	srv.Reply(fixed, rowset(1))
	if _, err := extract.Check(context.Background(), duckDB(t), src, noVariables); err != nil {
		t.Errorf("a source that answers: %v", err)
	}
	srv.AwaitDisconnect(t)
	srv.Reply(fixed, xmlatest.Fault(xmlatest.Error{Code: 0xC1180001, Description: "No such database."}))
	if _, err := extract.Check(context.Background(), duckDB(t), src, noVariables); err == nil || !strings.Contains(err.Error(), "database Sales could not be opened") {
		t.Errorf("a database that cannot be opened gave %v", err)
	}
}
