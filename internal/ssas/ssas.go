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
	// statement is the statement whose rows are open, if any.
	statement *Statement
}

// Open connects and logs in. The error of a failed attempt is the XMLA
// client's.
func Open(ctx context.Context, cfg Config) (*Connection, error) {
	user, domain := splitUser(cfg.User)
	conn, err := xmla.Open(ctx, xmla.Config{
		Host: cfg.Host, Port: cfg.Port, Instance: cfg.Instance, Database: cfg.Database,
		User: user, Domain: domain, Password: cfg.Password,
	})
	if err != nil {
		return nil, err
	}
	return &Connection{conn: conn}, nil
}

// Close ends the session and closes the socket. A statement whose rows were
// not read to their end is closed with it.
func (c *Connection) Close() {
	if c.statement != nil {
		c.statement.Close()
	}
	_ = c.conn.Close()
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
	// ctx is the statement's own context, from the moment it was sent
	// until it is closed. It carries the time limit, and the XMLA client
	// closes the socket when it ends. stop ends it with a cause.
	ctx  context.Context
	stop context.CancelCauseFunc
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
func (c *Connection) Query(ctx context.Context, statement string, limit time.Duration) (*Statement, error) {
	if c.statement != nil {
		return nil, errors.New("ssas: query while the statement before it is still open")
	}
	duck.Trace(ctx, statement)
	timed, release := context.WithTimeoutCause(ctx, limit, &TimeLimitError{Limit: limit})
	own, stop := context.WithCancelCause(timed)
	st := &Statement{conn: c, ctx: own, stop: func(cause error) {
		stop(cause)
		release()
	}}
	rows, err := c.conn.Query(own, statement)
	if err != nil {
		err = stopped(context.Cause(own), err)
		st.stop(nil)
		return nil, err
	}
	st.rows, st.columns = rows, make([]source.Column, len(rows.Columns()))
	for i, col := range rows.Columns() {
		st.columns[i] = source.Column{Name: col.Name, Type: col.XSDType, Nullable: true}
	}
	c.statement = st
	return st, nil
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
