package extract_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/testdb"
)

// extended is a DuckDB with the extension the source is read through, or
// with none for a source read through a driver.
func extended(t *testing.T, src *project.Source) *duck.DB {
	t.Helper()
	var exts []engine.Extension
	if name := extract.Extension(src); name != "" {
		ext, ok := engine.LockedExtension(name)
		if !ok {
			t.Fatalf("no locked extension %q", name)
		}
		exts = []engine.Extension{ext}
	}
	dir, _ := testdb.ExtensionDir()
	db, err := duck.Open(context.Background(), duck.Options{ExtensionDir: dir, Extensions: exts, TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// aSourceReadThroughAnExtension walks the order of the interface over a table
// of the ids 1 to 3: the same for each kind, whatever is under it, but for
// a refused login, which a driver tells from a source that is not there and
// an extension does not.
func aSourceReadThroughAnExtension(t *testing.T, src, wrong *project.Source, table, missing, query string, tellsARefusedLogin bool) {
	ctx := context.Background()
	db := extended(t, src)
	connect := func(name string) *extract.Connection {
		t.Helper()
		conn, err := extract.Connect(ctx, db, name, src, noVariables, extract.ConnectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		return conn
	}

	// Opening holds nothing on the source: closed unread, the connection
	// carries the next source query, and then one extract.
	conn := connect("first")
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
			conn = connect(name)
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

	conn = connect("missing")
	if _, err = conn.Open(ctx, extract.Query{Object: missing}, extract.Options{}); !errors.Is(err, extract.ErrNoSuchObject) || !strings.Contains(err.Error(), "does not exist on the source") {
		t.Errorf("a missing object gave %v, want ErrNoSuchObject in the kind's words", err)
	}
	if !conn.Spent() {
		t.Error("the connection is offered again after an error")
	}

	if _, err := extract.Check(ctx, db, "checked", src, noVariables); err != nil {
		t.Errorf("a source that answers: %v", err)
	}
	// An extension gives a refused login as text only.
	_, err = extract.Check(ctx, db, "refused", wrong, noVariables)
	if refused := errors.Is(err, extract.ErrLoginRefused); err == nil || refused != tellsARefusedLogin || !refused && !errors.Is(err, extract.ErrUnreachable) {
		t.Errorf("a wrong password gave %v; want ErrLoginRefused %t, and ErrUnreachable otherwise", err, tellsARefusedLogin)
	}
}

func TestASQLServerSourceBehindTheInterface(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2), (3)")
	declared := func(password string) *project.Source {
		cfg, _ := testdb.MSSQL(testdb.Database())
		return &project.Source{Name: "erp", Type: project.SourceSQLServer, SQLServer: &project.SQLServerSource{
			Host: literal(cfg.Host), Port: literal(cfg.Port), Database: literal(cfg.Database), User: literal(cfg.User),
			Password: literal(password), TrustServerCertificate: project.Value[bool]{Literal: true, Pos: project.Pos{Line: 1}},
		}}
	}
	cfg, _ := testdb.MSSQL(testdb.Database())
	aSourceReadThroughAnExtension(t, declared(cfg.Password), declared("not the password"),
		f.Table("src"), f.Table("no_such_table"), "SELECT id FROM "+f.Table("src"), false)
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
	aSourceReadThroughAnExtension(t, declared(cfg.Password), declared("not the password"),
		table, o.Table("NO_SUCH_TABLE"), "SELECT ID FROM "+table, true)
}
