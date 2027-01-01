package mssql

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// Querier runs a statement on SQL Server and returns all its rows: a
// Session, a Server or a Tx. It is for the few rows of a metadata read.
type Querier interface {
	Query(ctx context.Context, tsql string) ([][]any, error)
}

// packetSize is the size of a TDS packet scoot asks for. It is fixed, and is
// not a setting: the SQL Server read floor was measured at it.
const packetSize = 16 << 10

// Session is one connection to a SQL Server instance through go-mssqldb, for
// one pipeline run's read of a source: it is opened fresh, carries one
// extract and is never pooled or used again after a cancel or an error. One
// statement runs on it at a time. Every login and statement goes on this one
// connection of the driver's own, with no database/sql above it, so nothing
// is ever sent a second time (ADR 0018).
type Session struct {
	db  *duck.DB
	cfg Config

	// mu holds the connection for the statement that runs on it.
	mu   sync.Mutex
	conn *mssqldb.Conn
	// socket is the one under conn, which scoot closes when the driver does
	// not come back from the server.
	socket *socket
	// reading is the cancel of the read in flight, when there is one.
	reading atomic.Pointer[context.CancelFunc]
}

// settings is what go-mssqldb is given: the author's values as a value,
// never as a connection URL, so no error can repeat a password in an escaped
// form (ADR 0018). The rest is set on every connection and none of it is a
// setting, but for the encryption keys (encryption.go). With none of those the
// whole session is encrypted and the certificate checked: both are written
// out, since the driver's defaults encrypt the login alone and check nothing.
// Packets are 16 K. No connection timeout is set: a read has no time limit.
func settings(cfg Config) (msdsn.Config, error) {
	encryption, tls, err := cfg.tlsSettings()
	if err != nil {
		return msdsn.Config{}, err
	}
	user, password, err := cfg.login()
	if err != nil {
		return msdsn.Config{}, err
	}
	return msdsn.Config{
		Host: cfg.Host, Port: uint64(cfg.Port), Database: cfg.Database, User: user, Password: password,
		Encryption: encryption, TLSConfig: tls, TrustServerCertificate: cfg.TrustServerCertificate,
		HostInCertificateProvided: cfg.HostNameInCertificate != "",
		AppName:                   "scoot",
		Protocols:                 []string{"tcp"},
		PacketSize:                packetSize,
		// The driver's own, which a connection string would have given.
		DialTimeout: 15 * time.Second,
		KeepAlive:   30 * time.Second,
		// The client's host name, which HOST_NAME() gives and a run records.
		Workstation: workstation(),
		// One connection, so there is no other to send a statement again on.
		DisableRetry: true,
	}, nil
}

// OpenSession opens a connection and proves the instance answers a trivial
// query. db is the DuckDB its reads are staged in. The error is an *Error:
// LoginRefused says whether the server refused the login, and anything else
// is that scoot could not connect.
func OpenSession(ctx context.Context, db *duck.DB, cfg Config) (*Session, error) {
	s := &Session{db: db, cfg: cfg}
	c, err := settings(cfg)
	if err != nil {
		return nil, s.failed(ctx, err, connecting)
	}
	conn, socket, err := connect(ctx, c)
	if err != nil {
		return nil, s.failed(ctx, err, connecting)
	}
	s.conn, s.socket = conn, socket
	if _, err := s.Query(ctx, "SELECT 1 AS ok"); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the connection. A read still in flight on it, whose driver has
// not come back from the server, has its socket closed under it first.
// Closing a nil Session does nothing.
func (s *Session) Close() {
	if s == nil {
		return
	}
	if cancel := s.reading.Load(); cancel != nil {
		(*cancel)()
	}
	if !s.mu.TryLock() {
		s.socket.cut()
		s.mu.Lock()
	}
	defer s.mu.Unlock()
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
}

// errClosed is the error of a statement on a connection that is closed.
var errClosed = errors.New("the connection to the SQL Server is closed")

// Query runs a statement, as the text it is given, and returns the rows of
// its first result, each value as the driver gives it. The rest of the reply
// is read too: a batch can fail after its first rows. It is for the few rows
// of a metadata read: an extract's rows never pass through it.
func (s *Session) Query(ctx context.Context, tsql string) ([][]any, error) {
	duck.Trace(ctx, tsql)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil, &Error{Text: errClosed.Error(), Cause: errClosed}
	}
	defer s.cutWhenSilent(ctx)()
	rows, err := query(ctx, s.conn, tsql)
	if err != nil {
		return nil, s.failed(ctx, err, reading)
	}
	out := [][]any{}
	first := true
	for {
		vals := make([]driver.Value, len(rows.Columns()))
		err := rows.Next(vals)
		if err == nil {
			if first {
				row := make([]any, len(vals))
				for i, v := range vals {
					row[i] = v
				}
				out = append(out, row)
			}
			continue
		}
		if errors.Is(err, io.EOF) && rows.HasNextResultSet() && rows.NextResultSet() == nil {
			first = false
			continue
		}
		closed := rows.Close()
		switch {
		case !errors.Is(err, io.EOF):
			return nil, s.failed(ctx, err, reading)
		case closed != nil:
			return nil, s.failed(ctx, closed, reading)
		}
		return out, nil
	}
}

// query sends a statement with no parameters, which the driver sends as the
// batch it is, and gives the driver's own rows.
func query(ctx context.Context, conn *mssqldb.Conn, tsql string) (driver.RowsNextResultSet, error) {
	stmt, err := conn.PrepareContext(ctx, tsql)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.(driver.StmtQueryContext).QueryContext(ctx, nil)
	if err != nil {
		return nil, err
	}
	return rows.(driver.RowsNextResultSet), nil
}

// cancelWait is how long a read that was stopped, of rows or of metadata,
// waits for the driver to finish with the server before it returns without
// it. The connection is closed either way. The driver itself waits for the
// server to confirm a cancel for 5 seconds, and then for 5 more.
const cancelWait = 2 * time.Second

// cutWhenSilent closes the socket under a statement whose context is done,
// once the server has had cancelWait to confirm the cancel, at which the
// driver returns. It is on until the function it returns is called, when the
// statement has ended.
func (s *Session) cutWhenSilent(ctx context.Context) (ended func()) {
	end := cutUnconfirmed(ctx, s.socket, cancelWait)
	return func() { end() }
}

// errNoResult is the error of a statement that returned no rows at all.
var errNoResult = errors.New("the statement returned no result: a source query is one statement that returns rows")

// Stage reads the rows of a statement into a new DuckDB table, as one
// statement and one stream on the connection, and returns how many it read.
// The statement is sent as written. The driver hands each value's bytes to
// scoot's decoders (Decoder), which fill the batches of the shared table
// function, and one DuckDB statement makes the table of them, each column in
// the DuckDB type it has always been staged in. char says which columns of
// the result its description names a char (Decoder.Char). A column of a
// type with no decoder is refused, by name, before a row is read. The rows
// so far are counted into the context's counter (duck.CountRows).
//
// A cancelled context ends it promptly: the sink stops waiting and the
// driver sends the server its attention.
func (s *Session) Stage(ctx context.Context, duckTable, tsql string, char []bool) (int64, error) {
	duck.Trace(ctx, tsql)
	r := newReader(ctx, s, tsql, &Decoder{Char: char})
	defer r.cancel()
	s.reading.Store(&r.cancel)
	defer s.reading.Store(nil)
	// Until the result's columns are known only the driver can say that the
	// read has ended.
	defer s.cutWhenSilent(ctx)()
	go r.feed()
	select {
	case <-r.ready:
	case <-r.finished:
		// The statement ended before it had a result's columns: nothing
		// was asked of DuckDB.
		err := r.err
		if err == nil {
			err = errNoResult
		}
		return 0, s.failed(ctx, err, reading)
	}
	n, err := tablefunc.Run(ctx, s.db, tablefunc.Statement{Table: duckTable, Select: r.dec.Select()}, r.dec.Columns(), r)
	r.Stop()
	select {
	case <-r.finished:
	case <-time.After(cancelWait):
		// The driver has not come back from the server. Nothing waits for
		// it: its socket is closed, which ends the wait, and the connection
		// is closed after a read that failed.
		s.socket.cut()
		if err == nil {
			err = errors.New("the SQL Server driver did not finish the read")
		}
	}
	if err != nil {
		return 0, s.readFailed(ctx, err, r.rows.Load())
	}
	return n, nil
}

// reader is the read as the shared table function asks for it, a batch at a
// time, of rows the driver pushes at a sink as they arrive: the statement
// runs on a goroutine of its own and the driver's goroutine waits, at the
// row that fills a batch, for the next.
type reader struct {
	// ctx is the read's own: the driver is given it with the sink, and the
	// sink waits on it and on nothing else (Decoder).
	ctx       context.Context
	cancel    context.CancelFunc
	s         *Session
	statement string
	dec       *Decoder

	// ready is closed when the result's columns are known.
	ready chan struct{}
	next  chan *tablefunc.Batch
	// full is sent to when the batch in hand is full and rows remain.
	full     chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once
	// finished is closed when the statement's goroutine has returned, and
	// err is then how the statement ended.
	finished chan struct{}
	err      error
	rows     atomic.Int64
}

var errStopped = errors.New("the DuckDB statement stopped reading")

func newReader(ctx context.Context, s *Session, statement string, dec *Decoder) *reader {
	r := &reader{
		s: s, statement: statement, dec: dec,
		ready: make(chan struct{}), next: make(chan *tablefunc.Batch), full: make(chan struct{}),
		stopped: make(chan struct{}), finished: make(chan struct{}),
	}
	r.ctx, r.cancel = context.WithCancel(ctx)
	return r
}

// Read fills one batch.
func (r *reader) Read(b *tablefunc.Batch) (bool, error) {
	select {
	case r.next <- b:
	case <-r.finished:
		return false, r.err
	case <-r.stopped:
		return false, errStopped
	}
	select {
	case <-r.full:
		return true, nil
	case <-r.finished:
		return false, r.err
	case <-r.stopped:
		return false, errStopped
	}
}

// Stop ends the read: the context it runs under is cancelled, at which the
// sink stops waiting and the driver sends the server its attention.
func (r *reader) Stop() {
	r.stopOnce.Do(func() {
		close(r.stopped)
		r.cancel()
	})
}

// take waits for the batch the next rows go to.
func (r *reader) take() (*tablefunc.Batch, error) {
	select {
	case b := <-r.next:
		r.dec.Into(b)
		return b, nil
	case <-r.ctx.Done():
		return nil, context.Cause(r.ctx)
	}
}

// feed runs the statement with the decoder as its sink. It holds the
// connection until the statement has ended.
func (r *reader) feed() {
	defer close(r.finished)
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var (
		batch *tablefunc.Batch
		rows  int64
	)
	r.dec.Ready = func() (err error) {
		close(r.ready)
		batch, err = r.take()
		return err
	}
	r.dec.AfterRow = func() (err error) {
		rows++
		if !batch.Full() {
			return nil
		}
		r.rows.Store(rows)
		select {
		case r.full <- struct{}{}:
		case <-r.ctx.Done():
			return context.Cause(r.ctx)
		}
		batch, err = r.take()
		return err
	}
	r.err = r.run()
	r.rows.Store(rows)
	if r.err == nil && r.ctx.Err() != nil {
		// Once the context is done the read never ends as if whole.
		r.err = context.Cause(r.ctx)
	}
}

// run sends the statement and reads its whole reply into the sink.
func (r *reader) run() error {
	conn := r.s.conn
	if conn == nil {
		return errClosed
	}
	rows, err := query(mssqldb.WithRawRows(r.ctx, r.dec), conn, r.statement)
	if err != nil {
		return err
	}
	for {
		err := rows.Next(nil)
		if err == nil {
			_ = rows.Close()
			return errors.New("the driver made a row of its own")
		}
		if errors.Is(err, io.EOF) && rows.HasNextResultSet() && rows.NextResultSet() == nil {
			continue
		}
		closed := rows.Close()
		if !errors.Is(err, io.EOF) {
			return err
		}
		return closed
	}
}

// hostName is the name of the machine scoot runs on. A test stands in for it.
var hostName = os.Hostname

// workstation is the name of the machine scoot runs on, as a connection
// string would have given it to the driver, and never empty: Windows refuses
// the driver's NTLM login without one (issue #519).
func workstation() string {
	if name, _ := hostName(); name != "" {
		return name
	}
	return "localhost"
}
