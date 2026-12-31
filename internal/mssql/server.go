package mssql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/duck"
)

// Config is how to reach one SQL Server instance. With none of the
// encryption keys set the whole session is encrypted and the certificate is
// checked against the host.
type Config struct {
	Host string
	Port int
	// Database is the database the connection opens in.
	Database string
	// Authentication is password or windows. Empty is password. Under
	// windows User and Password are not used (windowsauth.go).
	Authentication string
	User           string
	Password       string
	// TrustServerCertificate accepts the server's certificate unverified.
	TrustServerCertificate bool
	// HostNameInCertificate is the name the certificate was issued for, when
	// it is not the host.
	HostNameInCertificate string
	// Encrypt is mandatory, optional, disable or strict (ADR 0017). Empty is
	// mandatory.
	Encrypt string
	// Certificate is the path of a CA file that takes the place of the
	// system's CAs.
	Certificate string
	// ServerCertificate is the path of the one certificate the server must
	// present.
	ServerCertificate string
	// TLSMin is the lowest TLS version: 1.0, 1.1, 1.2 or 1.3. Empty is Go's
	// default, 1.2.
	TLSMin string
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
// Everything goes through go-mssqldb, on a connection of the one sql.DB the
// Server holds: the control transaction (Tx), target metadata, the state
// writes, the load table's DDL and the load (Load). Each statement, and each
// bulk copy of a load, runs on a connection pinned for it, so database/sql
// never sends one a second time (ADR 0018).
type Server struct {
	cfg Config
	// pool is the driver's connections, and sockets each one's socket.
	pool    *sql.DB
	sockets *sockets

	mu sync.Mutex
	// keepAliveEvery is how often an idle transaction on the instance sends
	// a trivial statement.
	keepAliveEvery time.Duration
	// keepAliveWait is how long a keep-alive may go unanswered before the
	// connection is taken as lost.
	keepAliveWait time.Duration
	// endWait is how long a Commit, a Rollback or a begin is waited for
	// before the socket under it is closed.
	endWait time.Duration
	// codePages maps a collation, lower-cased, to the code points the
	// server said its code page holds.
	codePages map[string][]int
}

// idleFor is how long a connection no statement is using is kept before it
// is closed, so that none is taken up after something between scoot and the
// server has dropped it for silence.
const idleFor = 30 * time.Second

// idleConns is how many connections no statement is using are kept, so that
// the pipeline runs of a run, which read metadata side by side, do not each
// log in for every statement.
const idleConns = 8

// Connect connects to the instance and proves it answers. The error is an
// *Error: LoginRefused says whether the server refused the login, and
// anything else is that scoot could not connect.
func Connect(ctx context.Context, cfg Config) (*Server, error) {
	s := &Server{cfg: cfg, keepAliveEvery: keepAliveEvery, keepAliveWait: keepAliveWait, endWait: cleanupTimeout}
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
	return s, nil
}

// address is the server as a message names it.
func (c Config) address() string { return fmt.Sprintf("%s:%d", c.Host, c.Port) }

// failed words an error of the driver's.
func (s *Server) failed(ctx context.Context, err error, at doing) error {
	return failed(ctx, s.cfg, err, at)
}

// answers opens the first connection and proves the instance answers a
// trivial query on it.
func (s *Server) answers(ctx context.Context) error {
	return s.run(ctx, connecting, func(conn *sql.Conn) (err error) {
		_, err = queryOn(ctx, conn, "SELECT 1 AS ok")
		return err
	})
}

// Close closes the instance's connections. Transactions begun on it must be
// finished first. It waits for nothing: a connection in use is closed when
// it is released.
func (s *Server) Close() { _ = s.pool.Close() }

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

// run pins a connection for one statement, which do sends on it, and words
// the statement's error. A caller who is cancelled is not kept waiting for
// the server to confirm the cancel: after cancelGrace the socket is closed,
// and the connection with it (cutUnconfirmed).
func (s *Server) run(ctx context.Context, at doing, do func(conn *sql.Conn) error) error {
	conn, err := s.conn(ctx)
	if err != nil {
		return err
	}
	// The socket is found now: while a statement runs on the connection
	// nothing else can ask the connection for it.
	ended := cutUnconfirmed(ctx, s.sockets.under(conn), cancelGrace)
	err = do(conn)
	if ended() {
		discard(conn)
	}
	s.release(conn, err)
	if err != nil {
		return s.failed(ctx, err, at)
	}
	return nil
}

// Exec runs a statement that returns no rows, on a pooled connection.
func (s *Server) Exec(ctx context.Context, tsql string) (n int64, err error) {
	duck.Trace(ctx, tsql)
	err = s.run(ctx, reading, func(conn *sql.Conn) (err error) {
		n, err = execOn(ctx, conn, tsql)
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Query runs a statement and returns all its rows, on a pooled connection.
func (s *Server) Query(ctx context.Context, tsql string) (rows [][]any, err error) {
	duck.Trace(ctx, tsql)
	err = s.run(ctx, reading, func(conn *sql.Conn) (err error) {
		rows, err = queryOn(ctx, conn, tsql)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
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
