package oracle_test

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"

	"github.com/sijms/go-ora/v3/configurations"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/testdb"
)

// losing dials for the driver, and once lost is set gives each read of what
// it dialled that error: the connection the server ended.
type losing struct {
	configurations.DialerContext
	lost atomic.Pointer[error]
}

func (l *losing) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := l.DialerContext.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return &losingConn{Conn: conn, of: l}, nil
}

type losingConn struct {
	net.Conn
	of *losing
}

func (c *losingConn) Read(b []byte) (int, error) {
	if err := c.of.lost.Load(); err != nil {
		return 0, *err
	}
	return c.Conn.Read(b)
}

// A connection lost in the statement scoot sends straight after the login,
// ALTER SESSION, is worded by a connect that is through its login: the port
// has shown that it speaks TCP, so tcps is not advised (#496). It is the
// connect whole, since what the error is worded from goes with the
// connection when it is closed.
func TestAConnectionLostStraightAfterTheLoginIsNotAdvisedToTryTCPS(t *testing.T) {
	testdb.NewOracle(t) // skips without the Oracle test database
	cfg, _ := testdb.Oracle()
	notConnected := fmt.Sprintf("could not connect to the Oracle server at %s:%d: ", cfg.Host, cfg.Port)
	for name, c := range map[string]struct {
		lost error
		want string
	}{
		"reset":  {&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", oracle.ResetByPeer)}, fmt.Sprintf("read: %v", oracle.ResetByPeer)},
		"closed": {io.EOF, "the server closed the connection during the handshake"},
	} {
		t.Run(name, func(t *testing.T) {
			loggedIn := false
			thenLost := func(ctx context.Context, settings *configurations.ConnectionConfig) (driver.Conn, error) {
				through := &losing{DialerContext: settings.Dialer}
				settings.Dialer = through
				conn, err := oracle.Open(ctx, settings)
				loggedIn = err == nil
				through.lost.Store(&c.lost)
				return conn, err
			}
			d, err := oracle.ConnectBy(context.Background(), nil, cfg, thenLost)
			d.Close()
			if !loggedIn {
				t.Fatalf("the login did not go through: %v", err)
			}
			if err == nil || err.Error() != notConnected+c.want {
				t.Errorf("the error is\n%v\nwant\n%s", err, notConnected+c.want)
			}
		})
	}
}
