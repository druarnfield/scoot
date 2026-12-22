package ssas

// One chunk's statement cancelled while another's runs (ADR 0011, and the
// SSAS spec #123, section 9). The two inserts are driven directly, because
// a chunked extract cancels every chunk once one has failed: that one
// cancel leaves the other connections alone can only be seen from here.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestCancellingOneChunksContextLeavesTheOtherConnectionsAlone(t *testing.T) {
	const each = 20 * 2048 // twenty of the shared function's batches
	fields := []xmlatest.Field{{Name: "id", Type: "xsd:long"}}
	rowset := func(start, n int) string {
		rows := make([]string, n)
		for i := range rows {
			rows[i] = fmt.Sprintf("<id>%d</id>", start+i)
		}
		return xmlatest.Rowset(fields, rows...)
	}
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("first", rowset(0, 1))
	// The cancelled chunk has sent most of its rows, and then nothing.
	sent, _, _ := strings.Cut(rowset(each, each), fmt.Sprintf("<row><id>%d</id>", 2*each-10))
	srv.Stall("stalls", sent)
	srv.Reply("other", rowset(2*each, each))
	srv.Reply("again", rowset(3*each, 1))

	ctx := context.Background()
	open := func() *Connection {
		conn, err := Open(ctx, Config{Host: srv.Host(), Port: srv.Port(), User: xmlatest.Domain + `\` + xmlatest.User, Password: xmlatest.Password})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		return conn
	}
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	count := func() (n int64) {
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM extract").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	one, two, three := open(), open(), open()
	first, err := one.Query(ctx, "first", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	how := Staging{Names: []string{"id"}}
	table := &extractTable{columns: first.rows.Columns(), how: how}
	if _, err := first.stage(ctx, db, "extract", how, nil, true); err != nil {
		t.Fatal(err)
	}

	stalled, cancel := context.WithCancel(ctx)
	defer cancel()
	stalls, err := two.Query(stalled, "stalls", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	other, err := three.Query(ctx, "other", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	failed := make(chan error, 1)
	go func() {
		_, err := stalls.stage(stalled, db, "extract", how, table, false)
		failed <- err
	}()
	// The other chunk is read to its end while the stalled one is open,
	// and the stalled one is then cancelled.
	n, err := other.stage(ctx, db, "extract", how, table, false)
	if err != nil || n != each {
		t.Fatalf("the other chunk: %d rows, %v; want %d", n, err, each)
	}
	cancel()
	select {
	case err := <-failed:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the cancelled chunk: %v, want cancelled", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the cancelled chunk did not end")
	}

	// None of the cancelled chunk's rows are left, and every other row is.
	if got := count(); got != 1+each {
		t.Errorf("the extract table holds %d rows, want %d: the first chunk's and the other's", got, 1+each)
	}
	// The connections that were not cancelled read their next chunk; the
	// cancelled one is of no further use.
	for name, conn := range map[string]*Connection{"the first chunk's": one, "the other chunk's": three} {
		again, err := conn.Query(ctx, "again", time.Hour)
		if err != nil {
			t.Fatalf("%s connection: %v", name, err)
		}
		if _, err := again.stage(ctx, db, "extract", how, table, false); err != nil {
			t.Fatalf("%s connection: %v", name, err)
		}
	}
	if _, err := two.Query(ctx, "again", time.Hour); !errors.Is(err, xmla.ErrBroken) {
		t.Errorf("the cancelled chunk's connection: %v, want it broken", err)
	}
	if got := count(); got != 3+each {
		t.Errorf("the extract table holds %d rows, want %d", got, 3+each)
	}
}
