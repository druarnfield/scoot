package mssql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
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

// Runner runs statements on SQL Server: a Server runs each on a pooled
// connection, a Tx runs them in its transaction.
type Runner interface {
	// Exec runs a statement that returns no rows and gives the count SQL
	// Server reports.
	Exec(ctx context.Context, tsql string) (int64, error)
	// Query runs a statement and returns all its rows.
	Query(ctx context.Context, tsql string) ([][]any, error)
}

// Server is one SQL Server instance attached to a DuckDB. It is safe to use
// from several goroutines.
type Server struct {
	db   *duck.DB
	name string
	cfg  Config

	mu sync.Mutex
	// catalogs maps a database, lower-cased, to the name it is attached
	// under for writes through the catalog.
	catalogs map[string]string
	// keepAliveEvery is how often an idle transaction on the instance sends
	// a trivial statement.
	keepAliveEvery time.Duration
	// leaving are the statements and transactions a cancelled caller went
	// on without: each channel is closed when its connection is free.
	leaving []<-chan struct{}
	// codePages maps a collation, lower-cased, to the code points the
	// server said its code page holds.
	codePages map[string][]int
}

// left records a statement its cancelled caller went on without, if there
// is one, and passes the error through.
func (s *Server) left(err error, left <-chan struct{}) error {
	if left != nil {
		s.mu.Lock()
		s.leaving = append(s.leaving, left)
		s.mu.Unlock()
	}
	return err
}

// Connect attaches the instance under a name and proves it answers. The name
// is scoot's own: lower-case letters, digits and underscores. An instance
// that cannot be reached, refuses the login or fails the certificate check
// returns an *Error.
func Connect(ctx context.Context, db *duck.DB, name string, cfg Config) (*Server, error) {
	if !plainName(name) {
		return nil, fmt.Errorf("%q is not a connection name", name)
	}
	s := &Server{db: db, name: name, cfg: cfg, catalogs: map[string]string{}, keepAliveEvery: keepAliveEvery}
	// No statement timeout: the lock wait and the caller's own deadline are
	// the bounds.
	if _, err := db.ExecContext(ctx, "SET GLOBAL mssql_query_timeout = 0"); err != nil {
		return nil, asError(err)
	}
	// Every insert of more than one row goes by the bulk path, which sends
	// each value's own bytes. Left alone, the extension writes an insert of
	// 1,000 rows or fewer as INSERT ... VALUES statements, and a T-SQL
	// literal loses a subnormal float, the sign of a negative zero, and a
	// backslash before a line break in a string (all measured). 1 is the
	// lowest the setting goes; BulkInsert deals with a single row itself.
	if _, err := db.ExecContext(ctx, "SET GLOBAL mssql_insert_bcp_threshold = 1"); err != nil {
		return nil, asError(err)
	}
	if err := s.attach(ctx, name, cfg.Database); err != nil {
		return nil, err
	}
	s.catalogs[strings.ToLower(cfg.Database)] = name
	if _, err := s.Query(ctx, "SELECT 1 AS ok"); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// attach creates the secret and attaches one database of the instance. The
// credentials go in a secret, never in the ATTACH text.
func (s *Server) attach(ctx context.Context, name, database string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "CREATE OR REPLACE SECRET %s (TYPE mssql, host %s, port %d, database %s, user %s, password %s, trust_server_certificate %t",
		name, literal(s.cfg.Host), s.cfg.Port, literal(database), literal(s.cfg.User), literal(s.cfg.Password), s.cfg.TrustServerCertificate)
	if s.cfg.HostNameInCertificate != "" {
		fmt.Fprintf(&b, ", host_name_in_certificate %s", literal(s.cfg.HostNameInCertificate))
	}
	b.WriteString(")")
	if _, err := s.db.ExecContext(ctx, b.String()); err != nil {
		return asError(err)
	}
	if _, err := s.db.ExecContext(ctx, fmt.Sprintf("ATTACH '' AS %s (TYPE mssql, SECRET %s)", name, name)); err != nil {
		s.db.ExecContext(context.WithoutCancel(ctx), "DROP SECRET IF EXISTS "+name)
		return asError(err)
	}
	return nil
}

// Close detaches the instance. Transactions begun on it must be finished
// first. While a statement a cancelled caller went on without is still in
// flight, Close returns at once and the instance is detached when the last
// one ends.
func (s *Server) Close() {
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
		s.db.ExecContext(ctx, "DETACH DATABASE IF EXISTS "+name)
		s.db.ExecContext(ctx, "DROP SECRET IF EXISTS "+name)
	}
	s.catalogs = map[string]string{}
}

// cleanupTimeout bounds the statements that tidy up after a failure or a
// cancellation, which run whatever became of the caller's context.
const cleanupTimeout = 10 * time.Second

// Database is the database the connection opens in.
func (s *Server) Database() string { return s.cfg.Database }

// Exec runs a statement that returns no rows, on a pooled connection.
func (s *Server) Exec(ctx context.Context, tsql string) (int64, error) {
	n, err, left := execOn(ctx, s.db, s.db, s.name, tsql)
	return n, s.left(err, left)
}

// Query runs a statement and returns all its rows, on a pooled connection.
func (s *Server) Query(ctx context.Context, tsql string) ([][]any, error) {
	rows, err, left := queryOn(ctx, s.db, s.db, s.name, tsql)
	return rows, s.left(err, left)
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

// querier is what *sql.DB and *sql.Conn share.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// traceKey carries the function that is told each statement.
type traceKey struct{}

// WithTrace returns a context under which each statement scoot sends, T-SQL
// or the DuckDB statement that carries it, is first given to fn. fn may be
// called from several goroutines. Credentials are never traced: they go in
// a secret, which is not a statement anyone is told.
func WithTrace(ctx context.Context, fn func(statement string)) context.Context {
	return context.WithValue(ctx, traceKey{}, fn)
}

func trace(ctx context.Context, statement string) {
	if fn, ok := ctx.Value(traceKey{}).(func(string)); ok {
		fn(statement)
	}
}

// execOn and queryOn run one statement on q, a connection of db or db
// itself. The channel they return is nil unless the caller was cancelled and
// went on without the statement (duck.Await): it is closed when the
// statement ends and q is free again.
func execOn(ctx context.Context, db *duck.DB, q querier, name, tsql string) (int64, error, <-chan struct{}) {
	trace(ctx, tsql)
	n, err, left := duck.Await(ctx, db, func() (int64, error) {
		var n int64
		rows, err := q.QueryContext(ctx, fmt.Sprintf("SELECT mssql_exec('%s', ?)", name), tsql)
		if err != nil {
			return 0, err
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(&n); err != nil {
				return 0, err
			}
		}
		return n, rows.Err()
	})
	return n, asError(err), left
}

func queryOn(ctx context.Context, db *duck.DB, q querier, name, tsql string) ([][]any, error, <-chan struct{}) {
	trace(ctx, tsql)
	out, err, left := duck.Await(ctx, db, func() ([][]any, error) {
		rows, err := q.QueryContext(ctx, fmt.Sprintf("SELECT * FROM mssql_scan('%s', ?)", name), tsql)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		out := [][]any{}
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return nil, err
			}
			out = append(out, vals)
		}
		return out, rows.Err()
	})
	return out, asError(err), left
}

// Stage reads the rows of a statement into a new DuckDB table, as one
// stream, and returns how many it read. The rows so far are counted into
// the context's counter (duck.CountRows).
func (s *Server) Stage(ctx context.Context, duckTable, tsql string) (int64, error) {
	trace(ctx, tsql)
	n, err, left := duck.Await(ctx, s.db, func() (n int64, err error) {
		err = s.db.QueryRowContext(ctx,
			fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM mssql_scan('%s', ?) WHERE %s", quoteDuck(duckTable), s.name, duck.RowCounter), tsql).Scan(&n)
		return n, err
	})
	return n, s.left(asError(err), left)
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
		quoted[i] = quoteDuck(c)
	}
	single := rows == 1
	if single {
		duckQuery = "SELECT q.* FROM (" + duckQuery + ") AS q, range(2)"
	}
	insert := fmt.Sprintf("INSERT INTO %s.%s.%s (%s) %s", catalog, quoteDuck(schema), quoteDuck(table), strings.Join(quoted, ", "), duckQuery)
	trace(ctx, insert)
	// A cancelled caller goes on without an insert the server is silent on;
	// the insert then fails or rolls back on its own.
	n, err, left := duck.Await(ctx, s.db, func() (int64, error) { return s.insert(ctx, insert) })
	if err != nil || !single {
		return n, s.left(err, left)
	}
	deleted, err := s.Exec(ctx, "DELETE TOP (1) FROM "+Quote(database)+"."+Quote(schema)+"."+Quote(table))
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
	conn.ExecContext(ctx, "ROLLBACK")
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
		return "", err
	}
	s.catalogs[key] = name
	return name, nil
}

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func quoteDuck(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// Literal writes a string as a T-SQL Unicode literal.
func Literal(s string) string { return "N'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Quote writes a name as a T-SQL bracketed identifier.
func Quote(name string) string { return "[" + strings.ReplaceAll(name, "]", "]]") + "]" }

func plainName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
