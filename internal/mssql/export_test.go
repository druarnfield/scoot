package mssql

import (
	"context"
	"database/sql"
	"time"
)

// KeepAliveEvery makes the transactions begun on the instance from now on
// send their trivial statement at the given interval instead of each minute.
func (s *Server) KeepAliveEvery(d time.Duration) { s.keepAliveEvery = d }

// KeepAliveWait makes the transactions begun on the instance from now on
// take the connection as lost when a keep-alive goes unanswered for the
// given time, instead of a minute.
func (s *Server) KeepAliveWait(d time.Duration) { s.keepAliveWait = d }

// EndWait makes the transactions begun on the instance from now on wait the
// given time for the server to answer a Commit or a Rollback, instead of
// ten seconds, before the connection is closed under it.
func (s *Server) EndWait(d time.Duration) { s.endWait = d }

// Sent runs do as a statement of the transaction is run: do stands for the
// driver's call, which a test has return what it likes when it likes.
func (tx *Tx) Sent(ctx context.Context, do func() error) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if err := tx.ready(); err != nil {
		return err
	}
	return tx.sent(ctx, do)
}

// Run runs do as a statement on a pooled connection is run: do stands for
// the driver's call on that connection.
func (s *Server) Run(ctx context.Context, do func() error) error {
	return s.run(ctx, reading, func(*sql.Conn) error { return do() })
}
