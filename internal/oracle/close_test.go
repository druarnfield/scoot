package oracle_test

import (
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Closing says goodbye to the server and the driver waits for its answer,
// for ever if there is none. A connection no statement is on closes all the
// same when the server has gone silent: that is how a cancelled read leaves
// it, when the cancel was seen among rows that had already arrived.
func TestAConnectionToAServerGoneSilentCloses(t *testing.T) {
	t.Parallel()
	closes := func(t *testing.T, to oracle.Config) {
		t.Parallel()
		through := newRelay(t, to)
		d, err := connect(t, func(c *oracle.Config) {
			*c = to
			c.Port = through.port()
		})
		if err != nil {
			t.Fatal(err)
		}
		through.holding.Store(true)
		closed := make(chan struct{})
		go func() {
			d.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			through.close() // the clean-up closes the connection too
			t.Fatal("Close had not returned after 5 seconds of the server's silence")
		}
	}
	t.Run("over TCP", func(t *testing.T) {
		testdb.NewOracle(t) // skips without the Oracle test database
		cfg, _ := testdb.Oracle()
		closes(t, cfg)
	})
	t.Run("over TCPS", func(t *testing.T) {
		cfg := testdb.OracleTCPS(t)
		cfg.Wallet = testdb.TCPSFixture("client")
		closes(t, cfg)
	})
}
