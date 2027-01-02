// Package ssas reads an SSAS source for the engine: it is the only caller of
// the XMLA client outside tests. The rows the client reads reach DuckDB
// through the shared table function, package tablefunc (ADR 0015), which
// this package's reader feeds a decoded batch at a time (SSAS spec #123,
// sections 8 and 14).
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
	// ResponseEncoding is what each statement's reply is asked to come
	// as: text when nothing is said (the SSAS reader spec #581, section
	// 8). It says what is asked: each reply is read as what it came as. A
	// values statement and a read of columns are asked as text whatever it
	// says (section 7).
	ResponseEncoding ResponseEncoding
	// Trace, when set, is called with the plaintext of every frame the
	// connection sends and receives. Nothing in it is redacted.
	Trace func(TraceEvent)
}

// ResponseEncoding is a response encoding: what a statement's reply is asked
// to come as. Its zero value is ResponseText.
type ResponseEncoding int

const (
	// ResponseText asks for text XML.
	ResponseText ResponseEncoding = iota
	// ResponseBinary asks for binary XML.
	ResponseBinary
)

// String is the response encoding as a source file writes it.
func (e ResponseEncoding) String() string { return e.asked().String() }

// asked is the response encoding as the XMLA client takes it.
func (e ResponseEncoding) asked() xmla.Encoding {
	if e == ResponseBinary {
		return xmla.Binary
	}
	return xmla.Text
}

// TraceEvent is one frame the connection sent or received, above the seal.
// Nothing is redacted. Bytes is valid only during the call.
type TraceEvent struct {
	Time     time.Time
	Sent     bool
	Activity string // lookup, login, statement or close
	Bytes    []byte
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
	// addr is the host and port of the socket, and user and database are
	// the configuration's, for what an error says.
	addr, user, database string
	// statement is the statement whose rows are open, if any.
	statement *Statement
	// cfg is how the connection was opened, and is opened again.
	cfg Config
	// failed is how many attempts to open it failed before it opened.
	failed int
}

// Open connects and logs in, once. The error of a failed attempt says in
// scoot's words which step failed, and holds the XMLA client's.
func Open(ctx context.Context, cfg Config) (*Connection, error) {
	c := &Connection{user: cfg.User, database: cfg.Database, cfg: cfg}
	connected := false
	user, domain := splitUser(cfg.User)
	dial := dialOf(ctx)
	conn, err := xmla.Open(ctx, xmla.Config{
		Host: cfg.Host, Port: cfg.Port, Instance: cfg.Instance, Database: cfg.Database,
		User: user, Domain: domain, Password: cfg.Password, Trace: traceHook(cfg.Trace),
		Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// The lookup of an instance dials first; the last address
			// dialled is the connection's.
			nc, err := dial(ctx, network, addr)
			c.addr, connected = addr, err == nil
			return nc, err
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
	if c.conn != nil {
		_ = c.conn.Close()
	}
}

// TimeLimitError is the error of a statement stopped because it reached
// its time limit. It is a deadline, never a cancel: errors.Is holds of
// context.DeadlineExceeded.
type TimeLimitError struct {
	// Limit is the time limit the statement was sent under.
	Limit time.Duration
}

func (e *TimeLimitError) Error() string {
	limit := e.Limit.String()
	switch minutes := e.Limit / time.Minute; {
	case e.Limit == time.Minute:
		limit = "1 minute"
	case e.Limit%time.Minute == 0:
		limit = fmt.Sprintf("%d minutes", minutes)
	}
	return "the statement reached its time limit of " + limit + " and was stopped"
}

// Is makes the time limit a deadline to errors.Is.
func (e *TimeLimitError) Is(target error) bool { return target == context.DeadlineExceeded }

// Statement is one statement the server accepted, at the end of its schema
// block: its columns are known and none of its rows is read.
type Statement struct {
	conn    *Connection
	rows    *xmla.Rows
	columns []source.Column
	staged  bool
	// empty says an MDX extract has no row, in this chunk or any other, and
	// given is then its columns, those no schema block said among them.
	empty bool
	given []xmla.Column
	// ctx is the statement's own context, from the moment it was sent
	// until it is closed. It carries the time limit, and the XMLA client
	// closes the socket when it ends. stop ends it with a cause.
	ctx  context.Context
	stop context.CancelCauseFunc
	// sent is when the statement was sent.
	sent time.Time
}

// Query sends one statement, DAX or MDX, as written, and returns once the
// schema block of its response is read. The statement before it must have
// been staged or closed.
//
// The limit is the statement's time limit: it runs from now until the last
// row is read, through Stage and whatever happens between, and a statement
// that reaches it is stopped with a *TimeLimitError. Cancelling the context
// stops the statement too, here and for as long as its rows are open. Either
// way the socket is closed and the connection is of no further use.
//
// The reply is asked in the connection's response encoding.
func (c *Connection) Query(ctx context.Context, statement string, limit time.Duration) (*Statement, error) {
	return c.query(ctx, statement, limit, c.cfg.ResponseEncoding.asked())
}

// queryAsText is Query with the reply asked as text whatever the connection
// says: for a values statement and a read of columns.
func (c *Connection) queryAsText(ctx context.Context, statement string, limit time.Duration) (*Statement, error) {
	return c.query(ctx, statement, limit, ResponseText.asked())
}

func (c *Connection) query(ctx context.Context, statement string, limit time.Duration, as xmla.Encoding) (*Statement, error) {
	if c.statement != nil {
		return nil, errors.New("ssas: query while the statement before it is still open")
	}
	duck.Trace(ctx, statement)
	timed, release := context.WithTimeoutCause(ctx, limit, &TimeLimitError{Limit: limit})
	own, stop := context.WithCancelCause(timed)
	st := &Statement{conn: c, ctx: own, sent: time.Now(), stop: func(cause error) {
		stop(cause)
		release()
	}}
	rows, err := c.conn.QueryAs(own, statement, as)
	if err != nil {
		err = stopped(context.Cause(own), c.statementFailure(err))
		st.stop(nil)
		return nil, err
	}
	st.rows, st.columns = rows, sourceColumns(rows.Columns())
	c.statement = st
	return st, nil
}

// sourceColumns are a statement's columns as a source gives them.
func sourceColumns(columns []xmla.Column) []source.Column {
	out := make([]source.Column, len(columns))
	for i, col := range columns {
		out[i] = source.Column{Name: col.Name, Type: col.XSDType, Nullable: true}
	}
	return out
}

// fixedStatement is what Check sends: it reads nothing of the database and
// every server answers it.
const fixedStatement = `EVALUATE ROW("ok", 1)`

// Check runs one fixed statement and reads its answer to the end. It is how
// a database that cannot be opened is found, since the login does not name
// one. The limit is the statement's time limit, as for Query: it runs until
// the answer is read to its end.
func (c *Connection) Check(ctx context.Context, limit time.Duration) error {
	st, err := c.Query(ctx, fixedStatement, limit)
	if err != nil {
		return err
	}
	defer st.Close()
	for st.rows.Next() {
	}
	if err := st.rows.Err(); err != nil {
		return stopped(context.Cause(st.ctx), c.statementFailure(err))
	}
	return nil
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
		s.stop(nil)
	}
}

// stopped is the error of a statement that failed with err under a context
// that had ended with this cause, or nil when it had not. The time limit is
// its own error. Any other cause is a cancel: the socket was closed on
// purpose, and what the client reports is how that looked.
func stopped(cause, err error) error {
	var limit *TimeLimitError
	switch {
	case cause == nil:
		return err
	case errors.As(cause, &limit):
		return limit
	case errors.Is(err, cause):
		return err
	}
	return fmt.Errorf("%w: %w", cause, err)
}

// traceHook adapts the caller's hook to the XMLA client's; nil stays nil.
func traceHook(hook func(TraceEvent)) func(xmla.TraceEvent) {
	if hook == nil {
		return nil
	}
	return func(ev xmla.TraceEvent) {
		hook(TraceEvent{Time: ev.Time, Sent: ev.Sent, Activity: ev.Activity.String(), Bytes: ev.Bytes})
	}
}
