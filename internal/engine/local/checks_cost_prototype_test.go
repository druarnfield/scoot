package local_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/testdb"
)

// PROTOTYPE (#262): what the checks cost over a staged extract.
func TestPrototypeCheckCost(t *testing.T) {
	if os.Getenv("SCOOT_PROTOTYPE_OUT") == "" {
		t.Skip("run by make prototype-checks-cost")
	}
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const rows = 5_000_000
	if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE stage AS SELECT i AS id, 'ORDER-' || lpad(CAST(i AS VARCHAR), 12, '0') AS code, CAST(i %% 50 AS INTEGER) AS line, repeat('x', 40) AS pad FROM range(%d) AS r(i)", rows)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, query string }{
		{"not_null", "SELECT count(*) FROM stage WHERE code IS NULL"},
		{"unique, a whole number", "SELECT count(*) FROM (SELECT 1 FROM stage GROUP BY id HAVING count(*) > 1)"},
		{"unique, an 18-character string and a number", "SELECT count(*) FROM (SELECT 1 FROM stage GROUP BY code, line HAVING count(*) > 1)"},
	} {
		for range 3 {
			started := time.Now()
			var n int64
			if err := db.QueryRowContext(ctx, c.query).Scan(&n); err != nil {
				t.Fatal(err)
			}
			t.Logf("DuckDB, %d rows, %s: %d ms", rows, c.name, time.Since(started).Milliseconds())
		}
	}
	// The same tests in the load table, where the target's own types and
	// collation decide what is equal.
	f := testdb.New(t)
	f.Exec(fmt.Sprintf(`SELECT TOP (%d) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS bigint) AS id INTO %s FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b CROSS JOIN (VALUES (1), (2)) AS c(x)`, rows, f.Table("ids")))
	f.Exec(fmt.Sprintf(`SELECT id, N'ORDER-' + RIGHT(N'000000000000' + CAST(id AS nvarchar(12)), 12) AS code, CAST(id %% 50 AS int) AS line, REPLICATE(N'x', 40) AS pad INTO %s FROM %s`, f.Table("load"), f.Table("ids")))
	for _, c := range []struct{ name, key string }{
		{"unique, a whole number", "id"},
		{"unique, an 18-character string and a number", "code, line"},
	} {
		for range 3 {
			started := time.Now()
			f.Query(fmt.Sprintf("SELECT COUNT_BIG(*) FROM (SELECT 1 AS one FROM %s GROUP BY %s HAVING COUNT_BIG(*) > 1) AS k", f.Table("load"), c.key))
			t.Logf("SQL Server, %d rows, %s: %d ms", rows, c.name, time.Since(started).Milliseconds())
		}
	}
}
