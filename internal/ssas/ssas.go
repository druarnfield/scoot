// Package ssas reads an SSAS source for the engine: it is the only caller of
// the XMLA client outside tests, and it owns the table function through
// which the rows the client read reach DuckDB (SSAS spec #123, sections 8
// and 14, and ADR 0010).
//
// The order is fixed. Open logs in; Query sends a statement and returns once
// its schema block is read, so its columns are known before any row; only
// then does Stage start the DuckDB statement that reads the rows.
package ssas

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/xmla"
)

// Config is how to reach one SSAS database.
type Config struct {
	Host string
	// Exactly one of Port and Instance is set.
	Port     int
	Instance string
	Database string
	// User is the Windows account as a source file writes it: DOMAIN\user
	// or user@domain.
	User     string
	Password string
}

// splitUser splits an account written as Windows writes it into the user
// and the domain the XMLA client takes. DOMAIN\user is split at its first
// backslash; user@domain is one name, with no domain beside it.
func splitUser(written string) (user, domain string) {
	if domain, user, found := strings.Cut(written, `\`); found {
		return user, domain
	}
	return written, ""
}

// Connection is one connection to an SSAS database: one socket, one login
// and one session. It runs one statement at a time and is not safe for
// concurrent use.
type Connection struct {
	conn *xmla.Conn
	// socket is the connection's socket, kept so that a read in flight can
	// be ended from another goroutine.
	socket socket
	// addr is the host and port of the socket, and user and database are
	// the configuration's, for what an error says.
	addr, user, database string
	// statement is the statement whose rows are open, if any.
	statement *Statement
}

// socket holds the socket the client dialled.
type socket struct {
	mu sync.Mutex
	nc net.Conn
}

// abort ends any read or write in flight on the socket, now and from now
// on. It is safe from any goroutine; the connection is of no use afterwards.
func (s *socket) abort() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nc != nil {
		_ = s.nc.SetDeadline(time.Unix(1, 0))
	}
}

// Open connects and logs in, once. The error of a failed attempt says in
// scoot's words which step failed, and holds the XMLA client's.
func Open(ctx context.Context, cfg Config) (*Connection, error) {
	c := &Connection{user: cfg.User, database: cfg.Database}
	connected := false
	user, domain := splitUser(cfg.User)
	conn, err := xmla.Open(ctx, xmla.Config{
		Host: cfg.Host, Port: cfg.Port, Instance: cfg.Instance, Database: cfg.Database,
		User: user, Domain: domain, Password: cfg.Password,
		Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// The lookup of an instance dials first; the last socket
			// dialled is the connection's.
			nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			c.addr, connected = addr, err == nil
			if err != nil {
				return nil, err
			}
			c.socket.mu.Lock()
			c.socket.nc = nc
			c.socket.mu.Unlock()
			return nc, nil
		},
	})
	if err != nil {
		return nil, openFailure(cfg, c.addr, connected, err)
	}
	c.conn = conn
	return c, nil
}

// Close ends the session and closes the socket. A statement whose rows were
// not read to their end is closed with it.
func (c *Connection) Close() {
	if c.statement != nil {
		c.statement.Close()
	}
	_ = c.conn.Close()
}

// Statement is one statement the server accepted, at the end of its schema
// block: its columns are known and none of its rows is read.
type Statement struct {
	conn    *Connection
	rows    *xmla.Rows
	columns []source.Column
	staged  bool
	// sent is when the statement was sent, and limit its time limit from
	// then until its last row is read; zero is no limit. release gives up
	// the context the limit is kept by.
	sent    time.Time
	limit   time.Duration
	release context.CancelFunc
}

// TimeLimitError is why a statement that ran past its time limit ended.
// errors.Is holds for context.DeadlineExceeded.
type TimeLimitError struct{ Limit time.Duration }

func (e *TimeLimitError) Error() string {
	return fmt.Sprintf("the statement ran past its time limit of %s", e.Limit)
}

func (e *TimeLimitError) Is(target error) bool { return target == context.DeadlineExceeded }

// Query sends one statement, DAX or MDX, as written, and returns once the
// schema block of its response is read. The statement before it must have
// been staged or closed. Cancelling the context ends the wait by ending the
// connection.
func (c *Connection) Query(ctx context.Context, statement string) (*Statement, error) {
	return c.query(ctx, statement, 0)
}

// query is Query under a time limit, when one is given: it runs from now
// until the statement's last row is read or the statement is closed.
func (c *Connection) query(ctx context.Context, statement string, limit time.Duration) (*Statement, error) {
	if c.statement != nil {
		return nil, errors.New("ssas: query while the statement before it is still open")
	}
	sent, release := time.Now(), context.CancelFunc(func() {})
	if limit > 0 {
		// The client keeps the context for the life of the statement, so
		// the limit covers the rows as well as the wait for them.
		ctx, release = context.WithDeadlineCause(ctx, sent.Add(limit), &TimeLimitError{Limit: limit})
	}
	duck.Trace(ctx, statement)
	stop := context.AfterFunc(ctx, c.socket.abort)
	rows, err := c.conn.Query(ctx, statement)
	stop()
	if err != nil {
		err = cancelled(ctx, c.statementFailure(err))
		release()
		return nil, err
	}
	st := &Statement{
		conn: c, rows: rows, columns: make([]source.Column, len(rows.Columns())),
		sent: sent, limit: limit, release: release,
	}
	for i, col := range rows.Columns() {
		st.columns[i] = source.Column{Name: col.Name, Type: col.XSDType, Nullable: true}
	}
	c.statement = st
	return st, nil
}

// fixedStatement is what Check sends: it reads nothing of the database and
// every server answers it.
const fixedStatement = `EVALUATE ROW("ok", 1)`

// Check runs one fixed statement and reads its answer to the end. It is how
// a database that cannot be opened is found, since the login does not name
// one.
func (c *Connection) Check(ctx context.Context) error {
	st, err := c.Query(ctx, fixedStatement)
	if err != nil {
		return err
	}
	defer st.Close()
	for st.rows.Next() {
	}
	return c.statementFailure(st.rows.Err())
}

// Columns are the statement's columns in the order of its schema block: each
// under the name the server gave it, with the XML Schema type its schema
// block declares as written ("xsd:long"), or no type when it declares none.
func (s *Statement) Columns() []source.Column { return s.columns }

// Close gives the statement up. Rows left unread leave the connection of no
// further use.
func (s *Statement) Close() {
	if s.conn.statement == s {
		s.conn.statement = nil
		_ = s.rows.Close()
		s.release()
	}
}

// cancelled makes an error met under a cancelled context say so: the socket
// was ended on purpose, and what the client reports is how that looked.
func cancelled(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil && !errors.Is(err, cause) {
		return fmt.Errorf("%w: %w", cause, err)
	}
	return err
}
