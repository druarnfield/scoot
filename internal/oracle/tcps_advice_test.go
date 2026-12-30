package oracle

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"

	go_ora "github.com/sijms/go-ora/v3"
)

// mayBeTCPS is the advice of a connect without tcps that the server ended
// during the handshake.
const mayBeTCPS = "; the port may be the listener's TCPS port: if it is, set tcps: true"

// resetByServer is a read the server reset, as Go gives it on this system.
var resetByServer error = &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", brokenByPeer)}

// A TCPS port reached without tcps: true resets the connection or closes it
// (issue #496). The reason is kept and the advice added, and only while
// tcps is off, where it can help.
func TestAConnectTheServerEndsAdvisesTCPSOnlyWhereItIsOff(t *testing.T) {
	const (
		notConnected = "could not connect to the Oracle server at db.example:1521: "
		closed       = "the server closed the connection during the handshake"
	)
	reset := fmt.Sprintf("read: %v", brokenByPeer)
	for name, c := range map[string]struct {
		tcps   bool
		answer error
		want   string
	}{
		"reset, tcps off":         {false, resetByServer, notConnected + reset + mayBeTCPS},
		"closed, tcps off":        {false, io.EOF, notConnected + closed + mayBeTCPS},
		"reset, tcps on":          {true, resetByServer, notConnected + reset},
		"closed, tcps on":         {true, io.EOF, notConnected + closed + "; with tcps: true the port must be the listener's TCPS port"},
		"another fault, tcps off": {false, &net.OpError{Op: "read", Net: "tcp", Err: net.ErrClosed}, notConnected + net.ErrClosed.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := given(t, Config{TCPS: c.tcps}, c.answer)
			if err == nil || err.Error() != c.want {
				t.Errorf("the error is\n%v\nwant\n%s", err, c.want)
			}
			if LoginRefused(err) {
				t.Errorf("a refused login: %v", err)
			}
		})
	}
}

// Once the login is through, the port has shown that it speaks TCP: a
// connection that ends under the statements scoot sends next is not advised
// to try TCPS.
func TestAConnectionEndedAfterTheLoginIsNotAdvisedToTryTCPS(t *testing.T) {
	d := &Database{cfg: Config{Host: "db.example", Port: 1521}, conn: new(go_ora.Connection)}
	for _, answer := range []error{resetByServer, io.EOF} {
		if text := d.failed(context.Background(), answer, connecting).Error(); strings.Contains(text, "tcps") {
			t.Errorf("the error advises tcps: %s", text)
		}
	}
}

// The driver itself, at a server that resets the connection: the operating
// system's own error is known as a reset, on Windows too, where its number
// is another.
func TestTheDriverAtAServerThatResetsIsAdvisedToTryTCPS(t *testing.T) {
	server, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	go func() {
		for {
			conn, err := server.Accept()
			if err != nil {
				return
			}
			// Closed with no linger once the driver has sent its first
			// packet, a connection is reset.
			_, _ = conn.Read(make([]byte, 1))
			_ = conn.(*net.TCPConn).SetLinger(0)
			_ = conn.Close()
		}
	}()
	d, err := Connect(context.Background(), nil, Config{Host: "127.0.0.1", Port: server.Addr().(*net.TCPAddr).Port, ServiceName: "S", User: "u", Password: "p"})
	d.Close()
	if err == nil || !strings.HasSuffix(err.Error(), mayBeTCPS) || strings.Contains(err.Error(), "closed the connection") {
		t.Errorf("the error is %v, want a reset that ends %q", err, mayBeTCPS)
	}
}
