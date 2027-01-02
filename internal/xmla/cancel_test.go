package xmla_test

// Cancel, the deadline and reuse (spec #123, sections 3 and 6), at the wire
// seam: Query, Rows and Close driven against the fake server.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// prompt is how long a stopped statement may take to return. The fake would
// hold it for ever.
const prompt = 5 * time.Second

// within fails the test unless f returns promptly.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(prompt):
		t.Fatalf("%s did not return within %v", what, prompt)
	}
}

// notAKind fails the test when err is one the client classified: cancel and
// the deadline are not error kinds.
func notAKind(t *testing.T, err error) {
	t.Helper()
	var classified *xmla.Error
	if errors.As(err, &classified) {
		t.Errorf("the error is a %v error; cancel and the deadline are not error kinds", classified.Kind)
	}
}

// wantBrokenAndAlone checks what every stopped statement leaves behind: a
// connection that says it is broken, that was not opened again, and that no
// XMLA Cancel, Timeout property or EndSession was sent on.
func wantBrokenAndAlone(t *testing.T, srv *xmlatest.Server, conn *xmla.Conn) {
	t.Helper()
	if _, err := conn.Query(context.Background(), "EVALUATE 't'"); !errors.Is(err, xmla.ErrBroken) {
		t.Errorf("the next Query gave %v, want ErrBroken", err)
	}
	within(t, "Close", func() {
		if err := conn.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	srv.AwaitDisconnect(t)
	got := srv.Stats()
	if got.Connections != 1 || got.Logins != 1 || got.SessionsBegun != 1 {
		t.Errorf("the server saw %d connections, %d logins and %d sessions begun; want 1 of each", got.Connections, got.Logins, got.SessionsBegun)
	}
	if got.Cancels != 0 || got.TimeoutProperties != 0 {
		t.Errorf("the server was sent %d XMLA Cancels and %d Timeout properties, want none", got.Cancels, got.TimeoutProperties)
	}
	if got.SessionsEnded != 0 {
		t.Errorf("the server saw %d sessions ended on a broken connection, want 0", got.SessionsEnded)
	}
}

// A long statement sends nothing before its first row: the fake sends no
// byte at all.
func TestCancelBeforeTheFirstByteStopsQuery(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Stall("slow", "")
		conn := open(t, srv)
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)

		var err error
		within(t, "Query", func() { _, err = as.send(ctx, conn, "slow") })
		_ = as.told(t, 0, err)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Query returned %v, want an error that is context.Canceled", err)
		}
		notAKind(t, err)
		// Cancel closes the socket and nothing else.
		srv.AwaitDisconnect(t)
		wantBrokenAndAlone(t, srv, conn)
	})
}

var idField = []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}}

// twoRowsOfThree is the start of a rowset of three rows, cut before the
// third.
func twoRowsOfThree() string {
	whole := xmlatest.Rowset(idField, cells(idField, "1"), cells(idField, "2"), cells(idField, "3"))
	return whole[:strings.Index(whole, "<row><t_x005B_id_x005D_>3")]
}

// stalledAfterTwoRows opens a connection, sends a statement, asking for the
// run's encoding, that the fake answers with two rows and then silence, and
// reads the two rows.
func stalledAfterTwoRows(t *testing.T, as *encoding, ctx context.Context) (*xmlatest.Server, *xmla.Conn, *xmla.Rows) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Stall("slow", twoRowsOfThree())
	conn := open(t, srv)
	rows, err := as.send(ctx, conn, "slow")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	for i := range 2 {
		if !rows.Next() {
			t.Fatalf("no row %d: %v", i+1, rows.Err())
		}
	}
	return srv, conn, rows
}

func TestCancelMidRowsetStopsTheRows(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		ctx, cancel := context.WithCancel(context.Background())
		srv, conn, rows := stalledAfterTwoRows(t, as, ctx)
		time.AfterFunc(50*time.Millisecond, cancel)

		var more bool
		within(t, "Next", func() { more = rows.Next() })
		_ = as.told(t, 2, rows.Err())

		if more {
			t.Fatal("Next gave a row the server never sent")
		}
		if err := rows.Err(); !errors.Is(err, context.Canceled) {
			t.Fatalf("Rows.Err is %v, want an error that is context.Canceled", err)
		}
		notAKind(t, rows.Err())
		srv.AwaitDisconnect(t)
		wantBrokenAndAlone(t, srv, conn)
	})
}

// The time limit runs while the caller is busy with a row: a cancel that
// comes then stops the rows though more of them have already arrived.
func TestCancelWhileTheCallerHoldsARowStopsTheRows(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		conn := open(t, srv)
		ctx, cancel := context.WithCancel(context.Background())
		rows, err := as.send(ctx, conn, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if !rows.Next() {
			t.Fatalf("no first row: %v", rows.Err())
		}

		cancel()
		srv.AwaitDisconnect(t)

		if rows.Next() {
			t.Error("Next gave a row after the cancel had closed the socket")
		}
		if err := rows.Err(); !errors.Is(err, context.Canceled) {
			t.Errorf("Rows.Err is %v, want an error that is context.Canceled", err)
		}
		wantBrokenAndAlone(t, srv, conn)
	})
}

func TestTheDeadlineBeforeTheFirstByteIsItsOwnError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Stall("slow", "")
		conn := open(t, srv)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		var err error
		within(t, "Query", func() { _, err = as.send(ctx, conn, "slow") })
		_ = as.told(t, 0, err)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Query returned %v, want an error that is context.DeadlineExceeded", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Errorf("the deadline's error, %v, is also context.Canceled", err)
		}
		notAKind(t, err)
		srv.AwaitDisconnect(t)
		wantBrokenAndAlone(t, srv, conn)
	})
}

func TestTheDeadlineMidRowsetIsItsOwnError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		srv, conn, rows := stalledAfterTwoRows(t, as, ctx)

		var more bool
		within(t, "Next", func() { more = rows.Next() })
		_ = as.told(t, 2, rows.Err())

		if more {
			t.Fatal("Next gave a row the server never sent")
		}
		err := rows.Err()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Rows.Err is %v, want an error that is context.DeadlineExceeded", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Errorf("the deadline's error, %v, is also context.Canceled", err)
		}
		notAKind(t, err)
		srv.AwaitDisconnect(t)
		wantBrokenAndAlone(t, srv, conn)
	})
}

func TestAContextThatHasAlreadyEndedSendsNothing(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		conn := open(t, srv)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := as.send(ctx, conn, "EVALUATE 't'")

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Query returned %v, want an error that is context.Canceled", err)
		}
		srv.AwaitDisconnect(t)
		if got := srv.Stats().Statements; got != 0 {
			t.Errorf("the server was sent %d statements, want 0", got)
		}
		wantBrokenAndAlone(t, srv, conn)
	})
}

// The context is the statement's: once its last row is read, ending the
// context does nothing to the connection.
func TestCancelAfterTheLastRowLeavesTheConnectionUsable(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		conn := open(t, srv)
		ctx, cancel := context.WithCancel(context.Background())
		rows, err := as.send(ctx, conn, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		readAll(t, rows)

		cancel()
		time.Sleep(20 * time.Millisecond) // long enough for a hold left on the socket to act

		rows, err = as.send(context.Background(), conn, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("the Query after it: %v", err)
		}
		if got := len(readAll(t, rows)); got != 3 {
			t.Errorf("read %d rows, want 3", got)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		if got := srv.Stats().SessionsEnded; got != 1 {
			t.Errorf("the server saw %d sessions ended, want 1", got)
		}
	})
}

func TestCancellingOneConnectionsStatementLeavesAnotherAlone(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Stall("slow", "")
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		stopped, other := open(t, srv), open(t, srv)
		rows, err := as.send(context.Background(), other, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if !rows.Next() {
			t.Fatalf("no first row: %v", rows.Err())
		}

		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)
		if _, err := as.send(ctx, stopped, "slow"); !errors.Is(err, context.Canceled) {
			t.Fatalf("Query returned %v, want an error that is context.Canceled", err)
		}

		n := 1
		for rows.Next() {
			n++
		}
		if err := rows.Err(); err != nil || n != 3 {
			t.Errorf("the other connection read %d rows and ended with %v; want 3 and no error", n, err)
		}
		if rows, err = as.send(context.Background(), other, "EVALUATE 't'"); err != nil {
			t.Fatalf("the other connection's next Query: %v", err)
		}
		readAll(t, rows)
	})
}

func TestALostSocketBreaksTheConnection(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		t.Run("before the first byte", func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Stall("slow", "")
			conn := open(t, srv)
			time.AfterFunc(50*time.Millisecond, srv.DropConnections)

			var err error
			within(t, "Query", func() { _, err = as.send(context.Background(), conn, "slow") })
			_ = as.told(t, 0, err)

			wantKind(t, err, xmla.Connection)
			wantBrokenAndAlone(t, srv, conn)
		})
		t.Run("mid-rowset", func(t *testing.T) {
			srv, conn, rows := stalledAfterTwoRows(t, as, context.Background())
			srv.DropConnections()

			var more bool
			within(t, "Next", func() { more = rows.Next() })
			_ = as.told(t, 2, rows.Err())

			if more {
				t.Fatal("Next gave a row the server never sent")
			}
			wantKind(t, rows.Err(), xmla.Connection)
			wantBrokenAndAlone(t, srv, conn)
		})
	})
}

func TestAResponseErrorBreaksTheConnection(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		t.Run("from Query", func(t *testing.T) {
			as.textOnly(t, notWellFormed)
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply("bad", "<Envelope><Body></Wrong></Envelope>")
			conn := open(t, srv)

			_, err := as.send(context.Background(), conn, "bad")

			wantKind(t, err, xmla.Response)
			wantBrokenAndAlone(t, srv, conn)
		})
		t.Run("from the rows", func(t *testing.T) {
			// In binary XML it is the refusal of a type pair, which
			// TestARefusedPairIsNotReadAgain holds to the same.
			as.textOnly(t, neverPrinted)
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply("bad", xmlatest.Rowset(idField, cells(idField, "1"), cells(idField, "not a number")))
			conn := open(t, srv)
			rows, err := as.send(context.Background(), conn, "bad")
			if err != nil {
				t.Fatalf("Query: %v", err)
			}
			for rows.Next() {
			}

			wantKind(t, rows.Err(), xmla.Response)
			wantBrokenAndAlone(t, srv, conn)
		})
	})
}

// The rest of a response is never read to save a connection: the fake would
// hold a client that tried for ever.
func TestClosingRowsEarlyReadsNoFurther(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv, conn, rows := stalledAfterTwoRows(t, as, context.Background())

		within(t, "Rows.Close", func() {
			if err := rows.Close(); err != nil {
				t.Errorf("Rows.Close: %v", err)
			}
		})

		wantBrokenAndAlone(t, srv, conn)
	})
}

// Closing a connection whose rows are still open is the same: the socket is
// closed and nothing is read or sent first.
func TestCloseWithRowsOpenJustClosesTheSocket(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv, conn, _ := stalledAfterTwoRows(t, as, context.Background())

		within(t, "Close", func() {
			if err := conn.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
		})

		srv.AwaitDisconnect(t)
		if got := srv.Stats().SessionsEnded; got != 0 {
			t.Errorf("the server saw %d sessions ended, want 0", got)
		}
	})
}

// A long statement sends nothing before its first row, so silence is not a
// failure: with no deadline the client waits.
func TestASilentServerIsWaitedFor(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.ReplyAfter("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"), 700*time.Millisecond)
		conn := open(t, srv)

		rows, err := as.send(context.Background(), conn, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if got := len(readAll(t, rows)); got != 3 {
			t.Errorf("read %d rows, want 3", got)
		}
	})
}

// Spec section 6: the time limit is the caller's context and nothing else.
// It reads no reply, so it has no response encoding.
func TestTheClientHasNoTimeLimitSettingOfItsOwn(t *testing.T) {
	cfg := reflect.TypeOf(xmla.Config{})
	for i := range cfg.NumField() {
		f := cfg.Field(i)
		name := strings.ToLower(f.Name)
		if f.Type == reflect.TypeOf(time.Duration(0)) || strings.Contains(name, "timeout") || strings.Contains(name, "limit") || strings.Contains(name, "deadline") {
			t.Errorf("Config.%s looks like a time-limit setting", f.Name)
		}
	}
}

// A caller that cancels with a cause of its own finds both in the error.
func TestACancelsOwnCauseIsKept(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Stall("slow", "")
		conn := open(t, srv)
		another := errors.New("another chunk failed")
		ctx, cancel := context.WithCancelCause(context.Background())
		time.AfterFunc(50*time.Millisecond, func() { cancel(another) })

		var err error
		within(t, "Query", func() { _, err = as.send(ctx, conn, "slow") })
		_ = as.told(t, 0, err)

		if !errors.Is(err, context.Canceled) || !errors.Is(err, another) {
			t.Fatalf("Query returned %v, want an error that is context.Canceled and the cause", err)
		}
		notAKind(t, err)
	})
}
