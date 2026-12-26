package oracle_test

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A query Oracle works on for seconds before its first row. A cancelled
// caller is not kept waiting for it: a cancel during execute, before the
// first row, returns promptly, and its error says it was cancelled.
func TestACancelledStatementOracleIsSilentOnReturnsWithoutIt(t *testing.T) {
	t.Parallel()
	d, err := connect(t, func(*oracle.Config) {})
	if err != nil {
		t.Fatal(err)
	}
	// About 9 seconds of counting on the test database, and no row until
	// the end. It must end on its own: a statement left running runs on.
	const silent = `SELECT COUNT(*) AS X FROM (SELECT 1 FROM DUAL CONNECT BY LEVEL <= 3000) a
CROSS JOIN (SELECT 1 FROM DUAL CONNECT BY LEVEL <= 3000) b
CROSS JOIN (SELECT 1 FROM DUAL CONNECT BY LEVEL <= 15) c`
	const bound = 3 * time.Second

	cancelled := func(t *testing.T, do func(ctx context.Context) error) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(500*time.Millisecond, cancel)
		started := time.Now()
		err := do(ctx)
		if took := time.Since(started); took > bound {
			t.Errorf("returned %s after starting, want within %s of the cancellation", took, bound)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want one that is context.Canceled", err)
		}
		var e *oracle.Error
		if !errors.As(err, &e) {
			t.Errorf("error is %T, want *oracle.Error", err)
		}
	}

	t.Run("a query", func(t *testing.T) {
		cancelled(t, func(ctx context.Context) error {
			_, err := d.Query(ctx, silent)
			return err
		})
	})
	t.Run("an extract", func(t *testing.T) {
		cancelled(t, func(ctx context.Context) error {
			_, err := d.StageQuery(ctx, "silent", silent, []source.Column{{Name: "X", Type: "DECIMAL(38,10)", Nullable: true}})
			return err
		})
	})
}

// relay stands between scoot and the Oracle test database and passes every
// byte on, until it is told to hold: then what either end sends goes no
// further, as when something between them stops carrying the connection.
type relay struct {
	listener net.Listener
	holding  atomic.Bool
	mu       sync.Mutex
	conns    []net.Conn
}

func newRelay(t *testing.T, to oracle.Config) *relay {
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
			server, err := net.Dial("tcp", net.JoinHostPort(to.Host, strconv.Itoa(to.Port)))
			if err != nil {
				from.Close()
				continue
			}
			r.mu.Lock()
			r.conns = append(r.conns, from, server)
			r.mu.Unlock()
			go r.pass(server, from)
			go r.pass(from, server)
		}
	}()
	return r
}

func (r *relay) pass(to, from net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		n, err := from.Read(buf)
		if r.holding.Load() {
			// Nothing is passed on and neither end is told.
			if err != nil {
				return
			}
			continue
		}
		if n > 0 {
			if _, err := to.Write(buf[:n]); err != nil {
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				_ = to.Close()
			}
			return
		}
	}
}

func (r *relay) port() int { return r.listener.Addr().(*net.TCPAddr).Port }

func (r *relay) close() {
	_ = r.listener.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		_ = c.Close()
	}
}

// The server goes silent in the middle of an extract's rows, and never
// answers the break a cancel sends. The cancelled read still returns within
// the bound, saying it was cancelled, and the connection can be closed.
func TestACancelledReadTheServerNeverAnswersReturnsAndTheConnectionCloses(t *testing.T) {
	t.Parallel()
	testdb.NewOracle(t) // skips without the Oracle test database
	cfg, _ := testdb.Oracle()
	through := newRelay(t, cfg)
	d, err := connect(t, func(c *oracle.Config) { c.Host, c.Port = "127.0.0.1", through.port() })
	if err != nil {
		t.Fatal(err)
	}
	const many = "SELECT LEVEL AS N FROM DUAL CONNECT BY LEVEL <= 50000000"
	var rows atomic.Int64
	ctx, cancel := context.WithCancel(duck.CountRows(context.Background(), &rows))
	defer cancel()
	var cancelledAt atomic.Pointer[time.Time]
	go func() {
		for rows.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		through.holding.Store(true)
		time.Sleep(200 * time.Millisecond)
		now := time.Now()
		cancelledAt.Store(&now)
		cancel()
	}()
	returned := make(chan error, 1)
	go func() {
		_, err := d.StageQuery(ctx, "silent", many, []source.Column{{Name: "N", Type: "DECIMAL(38,10)", Nullable: true}})
		returned <- err
	}()
	select {
	case err := <-returned:
		if at := cancelledAt.Load(); at == nil {
			t.Fatalf("the read returned before it was cancelled: %v", err)
		} else if took := time.Since(*at); took > 5*time.Second {
			t.Errorf("the read returned %s after it was cancelled, want within 5s", took)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want one that is context.Canceled", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the cancelled read had not returned 30 seconds after it started")
	}
	closed := make(chan struct{})
	go func() {
		d.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close had not returned 5 seconds after the read did")
	}
}

// The error of a lost connection is scoot's and does not give the driver's
// reason; the trace, which a run writes to its debug log, does.
func TestALostConnectionsReasonGoesToTheTrace(t *testing.T) {
	t.Parallel()
	testdb.NewOracle(t) // skips without the Oracle test database
	cfg, _ := testdb.Oracle()
	through := newRelay(t, cfg)
	d, err := connect(t, func(c *oracle.Config) { c.Host, c.Port = "127.0.0.1", through.port() })
	if err != nil {
		t.Fatal(err)
	}
	var traced []string
	ctx := duck.WithTrace(context.Background(), func(line string) { traced = append(traced, line) })
	through.close()
	_, err = d.Query(ctx, "SELECT 1 AS N FROM DUAL")
	var e *oracle.Error
	if !errors.As(err, &e) || !strings.HasSuffix(e.Text, " was lost") {
		t.Fatalf("the error is %v, want that the connection was lost and no more", err)
	}
	for _, line := range traced {
		if _, why, found := strings.Cut(line, " was lost; the driver's reason: "); found && why != "" {
			return
		}
	}
	t.Errorf("the trace gives no reason: %q", traced)
}
