package s3source_test

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
	"github.com/druarnfield/scoot/internal/testdb"
)

// relayed is a relay in front of the store, and the source that reaches the
// store through it. The store checks a request's signature, which holds the
// host scoot asked for, and takes the relay's.
func relayed(t *testing.T, store s3test.Store, root string) (*testdb.Relay, s3source.Config) {
	r := testdb.NewRelay(t, net.JoinHostPort(store.Host, fmt.Sprint(store.Port)))
	cfg := store.Config(root)
	scheme := "http"
	if store.CA != "" {
		scheme = "https"
	}
	cfg.Endpoint = fmt.Sprintf("%s://%s", scheme, r.Address())
	return r, cfg
}

// changeByte has the relay pass on as another the byte that is so many bytes
// on from what the store has sent so far.
func changeByte(r *testdb.Relay, on int64) {
	var sent int64
	r.Rewrite(func(piece []byte) []byte {
		if at := on - sent - 1; at >= 0 && at < int64(len(piece)) {
			piece[at] ^= 0x01
		}
		sent += int64(len(piece))
		return piece
	})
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
