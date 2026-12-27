package local_test

// One fetch that goes wrong from end to end (issue #422; ADR 0020): the
// cases are held against a file source in the test's process, in
// internal/extract, and this one shows the sftp kind is wired to them. The
// server is reached through a relay that cuts one connection part way
// through a file.

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

// cutRelay passes bytes between scoot and a server, and closes the first
// connection on which the server has sent more than so many bytes.
type cutRelay struct {
	listener net.Listener
	mu       sync.Mutex
	after    int64
	cuts     int
	accepted int
	conns    []net.Conn
}

func newCutRelay(t *testing.T, to string, after int64) *cutRelay {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &cutRelay{listener: listener, after: after}
	t.Cleanup(func() {
		listener.Close()
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, c := range r.conns {
			c.Close()
		}
	})
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", to)
			if err != nil {
				from.Close()
				continue
			}
			r.mu.Lock()
			r.accepted++
			r.conns = append(r.conns, from, server)
			r.mu.Unlock()
			go func() {
				buf := make([]byte, 32<<10)
				for {
					n, err := from.Read(buf)
					if err != nil {
						server.Close()
						return
					}
					if _, err := server.Write(buf[:n]); err != nil {
						return
					}
				}
			}()
			go func() {
				buf := make([]byte, 32<<10)
				var sent int64
				for {
					n, err := server.Read(buf)
					if err != nil {
						from.Close()
						return
					}
					sent += int64(n)
					r.mu.Lock()
					cut := r.cuts == 0 && sent > r.after
					if cut {
						r.cuts++
					}
					r.mu.Unlock()
					if cut {
						from.Close()
						server.Close()
						return
					}
					if _, err := from.Write(buf[:n]); err != nil {
						return
					}
				}
			}()
		}
	}()
	return r
}

func (r *cutRelay) counts() (accepted, cuts int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.accepted, r.cuts
}

func TestARunFetchesAFileAgainOnANewConnectionWhenItsConnectionToTheSFTPServerIsCut(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	var large strings.Builder
	large.WriteString(ordersHeader)
	const orders = 20000
	for i := 1; i <= orders; i++ {
		fmt.Fprintf(&large, "B-%06d,5,10.00,yes,2026-11-02,\n", i)
	}
	r.put(t, "in/orders-1.csv", large.String(), monday)
	r.put(t, "in/orders-2.csv", tuesdayOrders, tuesday)
	// No login and no listing is 256 KiB: the cut comes under the large
	// file's fetch.
	relay := newCutRelay(t, r.server.Address(), 256<<10)
	r.vars["DROP_HOST"], r.vars["DROP_PORT"] = "127.0.0.1", fmt.Sprint(relay.listener.Addr().(*net.TCPAddr).Port)

	result, evs, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := loaded(t, result)
	if *p.RowsExtracted != orders+1 {
		t.Errorf("the run extracted %d rows, want %d", *p.RowsExtracted, orders+1)
	}
	held := mssql.String(one(t, r.f, `SELECT CONCAT(COUNT(*), N' rows of ', COUNT(DISTINCT order_no), N' orders') FROM `+r.f.Table("orders")))
	if want := fmt.Sprintf("%d rows of %d orders", orders+1, orders+1); held != want {
		t.Errorf("the target holds %s, want %s: each row of each file once", held, want)
	}
	accepted, cuts := relay.counts()
	if cuts != 1 || accepted < 2 {
		t.Fatalf("the relay cut %d connections of %d, want one cut and a new connection after it", cuts, accepted)
	}
	retried := eventsOf(evs, engine.EventAttemptRetried)
	if len(retried) != 1 {
		t.Fatalf("%d attempt_retried events, want 1: %v", len(retried), evs.kinds())
	}
	ev := retried[0]
	if want := "attempt 1 of 3 at the data file in/orders-1.csv failed and is tried again on a new connection: the data file in/orders-1.csv could not be fetched: the connection to 127.0.0.1 was lost"; ev.Message != want || ev.Level != engine.LevelWarn {
		t.Errorf("the event is %s at %s\nwant a warning: %s", ev.Message, ev.Level, want)
	}
	sameLines(t, "the list of loaded files is", r.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", large.String(), orders, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the run these fetched copies are left: %v", left)
	}
}
