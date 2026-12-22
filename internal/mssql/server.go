package mssql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Config is how to reach one SQL Server instance. Scoot always encrypts:
// there is no way to ask for an unencrypted connection.
type Config struct {
	Host string
	Port int
	// Database is the database the connection opens in.
	Database string
	User     string
	Password string
	// TrustServerCertificate accepts the server's certificate unverified.
	TrustServerCertificate bool
	// HostNameInCertificate is the name the certificate was issued for, when
	// it is not the host.
	HostNameInCertificate string
}

// Executor runs statements on SQL Server: a Server runs each on a pooled
// connection, a Tx runs them in its transaction.
type Executor interface {
	// Exec runs a statement that returns no rows and gives the count SQL
	// Server reports.
	Exec(ctx context.Context, tsql string) (int64, error)
	// Query runs a statement and returns all its rows.
	Query(ctx context.Context, tsql string) ([][]any, error)
}

// Server is one SQL Server instance an environment is on. It is safe to use
// from several goroutines.
//
// Every statement goes through go-mssqldb, on a connection of the one sql.DB
// the Server holds: the control transaction (Tx), target metadata, the state
// writes and the load table's DDL. Each statement runs on a connection
// pinned for it, so database/sql never sends one a second time (ADR 0018).
//
// The load alone still goes through the mssql extension, until the load
// cutover (Go drivers spec #209, change 7): the same settings attach the
// instance to a DuckDB, and BulkInsert writes through that catalog.
type Server struct {
	cfg Config
	// pool is the driver's connections, and sockets each one's socket.
	pool    *sql.DB
	sockets *sockets

	// db is the DuckDB the instance is attached to under name, for the load.
	db   *duck.DB
	name string

	mu sync.Mutex
	// catalogs maps a database, lower-cased, to the name it is attached
	// under for writes through the catalog.
	catalogs map[string]string
	// keepAliveEvery is how often an idle transaction on the instance sends
	// a trivial statement.
	keepAliveEvery time.Duration
	// endWait is how long a Commit, a Rollback or a begin is waited for
	// before the socket under it is closed.
	endWait time.Duration
	// leaving are the inserts a cancelled caller went on without: each
	// channel is closed when its insert has ended.
	leaving []<-chan struct{}
	// codePages maps a collation, lower-cased, to the code points the
	// server said its code page holds.
	codePages map[string][]int
}

// left records an insert its cancelled caller went on without, if there is
// one, and passes the error through.
func (s *Server) left(err error, left <-chan struct{}) error {
	if left != nil {
		s.mu.Lock()
		s.leaving = append(s.leaving, left)
		s.mu.Unlock()
	}
	return err
}

// idleFor is how long a connection no statement is using is kept before it
// is closed, so that none is taken up after something between scoot and the
// server has dropped it for silence.
const idleFor = 30 * time.Second

// idleConns is how many connections no statement is using are kept, so that
// the pipeline runs of a run, which read metadata side by side, do not each
// log in for every statement.
const idleConns = 8

// Connect connects to the instance and proves it answers, then attaches it
// to the DuckDB under a name, for the load. The name is scoot's own:
// lower-case letters, digits and underscores. Both must succeed, and the
// *Error says which did not: an instance that cannot be reached, refuses the
// login or fails the certificate check is the driver's connection failing
// (LoginRefused tells a refused login from the rest), and anything after
// that is the attach.
func Connect(ctx context.Context, db *duck.DB, name string, cfg Config) (*Server, error) {
	if !sqltext.PlainName(name) {
		return nil, fmt.Errorf("%q is not a connection name", name)
	}
	s := &Server{cfg: cfg, db: db, name: name, catalogs: map[string]string{}, keepAliveEvery: keepAliveEvery, endWait: cleanupTimeout}
	c, err := settings(cfg)
	if err != nil {
		return nil, s.failed(ctx, err, connecting)
	}
	// Values the driver hands over as times are in UTC, as a connection
	// string would have had them.
	c.Encoding.Timezone = time.UTC
	s.pool, s.sockets = openPool(c)
	s.pool.SetConnMaxIdleTime(idleFor)
	s.pool.SetMaxIdleConns(idleConns)
	if err := s.answers(ctx); err != nil {
		s.pool.Close()
		return nil, err
	}
	if err := s.attachForLoad(ctx); err != nil {
		s.pool.Close()
		e := parse(err)
		// DuckDB follows its message with a guess at what was meant.
		e.Text, _, _ = strings.Cut(e.Text, "\n\n")
		e.Text = fmt.Sprintf("scoot connected to the SQL Server at %s, but the mssql extension, which the load still goes through, could not attach it: %s", s.address(), e.Text)
		return nil, e
	}
	return s, nil
}

// address is the server as a message names it.
func (s *Server) address() string { return fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port) }

// failed words an error of the driver's.
func (s *Server) failed(ctx context.Context, err error, at doing) error {
	return failed(ctx, s.address(), err, at)
}

// answers opens the first connection and proves the instance answers a
// trivial query on it.
func (s *Server) answers(ctx context.Context) error {
	conn, err := s.conn(ctx)
	if err != nil {
		return err
	}
	_, err = queryOn(ctx, conn, "SELECT 1 AS ok")
	s.release(conn, err)
	if err != nil {
		return s.failed(ctx, err, connecting)
	}
	return nil
}

// attachForLoad attaches the instance to the DuckDB. The error is the
// extension's or DuckDB's own.
func (s *Server) attachForLoad(ctx context.Context) error {
	// No statement timeout: the caller's own deadline is the bound.
	if _, err := s.db.ExecContext(ctx, "SET GLOBAL mssql_query_timeout = 0"); err != nil {
		return err
	}
	// Every insert of more than one row goes by the bulk path, which sends
	// each value's own bytes. Left alone, the extension writes an insert of
	// 1,000 rows or fewer as INSERT ... VALUES statements, and a T-SQL
	// literal loses a subnormal float, the sign of a negative zero, and a
	// backslash before a line break in a string (all measured). 1 is the
	// lowest the setting goes; BulkInsert deals with a single row itself.
	if _, err := s.db.ExecContext(ctx, "SET GLOBAL mssql_insert_bcp_threshold = 1"); err != nil {
		return err
	}
	if err := s.attach(ctx, s.name, s.cfg.Database); err != nil {
		return err
	}
	s.catalogs[strings.ToLower(s.cfg.Database)] = s.name
	return nil
}

// attach creates the secret and attaches one database of the instance. The
// credentials go in a secret, never in the ATTACH text. The error is the
// extension's or DuckDB's own.
func (s *Server) attach(ctx context.Context, name, database string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "CREATE OR REPLACE SECRET %s (TYPE mssql, host %s, port %d, database %s, user %s, password %s, trust_server_certificate %t",
		name, sqltext.String(s.cfg.Host), s.cfg.Port, sqltext.String(database), sqltext.String(s.cfg.User), sqltext.String(s.cfg.Password), s.cfg.TrustServerCertificate)
	if s.cfg.HostNameInCertificate != "" {
		fmt.Fprintf(&b, ", host_name_in_certificate %s", sqltext.String(s.cfg.HostNameInCertificate))
	}
	b.WriteString(")")
	if _, err := s.db.ExecContext(ctx, b.String()); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, fmt.Sprintf("ATTACH '' AS %s (TYPE mssql, SECRET %s)", name, name)); err != nil {
		// Best effort: the error to report is the ATTACH's.
		_, _ = s.db.ExecContext(context.WithoutCancel(ctx), "DROP SECRET IF EXISTS "+name)
		return err
	}
	return nil
}

// Close closes the instance's connections and detaches it. Transactions
// begun on it must be finished first. While an insert a cancelled caller
// went on without is still in flight, Close returns at once and the instance
// is detached when the last one ends.
func (s *Server) Close() {
	// Closing the pool waits for nothing: a connection in use is closed
	// when it is released.
	_ = s.pool.Close()
	s.mu.Lock()
	leaving := s.leaving
	s.leaving = nil
	s.mu.Unlock()
	var pending []<-chan struct{}
	for _, left := range leaving {
		select {
		case <-left:
		default:
			pending = append(pending, left)
		}
	}
	if len(pending) == 0 {
		s.detach()
		return
	}
	release := s.db.Hold()
	go func() {
		defer release()
		for _, left := range pending {
			<-left
		}
		s.detach()
	}()
}

func (s *Server) detach() {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range s.catalogs {
		// Best effort: closing has no one to report to.
		_, _ = s.db.ExecContext(ctx, "DETACH DATABASE IF EXISTS "+name)
		_, _ = s.db.ExecContext(ctx, "DROP SECRET IF EXISTS "+name)
	}
	s.catalogs = map[string]string{}
}

// cleanupTimeout bounds the statements that tidy up after a failure or a
// cancellation, which run whatever became of the caller's context.
const cleanupTimeout = 10 * time.Second

// Database is the database the connection opens in.
func (s *Server) Database() string { return s.cfg.Database }

// conn pins a connection of the pool: what runs on it is sent once.
func (s *Server) conn(ctx context.Context) (*sql.Conn, error) {
	conn, err := s.pool.Conn(ctx)
	if err != nil {
		return nil, s.failed(ctx, err, connecting)
	}
	return conn, nil
}

// release gives a pinned connection back to the pool after a statement that
// ended with err. Only a connection whose statement the server answered,
// with a result or an error of its own, is used again: any other is closed.
func (s *Server) release(conn *sql.Conn, err error) {
	var server mssqldb.Error
	if err != nil && !errors.As(err, &server) {
		discard(conn)
	}
	_ = conn.Close()
}

// discard marks a connection as one the pool must close, not keep.
func discard(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
}

// Exec runs a statement that returns no rows, on a pooled connection.
func (s *Server) Exec(ctx context.Context, tsql string) (int64, error) {
	duck.Trace(ctx, tsql)
	conn, err := s.conn(ctx)
	if err != nil {
		return 0, err
	}
	n, err := execOn(ctx, conn, tsql)
	s.release(conn, err)
	if err != nil {
		return 0, s.failed(ctx, err, reading)
	}
	return n, nil
}

// Query runs a statement and returns all its rows, on a pooled connection.
func (s *Server) Query(ctx context.Context, tsql string) ([][]any, error) {
	duck.Trace(ctx, tsql)
	conn, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queryOn(ctx, conn, tsql)
	s.release(conn, err)
	if err != nil {
		return nil, s.failed(ctx, err, reading)
	}
	return rows, nil
}

// InvalidateCache makes the attached catalogs forget what they know of the
// instance's tables. It is called after every control-transaction commit and
// before a write to a table made since the catalog was last read.
func (s *Server) InvalidateCache(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range s.catalogs {
		if _, err := s.db.ExecContext(ctx, fmt.Sprintf("SELECT mssql_invalidate_cache('%s')", name)); err != nil {
			return asError(err)
		}
	}
	return nil
}

// statements is what a pinned connection and a transaction on one share.
type statements interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// execOn sends a statement with no parameters, which the driver sends as
// the batch it is, and gives the count the server reports. The error is the
// driver's own.
func execOn(ctx context.Context, on statements, tsql string) (int64, error) {
	result, err := on.ExecContext(ctx, tsql)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// queryOn sends a statement with no parameters and returns the rows of its
// first result (values.go says what each value is). The rest of the reply is
// read too: a batch can fail after its first rows. The error is the
// driver's own.
func queryOn(ctx context.Context, on statements, tsql string) ([][]any, error) {
	rows, err := on.QueryContext(ctx, tsql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	out := [][]any{}
	for rows.Next() {
		row, err := scanRow(rows, types)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	for rows.NextResultSet() {
		for rows.Next() {
		}
	}
	return out, rows.Err()
}

// scanRow reads the row the rows are on, each value as the driver gives it
// but for the two types it hands over as bare bytes that are not binary: an
// exact number is given as the text of its digits, and a uniqueidentifier
// as SQL Server writes one.
func scanRow(rows *sql.Rows, types []*sql.ColumnType) ([]any, error) {
	row := make([]any, len(types))
	into := make([]any, len(types))
	for i := range row {
		into[i] = &row[i]
	}
	if err := rows.Scan(into...); err != nil {
		return nil, err
	}
	for i, t := range types {
		b, isBytes := row[i].([]byte)
		if !isBytes {
			continue
		}
		switch t.DatabaseTypeName() {
		case "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
			row[i] = string(b)
		case "UNIQUEIDENTIFIER":
			var id mssqldb.UniqueIdentifier
			if err := id.Scan(b); err != nil {
				return nil, err
			}
			row[i] = id.String()
		}
	}
	return row, nil
}

// BulkInsert writes the rows of a DuckDB query into a table of the instance,
// as one atomic insert on a connection of its own, and returns how many it
// wrote. The query's columns are the named columns, in order, and rows is
// how many rows it gives. A table made since the catalog was last read needs
// InvalidateCache first.
//
// Every value goes by the bulk path, which sends its own bytes. The
// extension will not send a single row that way, so a query of one row is
// written twice and one of the two is then deleted: the table must be empty
// and the caller's own until BulkInsert returns, as a load table is.
func (s *Server) BulkInsert(ctx context.Context, database, schema, table string, columns []string, duckQuery string, rows int64) (int64, error) {
	catalog, err := s.catalog(ctx, database)
	if err != nil {
		return 0, err
	}
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = sqltext.DuckName(c)
	}
	single := rows == 1
	if single {
		duckQuery = "SELECT q.* FROM (" + duckQuery + ") AS q, range(2)"
	}
	insert := fmt.Sprintf("INSERT INTO %s.%s.%s (%s) %s", catalog, sqltext.DuckName(schema), sqltext.DuckName(table), strings.Join(quoted, ", "), duckQuery)
	duck.Trace(ctx, insert)
	// A cancelled caller goes on without an insert the server is silent on;
	// the insert then fails or rolls back on its own.
	n, err, left := duck.Await(ctx, s.db, func() (int64, error) { return s.insert(ctx, insert) })
	if err != nil || !single {
		return n, s.left(err, left)
	}
	deleted, err := s.Exec(ctx, "DELETE TOP (1) FROM "+sqltext.Bracket(database)+"."+sqltext.Bracket(schema)+"."+sqltext.Bracket(table))
	if err != nil {
		return 0, err
	}
	return n - deleted, nil
}

func (s *Server) insert(ctx context.Context, insert string) (int64, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return 0, asError(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return 0, asError(err)
	}
	var n int64
	if err := conn.QueryRowContext(ctx, insert).Scan(&n); err != nil {
		rollback(conn)
		return 0, asError(err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		rollback(conn)
		return 0, asError(err)
	}
	return n, nil
}

// rollback ends whatever transaction a connection has, so it is never
// released holding one.
func rollback(conn *sql.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	_, _ = conn.ExecContext(ctx, "ROLLBACK")
}

// catalog gives the name a database of the instance is attached under,
// attaching it on first use.
func (s *Server) catalog(ctx context.Context, database string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(database)
	if name, ok := s.catalogs[key]; ok {
		return name, nil
	}
	name := fmt.Sprintf("%s_db%d", s.name, len(s.catalogs))
	if err := s.attach(ctx, name, database); err != nil {
		return "", asError(err)
	}
	s.catalogs[key] = name
	return name, nil
}
