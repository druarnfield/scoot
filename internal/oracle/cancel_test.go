package oracle_test

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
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

// The error of a lost connection is scoot's and does not give the driver's
// reason; the trace, which a run writes to its debug log, does.
func TestALostConnectionsReasonGoesToTheTrace(t *testing.T) {
	t.Parallel()
	testdb.NewOracle(t) // skips without the Oracle test database
	cfg, _ := testdb.Oracle()
	through := testdb.NewRelay(t, net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	d, err := connect(t, func(c *oracle.Config) { c.Host, c.Port = "127.0.0.1", through.Port() })
	if err != nil {
		t.Fatal(err)
	}
	var traced []string
	ctx := duck.WithTrace(context.Background(), func(line string) { traced = append(traced, line) })
	through.Close()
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
