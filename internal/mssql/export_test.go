package mssql

import (
	"context"
	"fmt"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// KeepAliveEvery makes the transactions begun on the instance from now on
// send their trivial statement at the given interval instead of each minute.
func (s *Server) KeepAliveEvery(d time.Duration) { s.keepAliveEvery = d }

// StageByScan reads the rows of a statement into a new DuckDB table through
// the extension's mssql_scan, as a source was read before the SQL Server
// read cutover (Go drivers spec #209, change 6). Nothing in the product
// reads a source this way: it is what the tests hold the read against, and
// measure it beside, until the extension goes.
func (s *Server) StageByScan(ctx context.Context, duckTable, tsql string) (int64, error) {
	n, err, left := duck.Await(ctx, s.db, func() (n int64, err error) {
		err = s.db.QueryRowContext(ctx,
			fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM mssql_scan('%s', ?) WHERE %s", sqltext.DuckName(duckTable), s.name, duck.RowCounter), tsql).Scan(&n)
		return n, err
	})
	return n, s.left(asError(err), left)
}
