package oracle_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/source"
)

// A query Oracle works on for seconds before its first row. A cancelled
// caller is not kept waiting for it, whether the extension can stop it or
// not, and its error says it was cancelled. (Measured: oracle_scanner stops
// this query within milliseconds by itself, as a bare "INTERRUPT Error";
// duck.Await is the bound for a wait it cannot stop.)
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
