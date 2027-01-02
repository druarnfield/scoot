package main

import (
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// relay stands between a reader and the server and holds what it forwards to
// a rate, each way, as a link of that bandwidth does. It adds no latency and
// loses nothing. Neither build knows of it: it is a port of its own.
type relay struct {
	listener net.Listener
	server   string // host:port
	up, down *bucket
	carried  atomic.Int64 // to the reader, in bytes
	open     sync.WaitGroup
}

// startRelay listens on a free port of this machine and forwards each
// connection to the server.
func startRelay(server string, mbit float64) (*relay, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	rate := mbit * 1e6 / 8
	r := &relay{listener: l, server: server, up: &bucket{rate: rate}, down: &bucket{rate: rate}}
	r.open.Add(1)
	go func() {
		defer r.open.Done()
		for {
			reader, err := l.Accept()
			if err != nil {
				return // stop closed the listener
			}
			r.open.Add(1)
			go func() {
				defer r.open.Done()
				r.forward(reader)
			}()
		}
	}()
	return r, nil
}

func (r *relay) port() string { return strconv.Itoa(r.listener.Addr().(*net.TCPAddr).Port) }

// stop ends the relay once its connections have closed, and gives the bytes
// it carried to the reader. Call it when the reader has ended.
func (r *relay) stop() int64 {
	_ = r.listener.Close()
	r.open.Wait()
	return r.carried.Load()
}

// forward carries one connection both ways until both sides have closed.
func (r *relay) forward(reader net.Conn) {
	defer reader.Close()
	server, err := net.Dial("tcp", r.server)
	if err != nil {
		return // the reader finds its connection closed, and says so
	}
	defer server.Close()
	var up sync.WaitGroup
	up.Go(func() { carry(server, reader, r.up, nil) })
	carry(reader, server, r.down, &r.carried)
	up.Wait()
}

// carry forwards what one side sends until it ends or the other side is gone,
// no more at a time than the rate carries in some milliseconds.
func carry(to, from net.Conn, held *bucket, count *atomic.Int64) {
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		held.take(n)
		if n > 0 {
			if _, err := to.Write(buf[:n]); err != nil {
				break
			}
			if count != nil {
				count.Add(int64(n))
			}
		}
		if err != nil {
			break
		}
	}
	// What the other way still carries is let finish. A side that is gone
	// ends it too.
	if tcp, ok := to.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
	if tcp, ok := from.(*net.TCPConn); ok {
		_ = tcp.CloseRead()
	}
}

// bucket holds what passes to a rate in bytes a second: who takes the count
// past what the rate allows so far sleeps until it is allowed.
type bucket struct {
	rate  float64
	mu    sync.Mutex
	clear time.Time // when what was taken has passed at the rate
}

// credit is how much of an idle stretch may be made up for afterwards.
const credit = 100 * time.Millisecond

func (b *bucket) take(n int) {
	if n <= 0 {
		return
	}
	b.mu.Lock()
	if earliest := time.Now().Add(-credit); b.clear.Before(earliest) {
		b.clear = earliest
	}
	b.clear = b.clear.Add(time.Duration(float64(n) / b.rate * float64(time.Second)))
	wait := time.Until(b.clear)
	b.mu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}
