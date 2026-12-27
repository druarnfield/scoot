package ftpsource_test

// A server that goes silent, and a connection that is lost (issue #424, after
// flake2 and #422): every wait on the server has a limit, a cancel ends one
// at once, a close never waits for long, and what a new connection may cure
// is marked as a lost one. Each socket goes through a relay, the data
// connections' too, under each value of encrypt.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

// relay stands between scoot and the server on every socket scoot opens. It
// passes bytes on until it is held: from then on it reads what either sends
// and passes nothing on.
type relay struct {
	mu   sync.Mutex
	held bool
	// after is how many bytes from the server are passed on before the relay
	// holds by itself; zero never does.
	after     int64
	listeners []net.Listener
	conns     []net.Conn
}

// newRelay has every socket of the test's driver go through a relay.
func newRelay(t *testing.T) *relay {
	r := &relay{}
	t.Cleanup(r.close)
	ftpsource.Redirect(t, func(address string) string {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Error(err)
			return address
		}
		r.mu.Lock()
		r.listeners = append(r.listeners, listener)
		r.mu.Unlock()
		go r.serve(listener, address)
		return listener.Addr().String()
	})
	return r
}

func (r *relay) serve(listener net.Listener, to string) {
	from, err := listener.Accept()
	if err != nil {
		return
	}
	server, err := net.Dial("tcp", to)
	if err != nil {
		from.Close()
		return
	}
	r.mu.Lock()
	r.conns = append(r.conns, from, server)
	r.mu.Unlock()
	go r.pass(server, from, false)
	r.pass(from, server, true)
}

// pass ends a connection's other side when one side ends, unless it is held.
func (r *relay) pass(to, from net.Conn, fromServer bool) {
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		r.mu.Lock()
		if fromServer && r.after > 0 && n > 0 {
			if r.after -= int64(n); r.after <= 0 {
				r.held = true
			}
		}
		held := r.held
		r.mu.Unlock()
		if held && err == nil {
			continue
		}
		if held {
			return
		}
		if n > 0 {
			if _, err := to.Write(buf[:n]); err != nil {
				return
			}
		}
		if err != nil {
			to.Close()
			return
		}
	}
}

func (r *relay) hold() {
	r.mu.Lock()
	r.held = true
	r.mu.Unlock()
}

// holdAfter holds once so many more bytes have come from the server.
func (r *relay) holdAfter(bytes int64) {
	r.mu.Lock()
	r.after = bytes
	r.mu.Unlock()
}

// close cuts every connection.
func (r *relay) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.listeners {
		l.Close()
	}
	for _, c := range r.conns {
		c.Close()
	}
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

func TestAServerSilentAtTheLoginIsGivenUpOn(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		// Before the first byte, and once the server has greeted, which over
		// implicit TLS is in the handshake.
		for name, after := range map[string]int64{"from the first byte": 0, "after its greeting": 40} {
			start := func(t *testing.T) ftpsource.Config {
				r := newRelay(t)
				if r.holdAfter(after); after == 0 {
					r.hold()
				}
				return server.Config(".")
			}
			t.Run(name+", until the cancel", func(t *testing.T) {
				cfg := start(t)
				ctx, cancel := context.WithCancel(context.Background())
				time.AfterFunc(200*time.Millisecond, cancel)
				err := within(t, 3*time.Second, "Connect", func() error {
					_, err := ftpsource.Connect(ctx, cfg)
					return err
				})
				if !errors.Is(err, context.Canceled) {
					t.Errorf("got %v, want the cancel", err)
				}
			})
			t.Run(name+", until the time to connect has passed", func(t *testing.T) {
				ftpsource.Limits(t, 400*time.Millisecond, time.Minute, 2*time.Second)
				cfg := start(t)
				err := within(t, 3*time.Second, "Connect", func() error {
					_, err := ftpsource.Connect(context.Background(), cfg)
					return err
				})
				var failed *ftpsource.Error
				if !errors.As(err, &failed) || failed.Refused || !strings.Contains(err.Error(), "did not answer within 400ms") {
					t.Errorf("got %v, want a failure that says the server did not answer in time", err)
				}
			})
		}
	})
}

// large is a file no buffer between the server and the relay holds whole.
var large = ftptest.File{Name: "large.bin", Content: bytes.Repeat([]byte("0123456789abcdef"), 1<<19)}

func TestAServerThatGoesSilentUnderAFetch(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		root := ftptest.Root(t, large)
		t.Run("a cancel ends the fetch at once, and the close after it", func(t *testing.T) {
			r := newRelay(t)
			driver := connect(t, server.Config(root))
			ctx, cancel := context.WithCancel(context.Background())
			r.holdAfter(200 << 10)
			time.AfterFunc(400*time.Millisecond, cancel)
			err := within(t, 3*time.Second, "Fetch", func() error { return driver.Fetch(ctx, "large.bin", io.Discard) })
			if !errors.Is(err, context.Canceled) || errors.Is(err, filesource.ErrLost) {
				t.Errorf("got %v, want the cancel alone", err)
			}
			_ = within(t, time.Second, "Close", driver.Close)
		})
		t.Run("with no cancel, the fetch fails as lost at the limit", func(t *testing.T) {
			ftpsource.Limits(t, 30*time.Second, 400*time.Millisecond, 2*time.Second)
			r := newRelay(t)
			driver := connect(t, server.Config(root))
			r.holdAfter(200 << 10)
			var got bytes.Buffer
			err := within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", &got) })
			if err == nil || !strings.Contains(err.Error(), "large.bin could not be fetched: 127.0.0.1 sent nothing for") || !errors.Is(err, filesource.ErrLost) || errors.Is(err, io.EOF) {
				t.Errorf("got %v, want a lost connection that says the server sent nothing", err)
			}
			if got.Len() >= len(large.Content) {
				t.Errorf("the fetch wrote all %d bytes through a relay that stopped", got.Len())
			}
		})
		t.Run("a close beside the fetch ends it", func(t *testing.T) {
			r := newRelay(t)
			driver := connect(t, server.Config(root))
			r.holdAfter(200 << 10)
			closed := make(chan time.Duration, 1)
			time.AfterFunc(300*time.Millisecond, func() {
				started := time.Now()
				driver.Close()
				closed <- time.Since(started)
			})
			err := within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", io.Discard) })
			if !errors.Is(err, filesource.ErrLost) {
				t.Errorf("got %v, want a lost connection", err)
			}
			if took := <-closed; took > time.Second {
				t.Errorf("the close took %s", took)
			}
		})
	})
}

func TestAListingOfASilentServerFailsAtTheLimit(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		root := ordersRoot(t)
		ftpsource.Limits(t, 30*time.Second, 300*time.Millisecond, 500*time.Millisecond)
		// Silent at once, and at some point of the listing: the reply to CWD,
		// the port, the data connection's handshake, its bytes.
		for _, after := range []int64{0, 60, 150, 400} {
			r := newRelay(t)
			driver := connect(t, server.Config(root))
			if r.holdAfter(after); after == 0 {
				r.hold()
			}
			err := within(t, 3*time.Second, "List", func() error {
				for {
					if _, err := driver.List(context.Background(), "", true); err != nil {
						return err
					}
				}
			})
			if !errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "sent nothing for") {
				t.Errorf("silent after %d bytes: got %v, want a lost connection that says the server sent nothing", after, err)
			}
		}
	})
}

// The case that needs no luck: the server goes silent with nothing asked of
// it, and then the connection is closed.
func TestClosingAConnectionToASilentServerDoesNotWait(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		ftpsource.Limits(t, 30*time.Second, time.Minute, 500*time.Millisecond)
		r := newRelay(t)
		driver := connect(t, server.Config(ordersRoot(t)))
		if err := driver.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		r.hold()
		_ = within(t, 1500*time.Millisecond, "Close", driver.Close)
		if _, err := driver.List(context.Background(), "", false); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a listing on a closed driver gave %v, want a lost connection", err)
		}
		if err := driver.Fetch(context.Background(), "orders.csv", io.Discard); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a fetch on a closed driver gave %v, want a lost connection", err)
		}
	})
}

func TestAConnectionCutUnderAFetchIsLostAndAMissingFileIsNot(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		root := ftptest.Root(t, large)
		r := newRelay(t)
		driver := connect(t, server.Config(root))
		err := driver.Fetch(context.Background(), "gone.bin", io.Discard)
		if err == nil || errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "gone.bin could not be opened") {
			t.Errorf("a file that is not there gave %v, want a failure of the file", err)
		}
		r.holdAfter(200 << 10)
		time.AfterFunc(300*time.Millisecond, r.close)
		err = within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", io.Discard) })
		if !errors.Is(err, filesource.ErrLost) || errors.Is(err, io.EOF) {
			t.Errorf("got %v, want a lost connection with no end of a stream in it", err)
		}
		if _, err := driver.List(context.Background(), "", false); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a listing on the cut connection gave %v, want a lost connection", err)
		}
	})
}

// Over plain FTP a data connection that is cut ends as a whole one does: only
// the server's word on the control connection says which it was.
func TestAFetchIsWholeOnlyWhenTheServerSaysSo(t *testing.T) {
	file := ftptest.File{Name: "orders.csv", Content: []byte("order_no\nA-0001\nA-0002\n")}
	for name, c := range map[string]struct {
		reply       string
		whole, lost bool
		says        string
	}{
		"it says 226":                 {"226 Transfer complete.", true, false, ""},
		"it says 250, as it may":      {"250 Transfer complete.", true, false, ""},
		"it says it was cut":          {"426 Failure writing network stream.", false, true, "426 Failure writing"},
		"it could not read its disk":  {"451 Failure reading local file.", false, false, "451 Failure reading"},
		"it hangs up":                 {"", false, true, "the connection to 127.0.0.1 was lost"},
		"it closes the session first": {"421 Timeout.", false, true, "421 Timeout."},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &ftptest.Fake{Cut: func(string) (int, string, bool) { return 9, c.reply, true }}
			err := connect(t, fake.Serve(t, file).Config(".")).Fetch(context.Background(), "orders.csv", io.Discard)
			switch {
			case c.whole && err != nil:
				t.Errorf("got %v, want no error", err)
			case !c.whole && (err == nil || errors.Is(err, filesource.ErrLost) != c.lost || errors.Is(err, io.EOF) || !strings.Contains(err.Error(), c.says)):
				t.Errorf("got %v, want an error that says %q and is a lost connection: %v", err, c.says, c.lost)
			}
		})
	}
}

// A firewall that lets the login through and no data connection is the usual
// fault of passive mode.
func TestADataPortThatCannotBeReachedIsNamed(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(closed.Addr().String())
	closed.Close()
	fake := &ftptest.Fake{Answer: func(command, _ string) (string, bool) {
		return "229 Entering Extended Passive Mode (|||" + port + "|)", command == "EPSV"
	}}
	_, err = connect(t, fake.Serve(t).Config(".")).List(context.Background(), "", false)
	if !errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "the port "+port+" that 127.0.0.1 opened for the data could not be reached") || !strings.Contains(err.Error(), "passive ports") {
		t.Errorf("got %v, want a lost connection that names the port and the passive ports", err)
	}
}
