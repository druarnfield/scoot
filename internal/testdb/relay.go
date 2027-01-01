package testdb

import (
	"net"
	"sync"
	"testing"
	"time"
)

// Relay stands between scoot and a server and passes every byte on, until it
// is told to do otherwise: a server in a container cannot be made to go
// silent, to stop at an exact byte or to lose one connection. It is the one
// relay of the tests, whatever the server.
//
// What it is told holds for every connection through it, those made later
// included.
type Relay struct {
	t       testing.TB
	address string

	mu        sync.Mutex
	closed    bool
	listeners []net.Listener
	links     []*link
	accepted  int

	isHeld bool
	held   chan struct{}
	// passed is how many bytes the servers have sent, and holdAt the count
	// at which the relay holds by itself; negative never does.
	passed, holdAt int64
	// sent is how many bytes scoot has sent.
	sent int64
	// cutAfter is how many bytes one connection's server may send before
	// that connection is cut; negative cuts none.
	cutAfter int64
	cuts     int
	lag      time.Duration

	rewriting sync.Mutex
	rewrite   func([]byte) []byte
}

// link is one connection of scoot's and the relay's own to the server.
type link struct {
	scoot, server net.Conn
	// gone says scoot's end was seen to close, or the relay closed it.
	gone bool
}

// NewRelay is a relay in front of the server at an address, host and port.
// It is closed when the test ends.
func NewRelay(t testing.TB, to string) *Relay {
	t.Helper()
	r := &Relay{t: t, held: make(chan struct{}), holdAt: -1, cutAfter: -1}
	t.Cleanup(r.Close)
	r.address = r.Front(to)
	return r
}

// Address is where the relay listens, and Port its port on 127.0.0.1.
func (r *Relay) Address() string { return r.address }

func (r *Relay) Port() int { return portOf(r.t, r.address) }

func portOf(t testing.TB, address string) int {
	at, err := net.ResolveTCPAddr("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	return at.Port
}

// Front has the relay stand in front of one more address too, and gives where
// it listens for that one: an FTP server has a port for each transfer.
func (r *Relay) Front(address string) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		r.t.Errorf("the relay in front of %s: %v", address, err)
		return address
	}
	r.mu.Lock()
	r.listeners = append(r.listeners, listener)
	closed := r.closed
	r.mu.Unlock()
	if closed {
		listener.Close()
	}
	go func() {
		for {
			scoot, err := listener.Accept()
			if err != nil {
				return
			}
			go r.carry(scoot, address)
		}
	}()
	return listener.Addr().String()
}

func (r *Relay) carry(scoot net.Conn, address string) {
	l := &link{scoot: scoot}
	r.mu.Lock()
	r.links = append(r.links, l)
	r.accepted++
	r.mu.Unlock()
	server, err := net.Dial("tcp", address)
	r.mu.Lock()
	if err != nil || r.closed {
		l.gone = true
		r.mu.Unlock()
		scoot.Close()
		if err == nil {
			server.Close()
		}
		return
	}
	l.server = server
	r.mu.Unlock()
	go r.fromScoot(l)
	r.fromServer(l)
}

// fromScoot passes on what scoot sends. Held, it goes on reading, which is
// how it sees scoot close the connection.
func (r *Relay) fromScoot(l *link) {
	buf := make([]byte, 32<<10)
	for {
		n, err := l.scoot.Read(buf)
		r.mu.Lock()
		held, lag := r.isHeld, r.lag
		r.sent += int64(n)
		l.gone = l.gone || err != nil
		r.mu.Unlock()
		if !held && n > 0 {
			time.Sleep(lag)
			// A server that is gone is fromServer's to tell scoot of.
			_, _ = l.server.Write(buf[:n])
		}
		if err != nil {
			if !held {
				l.server.Close()
			}
			return
		}
	}
}

// fromServer passes on what the server sends. Held, it tells scoot nothing,
// not even that the server is gone.
func (r *Relay) fromServer(l *link) {
	buf := make([]byte, 32<<10)
	var sent int64
	for {
		n, err := l.server.Read(buf)
		out := r.rewritten(buf[:n])
		sent += int64(len(out))
		r.mu.Lock()
		held, lag := r.isHeld, r.lag
		if room := r.holdAt - r.passed; !held && r.holdAt >= 0 && int64(len(out)) >= room {
			out = out[:room]
			r.hold()
		}
		if !held {
			r.passed += int64(len(out))
		}
		cut := !held && r.cutAfter >= 0 && r.cuts == 0 && sent > r.cutAfter
		if cut {
			r.cuts++
		}
		r.mu.Unlock()
		if cut {
			r.end(l)
			return
		}
		if !held && len(out) > 0 {
			time.Sleep(lag)
			if _, failed := l.scoot.Write(out); failed != nil {
				l.server.Close()
				return
			}
		}
		if err != nil {
			r.mu.Lock()
			held = r.isHeld
			r.mu.Unlock()
			if !held {
				r.end(l)
			}
			return
		}
	}
}

func (r *Relay) rewritten(sent []byte) []byte {
	r.rewriting.Lock()
	defer r.rewriting.Unlock()
	if r.rewrite == nil || len(sent) == 0 {
		return sent
	}
	return r.rewrite(sent)
}

// end closes both ends of a connection.
func (r *Relay) end(l *link) {
	r.mu.Lock()
	l.gone = true
	server := l.server
	r.mu.Unlock()
	l.scoot.Close()
	if server != nil {
		server.Close()
	}
}

// Hold makes the server silent: from now on what either end sends goes no
// further and neither end is told, as when something between them stops
// carrying the connection.
func (r *Relay) Hold() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hold()
}

func (r *Relay) hold() {
	if !r.isHeld {
		r.isHeld = true
		close(r.held)
	}
}

// HoldAfter passes on so many more bytes from the server, to the byte, and
// then holds.
func (r *Relay) HoldAfter(bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.holdAt = r.passed + bytes; bytes == 0 {
		r.hold()
	}
}

// Held is closed once the relay holds.
func (r *Relay) Held() <-chan struct{} { return r.held }

// Passed is how many bytes from the server were passed on.
func (r *Relay) Passed() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.passed
}

// Sent is how many bytes scoot has sent the servers, those a held relay passed
// no further among them.
func (r *Relay) Sent() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sent
}

// CutAfter closes the first connection on which the server sends more than
// so many bytes, and no connection after it.
func (r *Relay) CutAfter(bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cutAfter = bytes
}

// Counts are how many connections scoot made through the relay, and how many
// of them CutAfter cut.
func (r *Relay) Counts() (accepted, cuts int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.accepted, r.cuts
}

// Lag has each piece be passed on that long after it came, either way, as a
// busy machine or network might.
func (r *Relay) Lag(by time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lag = by
}

// Rewrite has the relay pass on what the function gives for each piece the
// server sends. It is called for one piece at a time, and may call Front.
func (r *Relay) Rewrite(as func(sent []byte) []byte) {
	r.rewriting.Lock()
	defer r.rewriting.Unlock()
	r.rewrite = as
}

// LeftOpen is how many of scoot's connections scoot has not closed, once
// there is none or the time has passed. It is what a held relay is asked.
func (r *Relay) LeftOpen(within time.Duration) int {
	for deadline := time.Now().Add(within); ; time.Sleep(5 * time.Millisecond) {
		r.mu.Lock()
		left := 0
		for _, l := range r.links {
			if !l.gone {
				left++
			}
		}
		r.mu.Unlock()
		if left == 0 || time.Now().After(deadline) {
			return left
		}
	}
}

// Close cuts every connection, and refuses any other.
func (r *Relay) Close() {
	r.mu.Lock()
	r.closed = true
	listeners, links := r.listeners, r.links
	r.mu.Unlock()
	for _, l := range listeners {
		l.Close()
	}
	for _, l := range links {
		r.end(l)
	}
}
