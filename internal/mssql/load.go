package mssql

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync"

	bindings "github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql/encoder"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// LoadRows is how many rows of a load earn one more connection.
const LoadRows = 100_000

// Load is the rows a load writes and the table it writes them into.
type Load struct {
	// Database, Schema and Table name the table, which is the caller's own
	// until Load returns, as a load table is.
	Database, Schema, Table string
	// Columns are the table's columns the rows fill, in the order of the
	// query's columns.
	Columns []string
	// Query is the DuckDB statement that gives the rows, and Rows how many
	// it gives.
	Query string
	Rows  int64
	// Connections is the most connections the load may use.
	Connections int
}

// connections is how many connections a load of so many rows gets: one per
// LoadRows rows, and no more than most.
func connections(rows int64, most int) int {
	n := (rows + LoadRows - 1) / LoadRows
	if n > int64(most) {
		n = int64(most)
	}
	return int(max(n, 1))
}

// Load writes the rows of a DuckDB query into a table of the instance and
// returns how many the server counted (ADR 0014; Go drivers spec #209,
// change 7).
//
// The query is read once, as a streaming scan on one connection of db, and
// its chunks are handed to the load's connections: one per LoadRows rows up
// to l.Connections, each pinned from the pool, and each taking the next
// chunk as it is ready for one. A connection is one atomic INSERT BULK under
// a table lock, its rows written by the bulk encoder straight from the
// chunk's vectors. There is one path whatever the size, and no rows send no
// copy.
//
// No connection's count is known beforehand, so the count checked is the
// total: what the server counted across the connections against l.Rows.
//
// A connection that fails, or whose load is cancelled, is closed without
// ending its copy, since ending it would commit the rows already sent; the
// server then rolls the copy back. The first failure stops the others, and
// is the only one reported. A connection whose copy had already ended has
// committed its rows: the table is the caller's to drop.
//
// The rows sent are counted into the counters of ctx (duck.CountRows).
func (s *Server) Load(ctx context.Context, db *duck.DB, l Load) (int64, error) {
	if l.Rows <= 0 {
		return 0, nil
	}
	table := sqltext.Bracket(l.Database) + "." + sqltext.Bracket(l.Schema) + "." + sqltext.Bracket(l.Table)
	utf8, err := s.utf8Columns(ctx, l)
	if err != nil {
		return 0, err
	}
	ld := &loading{s: s, table: table, columns: l.Columns, utf8: utf8}
	duck.Trace(ctx, l.Query)

	// Cancelled with the caller's context, and by the first failure.
	ctx, ld.stop = context.WithCancel(ctx)
	defer ld.stop()
	err = scan(ctx, db, l.Query, func(res *mapping.Result, types []mapping.LogicalType) {
		ld.res, ld.types = res, types
		var wg sync.WaitGroup
		for range connections(l.Rows, l.Connections) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := ld.copy(ctx); err != nil {
					ld.fail(err)
				}
			}()
		}
		wg.Wait()
	})
	if err != nil {
		ld.fail(s.failed(ctx, err, reading))
	}
	if ld.first != nil {
		return 0, ld.first
	}
	if ld.counted != l.Rows {
		return ld.counted, &Error{Text: fmt.Sprintf("the server counted %d rows across the load's connections, and the extract holds %d", ld.counted, l.Rows)}
	}
	return ld.counted, nil
}

// utf8Columns are the table's char and varchar columns in a UTF-8
// collation, which the encoder sends as their UTF-8 bytes.
func (s *Server) utf8Columns(ctx context.Context, l Load) (map[string]bool, error) {
	rows, err := s.Query(ctx, fmt.Sprintf("SELECT name FROM %s.sys.columns WHERE object_id = OBJECT_ID(%s) AND collation_name LIKE N'%%[_]UTF8'",
		sqltext.Bracket(l.Database), sqltext.NString(sqltext.Bracket(l.Database)+"."+sqltext.Bracket(l.Schema)+"."+sqltext.Bracket(l.Table))))
	if err != nil {
		return nil, err
	}
	utf8 := map[string]bool{}
	for _, row := range rows {
		utf8[String(row[0])] = true
	}
	return utf8, nil
}

// scan runs a DuckDB query as a streaming result on one connection and
// gives its result and the types of its columns to with; both are gone when
// with returns.
//
// The streaming read is duckdb_execute_prepared_streaming, which the binding
// marks deprecated: a materialised result would hold a second copy of the
// extract. The exact pin on DuckDB in go.mod keeps the call, and a DuckDB
// upgrade must check it is still there.
func scan(ctx context.Context, db *duck.DB, query string, with func(*mapping.Result, []mapping.LogicalType)) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		return duckdb.WithNativeConnection(dc.(driver.Conn), func(c mapping.Connection) error {
			// A cancel interrupts DuckDB where it works on the next chunk,
			// and only while this scan has the connection.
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
				return fmt.Errorf("DuckDB could not read the extract: %s", mapping.PrepareError(stmt))
			}
			var res mapping.Result
			defer mapping.DestroyResult(&res)
			if bindings.ExecutePreparedStreaming(stmt, &res) == mapping.StateError { //nolint:staticcheck // the one streaming read: see scan
				return fmt.Errorf("DuckDB could not read the extract: %s", mapping.ResultError(&res))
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

// loading is one load in flight.
type loading struct {
	s       *Server
	table   string
	columns []string
	utf8    map[string]bool
	// stop cancels the load's context: what every connection of it runs
	// under.
	stop context.CancelFunc

	// The scan, and the types of its columns.
	res   *mapping.Result
	types []mapping.LogicalType

	// mu holds the scan for the connection that takes the next chunk, and
	// what the connections report.
	mu sync.Mutex
	// done says the scan has no more chunks to give: it ended, or the load
	// failed.
	done bool
	// first is the first failure, worded.
	first error
	// counted is the rows the server counted over the copies that ended.
	counted int64
}

// fail records a failure, if it is the first, and stops the others.
func (ld *loading) fail(err error) {
	ld.mu.Lock()
	if ld.first == nil {
		ld.first = err
	}
	ld.done = true
	ld.mu.Unlock()
	ld.stop()
}

// next takes the scan's next chunk, which the caller destroys. There is
// none when the scan has ended, the load has failed or it is cancelled.
func (ld *loading) next(ctx context.Context) (mapping.DataChunk, bool) {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	if ld.done || ctx.Err() != nil {
		return mapping.DataChunk{}, false
	}
	chunk := mapping.FetchChunk(*ld.res)
	if chunk.Ptr == nil {
		ld.done = true
		if text := mapping.ResultError(ld.res); text != "" && ld.first == nil {
			// Under a cancelled context this is the interrupt, and is worded
			// as the cancel.
			ld.first = ld.s.failed(ctx, errors.New("DuckDB could not read the extract: "+text), reading)
		}
		return chunk, false
	}
	if mapping.DataChunkGetSize(chunk) == 0 {
		mapping.DestroyDataChunk(&chunk)
		ld.done = true
		return mapping.DataChunk{}, false
	}
	return chunk, true
}

// stopped says the load has failed or is cancelled: no copy of it may end.
func (ld *loading) stopped(ctx context.Context) bool {
	ld.mu.Lock()
	defer ld.mu.Unlock()
	return ld.first != nil || ctx.Err() != nil
}

// errLoadStopped is why a connection gave its copy up when another had failed.
var errLoadStopped = errors.New("the load was stopped")

// copy is one connection of the load: one atomic bulk copy of the chunks it
// takes. The error is worded.
func (ld *loading) copy(ctx context.Context) error {
	conn, err := ld.s.conn(ctx)
	if err != nil {
		return err
	}
	_ = conn.Raw(func(dc any) error {
		c := dc.(*mssqldb.Conn)
		socket := ld.s.sockets.of(c)
		// Nothing the driver waits on outlives the load: a write the server
		// does not take, and the reply to the copy's end, return when the
		// socket closes under them.
		stop := context.AfterFunc(ctx, socket.cut)
		var whole bool
		whole, err = ld.copyOn(ctx, c)
		stop()
		if !whole {
			// Given up, not ended: ending the copy would commit what was
			// sent. The server rolls it back when the connection goes.
			socket.cut()
			return driver.ErrBadConn
		}
		return nil
	})
	_ = conn.Close()
	if err != nil {
		return ld.s.failed(ctx, err, reading)
	}
	return nil
}

// copyOn runs the copy on a connection. whole says the connection can be
// used again: its copy ended, or never began. Otherwise the copy is still
// open on it and must not be ended.
func (ld *loading) copyOn(ctx context.Context, c *mssqldb.Conn) (whole bool, err error) {
	answered := func(err error) bool {
		var server mssqldb.Error
		return errors.As(err, &server)
	}
	quoted := make([]string, len(ld.columns))
	for i, name := range ld.columns {
		quoted[i] = sqltext.Bracket(name)
	}
	duck.Trace(ctx, fmt.Sprintf("INSERT BULK %s (%s) WITH (CHECK_CONSTRAINTS, FIRE_TRIGGERS, KEEP_NULLS, TABLOCK)", ld.table, strings.Join(quoted, ", ")))
	bulk := c.CreateBulkContext(ctx, ld.table, ld.columns)
	// As the mssql extension asked: NULLs kept and not replaced by a
	// column's default, constraints checked and triggers fired.
	bulk.Options = mssqldb.BulkOptions{Tablock: true, KeepNulls: true, CheckConstraints: true, FireTriggers: true}
	var own []encoder.Column
	_, err = bulk.StartEncoded(func(col *mssqldb.EncodedColumn) {
		column := encoder.Column{Name: col.Name, TypeID: col.TypeID, Size: col.Size, Prec: col.Prec, Scale: col.Scale, UTF8: ld.utf8[col.Name]}
		own = append(own, column)
		wire := encoder.Wire(column)
		col.TypeID, col.Size, col.Prec, col.Scale = wire.TypeID, wire.Size, wire.Prec, wire.Scale
	})
	if err != nil {
		// A statement the server refused started no copy.
		return answered(err), err
	}
	enc, err := encoder.New(own, ld.types)
	if err != nil {
		return false, err
	}
	var (
		buf  []byte
		sent int64
	)
	for {
		chunk, ok := ld.next(ctx)
		if !ok {
			break
		}
		rows := int64(mapping.DataChunkGetSize(chunk))
		buf, err = enc.Append(buf[:0], chunk)
		mapping.DestroyDataChunk(&chunk)
		if err != nil {
			return false, err
		}
		if err := bulk.WriteEncoded(buf); err != nil {
			return false, err
		}
		sent += rows
		duck.AddRows(ctx, rows)
	}
	if ld.stopped(ctx) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		return false, errLoadStopped
	}
	counted, err := bulk.Done()
	if err != nil {
		// The server's own answer ended the copy, with nothing committed.
		return answered(err), err
	}
	if counted != sent {
		return true, &Error{Text: fmt.Sprintf("a connection of the load sent %d rows and the server counted %d", sent, counted)}
	}
	ld.mu.Lock()
	ld.counted += counted
	ld.mu.Unlock()
	return true, nil
}
