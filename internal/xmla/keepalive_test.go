//go:build unix

package xmla_test

import (
	"context"
	"net"
	"syscall"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// keepAlive reads SO_KEEPALIVE from a socket.
func keepAlive(t *testing.T, nc net.Conn) bool {
	t.Helper()
	raw, err := nc.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	on := 0
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		on, sockErr = syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_KEEPALIVE)
	}); err != nil {
		t.Fatal(err)
	}
	if sockErr != nil {
		t.Fatal(sockErr)
	}
	return on != 0
}

// A peer that vanishes sends no reset, and there is no idle timeout to
// notice it: keepalive is what does (spec #123, section 6). It is on for the
// client's own socket and for one a Dial hook made without it.
func TestTCPKeepaliveIsOn(t *testing.T) {
	dialers := map[string]*net.Dialer{
		"the client's own dial":               nil,
		"a Dial hook that left keepalive off": {KeepAlive: -1},
	}
	for name, dialer := range dialers {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			cfg := config(srv)
			var socket net.Conn
			d := dialer
			if d == nil {
				d = &net.Dialer{}
			}
			cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
				nc, err := d.DialContext(ctx, network, addr)
				socket = nc
				return nc, err
			}
			conn, err := xmla.Open(context.Background(), cfg)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer conn.Close()

			if !keepAlive(t, socket) {
				t.Error("SO_KEEPALIVE is off on the connection's socket")
			}
		})
	}
}
