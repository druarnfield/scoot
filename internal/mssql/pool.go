package mssql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net"
	"sync"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

// openPool gives the connections of one instance, through go-mssqldb, and
// the socket of each. Nothing is dialled yet.
func openPool(c msdsn.Config) (*sql.DB, *sockets) {
	inner := mssqldb.NewConnectorConfig(c)
	kept := &sockets{byConn: map[*mssqldb.Conn]*socket{}}
	inner.Dialer = dialer{kept: kept, net: &net.Dialer{KeepAlive: c.KeepAlive}}
	return sql.OpenDB(&opener{inner: inner, kept: kept}), kept
}

// connect makes one connection that is in no pool, with the pool's own
// protection while it is made: a cancel closes its socket, and the login has
// loginWait to be answered. A source's session is read on it. The socket is
// the one under it.
func connect(ctx context.Context, c msdsn.Config) (*mssqldb.Conn, *socket, error) {
	inner := mssqldb.NewConnectorConfig(c)
	kept := &sockets{byConn: map[*mssqldb.Conn]*socket{}}
	inner.Dialer = dialer{kept: kept, net: &net.Dialer{KeepAlive: c.KeepAlive}}
	made, err := (&opener{inner: inner, kept: kept}).Connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	conn := made.(*mssqldb.Conn)
	return conn, kept.of(conn), nil
}

// sockets keeps the socket of each open connection of a pool (ADR 0014). A
// Rollback or a Commit the server does not answer, and a statement whose
// cancel the server does not confirm, is ended by closing the socket under
// it: closing the connection would wait as they do.
type sockets struct {
	mu     sync.Mutex
	byConn map[*mssqldb.Conn]*socket
}

// socket is a connection's socket. It forgets itself when the driver closes
// it.
type socket struct {
	net.Conn
	kept *sockets
	// conn is the connection it carries, once that is made.
	conn *mssqldb.Conn
}

func (s *socket) Close() error {
	s.kept.mu.Lock()
	if s.conn != nil {
		delete(s.kept.byConn, s.conn)
	}
	s.kept.mu.Unlock()
	return s.Conn.Close()
}

// under gives the socket under a pinned connection that nothing is running
// on. It is nil when the socket is already closed.
func (k *sockets) under(conn *sql.Conn) *socket {
	var s *socket
	_ = conn.Raw(func(raw any) error {
		if c, ok := raw.(*mssqldb.Conn); ok {
			k.mu.Lock()
			s = k.byConn[c]
			k.mu.Unlock()
		}
		return nil
	})
	return s
}

// of gives the socket under one of the driver's connections. It is nil when
// the socket is already closed.
func (k *sockets) of(c *mssqldb.Conn) *socket {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.byConn[c]
}

// cut closes the socket, at which whatever waits on the server through it
// returns with an error.
func (s *socket) cut() {
	if s != nil {
		_ = s.Conn.Close()
	}
}

// cutUnconfirmed closes the socket under a statement whose context is done,
// once the server has had wait to confirm the cancel, at which the driver
// returns: by itself the driver waits 5 seconds for the confirmation, and
// then 5 more. It is on until the function it returns is called, when the
// statement has ended, and that says whether the socket was closed: the
// connection is then of no more use, whatever the statement returned.
func cutUnconfirmed(ctx context.Context, socket *socket, wait time.Duration) (ended func() (cut bool)) {
	done, finished := make(chan struct{}), make(chan struct{})
	var cut bool
	stop := context.AfterFunc(ctx, func() {
		defer close(finished)
		grace := time.NewTimer(wait)
		defer grace.Stop()
		select {
		case <-done:
		case <-grace.C:
			socket.cut()
			cut = true
		}
	})
	return func() bool {
		close(done)
		if stop() {
			// The context was never done.
			return false
		}
		<-finished
		return cut
	}
}

// loginWait bounds the time from a socket being dialled to the login being
// answered. The driver bounds the dial alone and reads the server's side of
// the login with no limit and no regard for the context, so a server that
// accepts a connection and says nothing would hold scoot for good. It is a
// deadline on the socket for the login only, and is lifted when the login is
// done: it is not the driver's connection timeout, which would bound every
// later read.
const loginWait = 30 * time.Second

// dialed is where a connection being made finds the socket dialled for it.
type dialed struct {
	mu     sync.Mutex
	socket *socket
	// given says the connection is no longer wanted: its context is done.
	given bool
}

// giveUp closes the socket of a connection whose context is done before it
// is made, at which the driver's login returns.
func (d *dialed) giveUp() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.given = true
	d.socket.cut()
}

type dialedKey struct{}

// dialer dials as the driver's own dialer does and keeps the socket.
type dialer struct {
	kept *sockets
	net  *net.Dialer
}

func (d dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := d.net.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	s := &socket{Conn: conn, kept: d.kept}
	into, ok := ctx.Value(dialedKey{}).(*dialed)
	if !ok {
		return s, nil
	}
	into.mu.Lock()
	defer into.mu.Unlock()
	if into.given {
		_ = conn.Close()
		return nil, context.Canceled
	}
	// The driver dials one address after another until one answers, so the
	// last socket dialled is the connection's.
	into.socket = s
	_ = conn.SetDeadline(time.Now().Add(loginWait))
	return s, nil
}

// opener makes the pool's connections, each the driver's own, and files
// its socket under it.
type opener struct {
	inner *mssqldb.Connector
	kept  *sockets
}

func (c *opener) Connect(ctx context.Context) (driver.Conn, error) {
	into := &dialed{}
	stop := context.AfterFunc(ctx, into.giveUp)
	made, err := c.inner.Connect(context.WithValue(ctx, dialedKey{}, into))
	stop()
	if err != nil {
		return nil, err
	}
	into.mu.Lock()
	socket := into.socket
	into.mu.Unlock()
	if conn, ok := made.(*mssqldb.Conn); ok && socket != nil {
		_ = socket.SetDeadline(time.Time{})
		c.kept.mu.Lock()
		socket.conn = conn
		c.kept.byConn[conn] = socket
		c.kept.mu.Unlock()
	}
	return made, nil
}

func (c *opener) Driver() driver.Driver { return c.inner.Driver() }
