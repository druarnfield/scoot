package extract_test

// A connection to a file source that dies between two source queries, or
// under one (issue #451): the first listing of a source query is tried again
// on a new connection, and one that has died carries no other source query.
// The kind is nobody's, as in fetch_faults_test.go.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/fakesource"
)

// plansAnother gives up the source query that is open and opens the one of
// another pipeline on the same connection, as a plan does.
func (f *faulty) plansAnother(pattern string) (*extract.SourceQuery, error) {
	f.t.Helper()
	f.query.Close()
	if f.conn.Spent() {
		f.t.Fatal("the connection was spent by a source query that was given up")
	}
	return f.conn.Open(context.Background(), ordersOf(pattern), extract.Options{Once: true, Progress: extract.Progress{
		Retried: func(r extract.Retry) { f.retried = append(f.retried, r) },
	}})
}

func TestAConnectionThatDiedBetweenTwoSourceQueriesIsMadeAgainForTheListing(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(1), listedAt)
	server.Put("returns.csv", orders(1), listedAt)
	f := overFake(t, server, "orders.csv")
	server.Drop()

	query, err := f.plansAnother("returns.csv")
	if err != nil {
		t.Fatalf("the next source query was not opened on a new connection: %v", err)
	}
	if found := query.Files(); found.Matched != 1 {
		t.Errorf("the listing matched %d files, want returns.csv", found.Matched)
	}
	if got := server.Connections(); got != 2 {
		t.Errorf("the server was connected to %d times, want 2", got)
	}
	if len(f.retried) != 1 || f.retried[0].File != "" || f.retried[0].Attempt != 1 || f.retried[0].Of != 3 {
		t.Errorf("the attempts tried again are %+v, want the listing's first of 3", f.retried)
	}
}

func TestAFirstListingWhoseConnectionIsLostThreeTimesFails(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(1), listedAt)
	f := overFake(t, server, "orders.csv")
	server.Drop()
	server.Down(5)

	_, err := f.plansAnother("orders.csv")
	if err == nil || !strings.HasPrefix(err.Error(), "after 3 attempts: no new connection to the source could be made: ") {
		t.Errorf("got %v, want the failure after 3 attempts", err)
	}
	if got := server.Connections(); got != 3 {
		t.Errorf("the server was connected to %d times, want 3: the first connection and two more", got)
	}
	if !f.conn.Spent() {
		t.Error("the connection is not spent by a listing that failed")
	}
}

func TestALoginRefusedForTheFirstListingIsNotAskedAgain(t *testing.T) {
	server := fakesource.New()
	server.Put("in/orders-1.csv", orders(1), listedAt)
	f := overFake(t, server, "in/orders-*.csv")
	server.Drop()
	server.RefuseLogins()

	if _, err := f.plansAnother("in/orders-*.csv"); !errors.Is(err, extract.ErrLoginRefused) {
		t.Errorf("got %v, want the refused login", err)
	}
	if got := server.Connections(); got != 2 {
		t.Errorf("the server was connected to %d times, want 2: a refused login is asked once", got)
	}
}

// A connection lost under the source query that was open, whatever it was
// doing, is not the next one's to find out.
func TestAConnectionThatDiedUnderASourceQueryIsNotReused(t *testing.T) {
	for name, fault := range map[string]func(*fakesource.Server){
		"lost at every attempt": func(s *fakesource.Server) { s.Fail("orders.csv", cut, cut, cut) },
		"its new login refused": func(s *fakesource.Server) {
			s.Fail("orders.csv", fakesource.Fault{Then: fakesource.Cut, Do: s.RefuseLogins})
		},
		"no new one can be made": func(s *fakesource.Server) {
			s.Fail("orders.csv", fakesource.Fault{Then: fakesource.Cut, Do: func() { s.Down(2) }})
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := fakesource.New()
			server.Put("orders.csv", orders(1), listedAt)
			f := overFake(t, server, "orders.csv")
			fault(server)
			if _, err := f.query.HashFile(context.Background(), "orders.csv"); err == nil {
				t.Fatal("the file was hashed")
			}
			f.query.Close()
			if !f.conn.Spent() {
				t.Error("the connection that died is offered to the next source query")
			}
		})
	}
	t.Run("lost once and made again", func(t *testing.T) {
		server := fakesource.New()
		server.Put("orders.csv", orders(1), listedAt)
		f := overFake(t, server, "orders.csv")
		server.Fail("orders.csv", cut)
		if _, err := f.query.HashFile(context.Background(), "orders.csv"); err != nil {
			t.Fatal(err)
		}
		f.query.Close()
		if f.conn.Spent() {
			t.Error("the new connection, which is whole, is not offered to the next source query")
		}
	})
}

// cut is a fetch whose connection is lost before its first byte.
var cut = fakesource.Fault{Then: fakesource.Cut}

// The listing that asks what a backslash as / would match fails nothing, and
// a connection it loses is not offered to the next source query.
func TestAConnectionLostWhereAFailureSaysNothingIsNotReused(t *testing.T) {
	server := fakesource.New()
	driver := &losing{fails: []error{nil, filesource.Lost(errors.New("the connection to fake.example was lost"))}}
	conn, err := extract.OverDriver(context.Background(), duckDB(t), func(ctx context.Context) (filesource.Driver, error) {
		var err error
		driver.Driver, err = server.Connect(ctx)
		return driver, err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	query, err := conn.Open(context.Background(), ordersOf(`in\orders-*.csv`), extract.Options{Once: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(driver.asked) != 2 {
		t.Fatalf("%d listings were made, want the first and the one with slashes: %q", len(driver.asked), driver.asked)
	}
	query.Close()
	if !conn.Spent() {
		t.Error("the connection that died is offered to the next source query")
	}
}
