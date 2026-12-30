package oracle

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	go_ora "github.com/sijms/go-ora/v3"
	"github.com/sijms/go-ora/v3/configurations"

	"github.com/druarnfield/scoot/internal/duck"
)

// Config is how to reach one Oracle database.
type Config struct {
	Host        string
	Port        int
	ServiceName string
	User        string
	Password    string

	// The encryption keys (ADR 0017). TCPS says the port is the listener's
	// TCPS one; the two after it are about its certificate.
	TCPS                   bool
	TrustServerCertificate bool
	// Wallet is a directory that holds an auto-login cwallet.sso. Its
	// certificates are trusted in place of the system's CAs. It is never
	// the login.
	Wallet string
	// NativeEncryption and DataIntegrity are each accepted, rejected,
	// requested or required; empty is accepted.
	NativeEncryption string
	DataIntegrity    string
}

// prefetchRows is how many rows the server sends at a time. It is fixed, and
// is not a setting (ADR 0015): past it whole tables were read no faster from an
// Oracle 15 ms away (docs/maintainers/oracle-rows-a-fetch.md). The driver can
// ask for 65,535 at most, and for more it asks for far fewer and says nothing.
const prefetchRows = 25_000

// Database is one connection to an Oracle database, for one pipeline run:
// it is opened fresh, carries one extract and is never pooled or used again
// after a cancel or an error. One statement runs on it at a time.
type Database struct {
	db  *duck.DB
	cfg Config
	// walletIsEmpty says the wallet was read and holds no certificate, so
	// the system's CAs are what is trusted.
	walletIsEmpty bool

	// mu holds the connection for the statement that runs on it.
	mu   sync.Mutex
	conn *go_ora.Connection
	// socket is the connection's own, which scoot closes under the driver
	// when the driver does not come back from the server.
	socket socket
	// described is the last query QueryColumns described, which the extract
	// of the same query need not describe again.
	described struct {
		sql     string
		columns []resultColumn
	}
}

// settings is what go-ora is given: the author's values as a value, never
// as a connection URL, so no error can repeat a password in an escaped form
// (ADR 0018). The rest is set on every connection and none of it is a
// setting: FAST LOGIN off, without which v3 hangs connecting to a release 23
// server; the prefetch; LOBs read inline, complete in their row. No SERVER
// LOCATION is sent: no time value comes from the driver.
func settings(cfg Config) (*configurations.ConnectionConfig, error) {
	// The driver's own defaults, from a constant that holds nothing of the
	// author's.
	c, err := configurations.ParseConfig("oracle://scoot:scoot@localhost:1521/scoot")
	if err != nil {
		return nil, err
	}
	c.Servers = []configurations.ServerAddr{{Addr: cfg.Host, Port: cfg.Port}}
	c.ServiceName = cfg.ServiceName
	c.UserID, c.Password = cfg.User, cfg.Password
	c.DBAPrivilege = configurations.NONE
	c.FastLogin = false
	c.PrefetchRows = prefetchRows
	c.Lob = configurations.INLINE
	return c, encrypt(c, cfg)
}

// opener is a connect of the driver's.
type opener func(ctx context.Context, c *configurations.ConnectionConfig) (driver.Conn, error)

// open is the driver's connect, through its connector, which also gives the
// connection the driver's coders for the values of an ordinary read.
func open(ctx context.Context, c *configurations.ConnectionConfig) (driver.Conn, error) {
	return go_ora.NewConnectorWithConfig(c).Connect(ctx)
}

// Connect opens a connection, puts its session at +00:00 and proves the
// database answers a trivial query. db is the DuckDB its reads are staged
// in. The error is an *Error: LoginRefused says whether the server refused
// the login, and anything else is that scoot could not connect.
func Connect(ctx context.Context, db *duck.DB, cfg Config) (*Database, error) {
	return connectBy(ctx, db, cfg, open)
}

// connectLimit bounds a connect: the dial, the login and the statements
// scoot sends before the connection is handed on, together. Without it a
// server that takes the connection and says nothing holds scoot for good:
// the driver bounds its dial alone. It is no setting, and a variable only so
// that a test shortens it.
var connectLimit = 30 * time.Second

// unanswered is the cause of a connect's context when connectLimit ran out,
// which is the server's failure and nobody's cancel.
type unanswered struct{ within time.Duration }

func (u *unanswered) Error() string {
	return fmt.Sprintf("the server did not answer within %s", u.within)
}

// connectBy is Connect through a connect of the driver's: a test gives one
// of its own.
func connectBy(ctx context.Context, db *duck.DB, cfg Config, open opener) (*Database, error) {
	d := &Database{db: db, cfg: cfg}
	ctx, done := context.WithTimeoutCause(ctx, connectLimit, &unanswered{within: connectLimit})
	defer done()
	if err := d.connect(ctx, open); err != nil {
		return nil, err
	}
	for _, statement := range []string{"ALTER SESSION SET TIME_ZONE = '+00:00'"} {
		duck.Trace(ctx, statement)
		ended := d.cutWhenSilent(ctx)
		_, err := d.conn.ExecContext(ctx, statement, nil)
		ended()
		if err != nil {
			// Worded before the connection is let go of, which is what says
			// that the login is through.
			err = d.failed(ctx, err, connecting)
			d.Close()
			return nil, err
		}
	}
	if _, err := d.Query(ctx, "SELECT 1 AS OK FROM DUAL"); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// connect is the driver's connect, with scoot standing after a panic in it:
// on an unpatched 19c that turns native network encryption on, go-ora
// panics while it sets up its cipher. That is a server scoot could not
// connect to, not a crash.
//
// A cancel closes the socket under it at once, and so does the limit of a
// connect running out: the driver waits for a TLS handshake with no regard
// for the context, and there is no session yet to end.
func (d *Database) connect(ctx context.Context, open opener) (err error) {
	defer context.AfterFunc(ctx, d.socket.cut)()
	c, err := settings(d.cfg)
	if err != nil {
		return &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: %v", d.address(), err), Cause: err}
	}
	d.walletIsEmpty = c.Wallet != nil && len(c.Wallet.Certificates) == 0
	c.Dialer = &d.socket
	defer func() {
		if r := recover(); r != nil {
			err = &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: the Oracle driver failed while connecting, which it does when native network encryption is turned on, by either side, with an unpatched Oracle 19c server (%s)", d.address(), d.cfg.levels())}
		}
	}()
	conn, err := open(ctx, c)
	if err != nil {
		return d.failed(ctx, err, connecting)
	}
	d.conn = conn.(*go_ora.Connection)
	return nil
}

// address is the server as a message names it.
func (d *Database) address() string { return fmt.Sprintf("%s:%d", d.cfg.Host, d.cfg.Port) }

// closeWait is how long Close waits for the server to answer the driver's
// goodbye. The driver itself waits for ever.
const closeWait = 2 * time.Second

// Close closes the connection. A statement still on it, whose driver has
// not come back from the server, has its socket closed under it first. With
// none on it the driver logs off, and a server that does not answer that in
// closeWait has the socket closed too: a server ends the session of a
// connection that is gone. Closing a nil Database does nothing.
func (d *Database) Close() {
	if d == nil {
		return
	}
	if !d.mu.TryLock() {
		d.socket.cut()
		d.mu.Lock()
	}
	defer d.mu.Unlock()
	if d.conn != nil {
		defer time.AfterFunc(closeWait, d.socket.cut).Stop()
		_ = d.conn.Close()
		d.conn = nil
	}
}

// socket dials the connection's socket for the driver and keeps the last it
// dialled. The dial has no timer of its own, where the driver's has 60
// seconds: it ends with the context, which holds the limit of the connect.
type socket struct {
	mu   sync.Mutex
	conn net.Conn
	// gone says it was cut: a socket dialled after that is closed at once.
	gone bool
}

func (s *socket) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gone {
		_ = conn.Close()
		return nil, net.ErrClosed
	}
	s.conn = conn
	return conn, nil
}

// cut closes the socket, which ends whatever the driver waits for on it.
func (s *socket) cut() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone = true
	if s.conn != nil {
		_ = s.conn.Close()
	}
}

// cutWhenSilent closes the socket under a statement whose context is done,
// once the server has had cancelWait to answer the break the driver sends
// it: the driver waits for that answer for ever. It is on until the function
// it returns is called, when the statement has ended.
func (d *Database) cutWhenSilent(ctx context.Context) (ended func()) {
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		select {
		case <-done:
		case <-time.After(cancelWait):
			d.socket.cut()
		}
	})
	return func() {
		stop()
		close(done)
	}
}

// errClosed is the error of a statement on a connection that is closed.
var errClosed = errors.New("the connection to the Oracle server is closed")

// Query runs a query in Oracle's own SQL and returns all its rows, each
// value as the driver gives it. It is for the few rows of a catalog read:
// an extract's rows never pass through it.
func (d *Database) Query(ctx context.Context, sql string) ([][]any, error) {
	duck.Trace(ctx, sql)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return nil, &Error{Text: errClosed.Error(), Cause: errClosed}
	}
	defer d.cutWhenSilent(ctx)()
	rows, err := d.conn.QueryContext(ctx, sql, nil)
	if err != nil {
		return nil, d.failed(ctx, err, reading)
	}
	defer rows.Close()
	out := [][]any{}
	width := len(rows.Columns())
	for {
		vals := make([]driver.Value, width)
		err := rows.Next(vals)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, d.failed(ctx, err, reading)
		}
		row := make([]any, width)
		for i, v := range vals {
			row[i] = v
		}
		out = append(out, row)
	}
}
