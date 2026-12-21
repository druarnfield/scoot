// Prototype for issue #175: two ways to read a load's slices without eight
// parallel DuckDB queries contending on DuckDB's threads.
//
// Throwaway. loadEncScan is one streaming scan of the staged table whose
// chunks are handed to the connections as each asks for one. The other
// candidate, a thread cap set around the load and restored after it, is the
// -loadthreads flag in main.go.
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
	mssql "github.com/microsoft/go-mssqldb"
)

// srcColumns reads what the encoder needs of a result's columns.
func srcColumns(res *mapping.Result) []column {
	cols := make([]column, int(mapping.ColumnCount(res)))
	for i := range cols {
		lt := mapping.ColumnLogicalType(res, mapping.IdxT(i))
		cols[i].typ = mapping.ColumnType(res, mapping.IdxT(i))
		if cols[i].typ == duckdb.TYPE_DECIMAL {
			cols[i].internal = mapping.DecimalInternalType(lt)
			cols[i].scale = mapping.DecimalScale(lt)
		}
		mapping.DestroyLogicalType(&lt)
	}
	return cols
}

// loadEncScan loads the whole staged table by one DuckDB query: a streaming
// scan on one DuckDB connection. Each of the writers holds one SQL Server
// connection and one atomic copy; it takes the next chunk under a lock,
// encodes it and sends it. Which rows go down which connection is decided as
// the load runs, so a connection's row count is not known beforehand; the
// total is.
func loadEncScan(ctx context.Context, duck, ms *sql.DB, columns []string, query string, writers int, tablock bool, rows int64) error {
	dconn, err := duck.Conn(ctx)
	if err != nil {
		return err
	}
	defer dconn.Close()
	return dconn.Raw(func(dd any) error {
		return duckdb.WithNativeConnection(dd.(driver.Conn), func(c mapping.Connection) error {
			var stmt mapping.PreparedStatement
			if mapping.Prepare(c, query, &stmt) == mapping.StateError {
				defer mapping.DestroyPrepare(&stmt)
				return fmt.Errorf("prepare: %s", mapping.PrepareError(stmt))
			}
			defer mapping.DestroyPrepare(&stmt)
			var res mapping.Result
			if duckdb_go_bindings.ExecutePreparedStreaming(stmt, &res) == mapping.StateError {
				defer mapping.DestroyResult(&res)
				return fmt.Errorf("query: %s", mapping.ResultError(&res))
			}
			defer mapping.DestroyResult(&res)
			src := srcColumns(&res)

			var (
				mu       sync.Mutex
				done     bool
				first    error
				total    int64
				fetchDur time.Duration
			)
			fail := func(err error) {
				mu.Lock()
				if first == nil {
					first = err
				}
				done = true // stops the other writers at their next chunk
				mu.Unlock()
			}
			// next hands out the scan's next chunk, or false at its end.
			next := func() (mapping.DataChunk, bool) {
				mu.Lock()
				defer mu.Unlock()
				if done {
					return mapping.DataChunk{}, false
				}
				t := time.Now()
				chunk := mapping.FetchChunk(res)
				fetchDur += time.Since(t)
				if chunk.Ptr == nil {
					done = true
					if msg := mapping.ResultError(&res); msg != "" && first == nil {
						first = fmt.Errorf("fetch: %s", msg)
					}
					return chunk, false
				}
				if mapping.DataChunkGetSize(chunk) == 0 {
					mapping.DestroyDataChunk(&chunk)
					done = true
					return chunk, false
				}
				return chunk, true
			}

			var wg sync.WaitGroup
			for w := 0; w < writers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					mconn, err := ms.Conn(ctx)
					if err != nil {
						fail(err)
						return
					}
					defer mconn.Close()
					err = mconn.Raw(func(dc any) error {
						bulk := dc.(*mssql.Conn).CreateBulkContext(ctx, table, columns)
						bulk.Options.Tablock = tablock
						bulk.Options.KeepNulls, bulk.Options.CheckConstraints, bulk.Options.FireTriggers = true, true, true
						dst, err := bulk.StartAs(wire)
						if err != nil {
							return err
						}
						if len(dst) != len(src) {
							return fmt.Errorf("encoder: %d result columns, %d target columns", len(src), len(dst))
						}
						cols := make([]encCol, len(dst))
						for i := range cols {
							if cols[i], err = planColumn(src[i], dst[i]); err != nil {
								return errors.Join(err, driver.ErrBadConn)
							}
						}
						vecs := make([]unsafe.Pointer, len(cols))
						masks := make([]unsafe.Pointer, len(cols))
						buf := make([]byte, 0, 1<<20)
						var sent int64
						for {
							chunk, ok := next()
							if !ok {
								break
							}
							size := int(mapping.DataChunkGetSize(chunk))
							for ci := range cols {
								vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(ci))
								vecs[ci], masks[ci] = mapping.VectorGetData(vec), mapping.VectorGetValidity(vec)
							}
							buf, err = encodeChunk(buf[:0], cols, vecs, masks, size)
							if err == nil && !noSend {
								err = bulk.WriteRows(buf, size)
							}
							mapping.DestroyDataChunk(&chunk)
							if err != nil {
								// A half-sent copy: the connection must not be used again.
								return errors.Join(err, driver.ErrBadConn)
							}
							sent += int64(size)
						}
						mu.Lock()
						failed := first != nil
						total += sent
						mu.Unlock()
						if failed || noSend {
							return driver.ErrBadConn // drop the half-open copy, nothing is committed
						}
						n, err := bulk.Done()
						if err == nil && n != sent {
							err = fmt.Errorf("encoder: sent %d rows, server counted %d", sent, n)
						}
						return err
					})
					if err != nil && !(noSend && errors.Is(err, driver.ErrBadConn)) {
						fail(err)
					}
				}()
			}
			wg.Wait()
			scanFetchSeconds = fetchDur.Seconds()
			if first != nil {
				return first
			}
			if total != rows {
				return fmt.Errorf("encoder: the scan handed out %d rows of %d", total, rows)
			}
			return nil
		})
	})
}

// scanFetchSeconds is the time the last loadEncScan spent inside DuckDB's
// fetch, summed over the writers (they take turns, so it is wall time too).
var scanFetchSeconds float64
