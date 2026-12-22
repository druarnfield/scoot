package oracle_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/testdb"
)

// connect opens a DuckDB of the test's own and connects to the Oracle test
// database with a changed configuration.
func connect(t *testing.T, change func(*oracle.Config)) (*oracle.Database, error) {
	t.Helper()
	testdb.NewOracle(t) // skips without the Oracle test database
	ctx := context.Background()
	ext, _ := engine.LockedExtension("oracle_scanner")
	dir, _ := testdb.ExtensionDir()
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{ext}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg, _ := testdb.Oracle()
	change(&cfg)
	return oracle.Connect(ctx, db, "src", cfg)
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

// From the first read on, a NUMBER that declares no precision is read as
// decimal(38,10): rounded half up at 10 places, not the extension's text.
func TestConnectReadsANumberWithNoPrecisionAsDecimal3810(t *testing.T) {
	t.Parallel()
	d, err := connect(t, func(*oracle.Config) {})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := d.Query(context.Background(), "SELECT 1 / 3 AS THIRD, 0.00000000005 AS HALF FROM DUAL")
	if err != nil {
		t.Fatal(err)
	}
	if _, isText := rows[0][0].(string); isText {
		t.Fatalf("a NUMBER with no precision arrived as text: %v", rows[0])
	}
	if got := fmt.Sprint(rows[0]...); got != "0.3333333333 0.0000000001" {
		t.Errorf("got %s, want 0.3333333333 0.0000000001", got)
	}
}

func TestConnectFailsWhenTheDatabaseDoesNotAnswer(t *testing.T) {
	t.Parallel()
	cases := map[string]func(*oracle.Config){
		"a wrong password":  func(c *oracle.Config) { c.Password = "not the password" },
		"a wrong service":   func(c *oracle.Config) { c.ServiceName = "NO_SUCH_SERVICE" },
		"nothing listening": func(c *oracle.Config) { c.Port = 1 },
	}
	for name, change := range cases {
		_, err := connect(t, change)
		if err == nil {
			t.Errorf("%s: connected", name)
			continue
		}
		if strings.Contains(err.Error(), "not the password") {
			t.Errorf("%s: the error shows the password: %v", name, err)
		}
		// The source's own text, without DuckDB's echo of the statement.
		if strings.Contains(err.Error(), "LINE 1") || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: the error carries the statement: %v", name, err)
		}
	}
}
