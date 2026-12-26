package mssql_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The error of a lost connection is scoot's and does not give the driver's
// reason; the trace, which a run writes to its debug log, does. That is so
// for a statement, and for a keep-alive, which no caller waits for.
func TestALostConnectionsReasonGoesToTheTrace(t *testing.T) {
	t.Parallel()
	testdb.New(t)
	const reason = " was lost; the driver's reason: "
	for name, idle := range map[string]bool{"under a statement": false, "while a transaction is idle": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var (
				mu     sync.Mutex
				traced []string
			)
			told := func() string {
				mu.Lock()
				defer mu.Unlock()
				for _, line := range traced {
					if _, why, found := strings.Cut(line, reason); found {
						return why
					}
				}
				return ""
			}
			ctx := duck.WithTrace(context.Background(), func(line string) {
				mu.Lock()
				defer mu.Unlock()
				traced = append(traced, line)
			})
			through := newRelay(t, environment(t))
			srv, err := mssql.Connect(ctx, environment(t, func(c *mssql.Config) { c.Port = through.port() }))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(srv.Close)
			if idle {
				srv.KeepAliveEvery(50 * time.Millisecond)
			}
			tx, err := srv.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(tx.Rollback)
			through.close()
			for end := time.Now().Add(10 * time.Second); idle && told() == "" && time.Now().Before(end); {
				time.Sleep(10 * time.Millisecond)
			}
			_, err = tx.Exec(ctx, "SELECT 1")
			var e *mssql.Error
			if !errors.As(err, &e) || !strings.HasSuffix(e.Text, " was lost") {
				t.Fatalf("the error is %v, want that the connection was lost and no more", err)
			}
			if told() == "" {
				t.Errorf("the trace gives no reason: %q", traced)
			}
		})
	}
}
