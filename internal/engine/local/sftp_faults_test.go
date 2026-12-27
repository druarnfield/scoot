package local_test

// One fetch that goes wrong from end to end (issue #422; ADR 0020): the
// cases are held against a file source in the test's process, in
// internal/extract, and this one shows the sftp kind is wired to them. The
// server is reached through a relay that cuts one connection part way
// through a file.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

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
	relay := testdb.NewRelay(t, r.server.Address())
	relay.CutAfter(256 << 10)
	r.vars["DROP_HOST"], r.vars["DROP_PORT"] = "127.0.0.1", fmt.Sprint(relay.Port())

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
	accepted, cuts := relay.Counts()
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
