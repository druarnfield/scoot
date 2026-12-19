package xmlatest

import (
	"context"
	"net"
	"sync"
)

// Sockets dials the sockets of connections under test and watches what they
// receive. Its Dial is for the XMLA client's dial hook and works against a
// real server as against the fake. The zero value only watches.
type Sockets struct {
	// CutAfter, when set, is how many bytes one socket receives before it is
	// closed under its reader, as a connection the network dropped would be.
	// The first socket to receive so many is cut, and no other.
	CutAfter int64

	mu       sync.Mutex
	addrs    []string
	received int64
	cut      bool
}

// Dial opens a socket to addr.
func (s *Sockets) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	s.mu.Lock()
	s.addrs = append(s.addrs, addr)
	s.mu.Unlock()
	nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	return &socket{Conn: nc, of: s}, nil
}

// Addrs are the addresses dialled, in order.
func (s *Sockets) Addrs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.addrs...)
}

// Received is how many bytes every socket has received in all, as they are
// on the wire.
func (s *Sockets) Received() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.received
}

// Cut reports whether a socket was cut.
func (s *Sockets) Cut() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cut
}

type socket struct {
	net.Conn
	of       *Sockets
	received int64
}

func (c *socket) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.received += int64(n)
	s := c.of
	s.mu.Lock()
	s.received += int64(n)
	cut := s.CutAfter > 0 && !s.cut && c.received >= s.CutAfter
	s.cut = s.cut || cut
	s.mu.Unlock()
	if cut {
		// The next read finds the socket closed.
		_ = c.Close()
	}
	return n, err
}
