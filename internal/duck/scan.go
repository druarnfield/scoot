package duck

import (
	"context"
	"database/sql/driver"
	"sync"

	bindings "github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
)

// StatementError is DuckDB's own text for a statement it refused or failed
// while a scan read it.
type StatementError string

func (e StatementError) Error() string { return string(e) }

// Scan runs a query as a streaming result on one connection of the DuckDB
// and gives its result and the types of its columns to with; both are gone
// when with returns. A chunk fetched from the result is its fetcher's, to
// read in place and to destroy. A query DuckDB refuses is a StatementError.
//
// A context that ends interrupts DuckDB where it works on the next chunk,
// and only while this scan has the connection.
//
// The streaming read is duckdb_execute_prepared_streaming, which the binding
// marks deprecated: a materialised result would hold a second copy of what
// is read. This is the one call of it. The exact pin on DuckDB in go.mod
// keeps the call, and a DuckDB upgrade must check it is still there.
func Scan(ctx context.Context, db *DB, query string, with func(*mapping.Result, []mapping.LogicalType)) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		return duckdb.WithNativeConnection(dc.(driver.Conn), func(c mapping.Connection) error {
			var (
				mu   sync.Mutex
				over bool
			)
			stop := context.AfterFunc(ctx, func() {
				mu.Lock()
				defer mu.Unlock()
				if !over {
					mapping.Interrupt(c)
				}
			})
			defer func() {
				stop()
				mu.Lock()
				over = true
				mu.Unlock()
			}()

			var stmt mapping.PreparedStatement
			defer mapping.DestroyPrepare(&stmt)
			if mapping.Prepare(c, query, &stmt) == mapping.StateError {
				return StatementError(mapping.PrepareError(stmt))
			}
			var res mapping.Result
			defer mapping.DestroyResult(&res)
			if bindings.ExecutePreparedStreaming(stmt, &res) == mapping.StateError { //nolint:staticcheck // the one streaming read: see Scan
				return StatementError(mapping.ResultError(&res))
			}
			types := make([]mapping.LogicalType, mapping.ColumnCount(&res))
			for i := range types {
				types[i] = mapping.ColumnLogicalType(&res, mapping.IdxT(i))
				defer mapping.DestroyLogicalType(&types[i])
			}
			with(&res, types)
			return nil
		})
	})
}
