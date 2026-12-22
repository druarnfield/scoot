package oracle_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/testdb"
)

// connect opens a DuckDB of the test's own, with no extension, and connects
// to the Oracle test database with a changed configuration.
func connect(t *testing.T, change func(*oracle.Config)) (*oracle.Database, error) {
	t.Helper()
	testdb.NewOracle(t) // skips without the Oracle test database
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg, _ := testdb.Oracle()
	change(&cfg)
	d, err := oracle.Connect(ctx, db, cfg)
	if err == nil {
		t.Cleanup(d.Close)
		ducks.Store(d, db)
	}
	return d, err
}

// ducks is the DuckDB each connection of a test stages into.
var ducks sync.Map

func duckOf(d *oracle.Database) *duck.DB {
	db, _ := ducks.Load(d)
	return db.(*duck.DB)
}

// connected is the access package's own connection to the Oracle test
// database, for a test that needs no other configuration.
func connected(t *testing.T) *oracle.Database {
	t.Helper()
	d, err := connect(t, func(*oracle.Config) {})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// staged is the rows of a DuckDB table a read landed, each row its values
// as DuckDB prints them, joined by " | ", in the order of the first column.
func staged(t *testing.T, d *oracle.Database, table string) []string {
	t.Helper()
	return (&landed{t: t, db: duckOf(d)}).text(`SELECT * FROM "` + table + `" ORDER BY 1`)
}

// stagedTypes is the table's columns, each "name TYPE", in order.
func stagedTypes(t *testing.T, d *oracle.Database, table string) []string {
	t.Helper()
	return (&landed{t: t, db: duckOf(d)}).text("SELECT column_name || ' ' || data_type FROM information_schema.columns WHERE table_name = '" + table + "' ORDER BY ordinal_position")
}

// A NUMBER that declares no precision is read as decimal(38,10): rounded
// half up at 10 places. It was a setting of the extension; it is a line of
// scoot's own mapping.
func TestANumberWithNoPrecisionIsReadAsDecimal3810(t *testing.T) {
	t.Parallel()
	d := connected(t)
	ctx := context.Background()
	const query = "SELECT 1 / 3 AS THIRD, 0.00000000005 AS HALF, -0.00000000005 AS NEGATIVE FROM DUAL"
	columns, err := d.QueryColumns(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.StageQuery(ctx, "numbers", query, columns); err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(stagedTypes(t, d, "numbers")), "[THIRD DECIMAL(38,10) HALF DECIMAL(38,10) NEGATIVE DECIMAL(38,10)]"; got != want {
		t.Errorf("staged as %s, want %s", got, want)
	}
	if got, want := fmt.Sprint(staged(t, d, "numbers")), "[0.3333333333 | 0.0000000001 | -0.0000000001]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Every Oracle session of scoot's is at +00:00, whatever the machine's time
// zone: go-ora would take the machine's.
func TestEverySessionIsAtUTC(t *testing.T) {
	t.Parallel()
	rows, err := connected(t).Query(context.Background(), "SELECT SESSIONTIMEZONE FROM DUAL")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(rows); got != "[[+00:00]]" {
		t.Errorf("the session time zone is %s, want +00:00", got)
	}
}

// What stops a connection is recognised by Oracle's code, never by text: a
// refused login is the short list of ADR 0018, and everything else could
// not connect. No error shows the password or runs over lines.
func TestConnectFailsWhenTheDatabaseDoesNotAnswer(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		change  func(*oracle.Config)
		refused bool
		says    string
	}{
		"a wrong password":  {func(c *oracle.Config) { c.Password = "not the password" }, true, "ORA-01017"},
		"a wrong user":      {func(c *oracle.Config) { c.User = "NO_SUCH_USER" }, true, "ORA-01017"},
		"a wrong service":   {func(c *oracle.Config) { c.ServiceName = "NO_SUCH_SERVICE" }, false, "ORA-12514"},
		"nothing listening": {func(c *oracle.Config) { c.Port = 1 }, false, "could not connect to the Oracle server at"},
	}
	for name, c := range cases {
		_, err := connect(t, c.change)
		if err == nil {
			t.Errorf("%s: connected", name)
			continue
		}
		var e *oracle.Error
		if !errors.As(err, &e) {
			t.Errorf("%s: the error is %T, want *oracle.Error: %v", name, err, err)
		}
		if oracle.LoginRefused(err) != c.refused {
			t.Errorf("%s: login refused is %v, want %v: %v", name, !c.refused, c.refused, err)
		}
		if !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: the error does not say %s: %v", name, c.says, err)
		}
		if strings.Contains(err.Error(), "not the password") {
			t.Errorf("%s: the error shows the password: %v", name, err)
		}
		if strings.Contains(err.Error(), "\n") || strings.Contains(err.Error(), "error occur at position") {
			t.Errorf("%s: the error carries the driver's position or runs over lines: %v", name, err)
		}
	}
}
