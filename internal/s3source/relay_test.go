package s3source_test

import (
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
)

// relay passes bytes between scoot and the store until it is held: from then
// on it reads what either sends and passes nothing on. A container cannot be
// told to say nothing, or to change one byte on the way.
type relay struct {
	listener net.Listener
	mu       sync.Mutex
	held     bool
	// after is how many bytes from the store are passed on before the relay
	// holds by itself; zero never does.
	after int64
	// change is which byte from the store, counted from 1, is passed on as
	// another; zero changes none.
	change int64
	passed int64
	conns  []net.Conn
}

func newRelay(t *testing.T, to string) *relay {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &relay{listener: listener}
	t.Cleanup(r.close)
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			store, err := net.Dial("tcp", to)
			if err != nil {
				from.Close()
				continue
			}
			r.mu.Lock()
			r.conns = append(r.conns, from, store)
			r.mu.Unlock()
			go r.pass(store, from, false)
			go r.pass(from, store, true)
		}
	}()
	return r
}

func (r *relay) pass(to, from net.Conn, fromStore bool) {
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		if err != nil {
			// The store ended the connection, or scoot did: so does the
			// relay, unless it is held, when it says nothing at all.
			r.mu.Lock()
			held := r.held
			r.mu.Unlock()
			if !held {
				to.Close()
			}
			return
		}
		r.mu.Lock()
		if fromStore {
			if r.change > r.passed && r.change <= r.passed+int64(n) {
				buf[r.change-r.passed-1] ^= 0x01
			}
			r.passed += int64(n)
			if r.after > 0 {
				if r.after -= int64(n); r.after <= 0 {
					r.held = true
				}
			}
		}
		held := r.held
		r.mu.Unlock()
		if held {
			continue
		}
		if _, err := to.Write(buf[:n]); err != nil {
			return
		}
	}
}

func (r *relay) hold() {
	r.mu.Lock()
	r.held = true
	r.mu.Unlock()
}

// holdAfter holds once so many more bytes have come from the store.
func (r *relay) holdAfter(bytes int64) {
	r.mu.Lock()
	r.after = bytes
	r.mu.Unlock()
}

// changeByte passes on as another the byte that is so many bytes on from
// what the store has sent so far.
func (r *relay) changeByte(on int64) {
	r.mu.Lock()
	r.change = r.passed + on
	r.mu.Unlock()
}

func (r *relay) close() {
	r.listener.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		c.Close()
	}
}

func (r *relay) port() int { return r.listener.Addr().(*net.TCPAddr).Port }

// relayed is a relay in front of the store, and the source that reaches the
// store through it. The store checks a request's signature, which holds the
// host scoot asked for, and takes the relay's.
func relayed(t *testing.T, store s3test.Store, root string) (*relay, s3source.Config) {
	r := newRelay(t, net.JoinHostPort(store.Host, fmt.Sprint(store.Port)))
	cfg := store.Config(root)
	scheme := "http"
	if store.CA != "" {
		scheme = "https"
	}
	cfg.Endpoint = fmt.Sprintf("%s://127.0.0.1:%d", scheme, r.port())
	return r, cfg
}

// within fails the test when the call takes longer than the limit, and gives
// what it returned.
func within(t *testing.T, limit time.Duration, what string, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	started := time.Now()
	go func() { done <- call() }()
	select {
	case err := <-done:
		t.Logf("%s returned after %s: %v", what, time.Since(started).Round(time.Millisecond), err)
		return err
	case <-time.After(limit):
		t.Fatalf("%s had not returned after %s", what, limit)
		return nil
	}
}
