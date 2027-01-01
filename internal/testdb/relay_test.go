package testdb_test

// The relay the tests put between scoot and a server (issue #236). What a
// test concludes from a silence is only as good as these: the bytes that
// passed before it, and which connections scoot closed.

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/testdb"
)

// saying is a server that sends each connection the same bytes and then
// reads until the other end is gone.
func saying(t *testing.T, content []byte) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = conn.Write(content)
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()
	return listener.Addr().String()
}

// through is a connection by way of the relay, closed when the test ends.
func through(t *testing.T, r *testdb.Relay) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", r.Address())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// read is what arrives within the time, and what ended it.
func read(conn net.Conn, n int, within time.Duration) ([]byte, error) {
	_ = conn.SetReadDeadline(time.Now().Add(within))
	got := make([]byte, n)
	at, err := io.ReadFull(conn, got)
	return got[:at], err
}

var content = bytes.Repeat([]byte("0123456789"), 20_000)

func TestARelayPassesEveryByteOnUntilItIsHeld(t *testing.T) {
	t.Parallel()
	r := testdb.NewRelay(t, saying(t, content))
	if got, err := read(through(t, r), len(content), 10*time.Second); err != nil || !bytes.Equal(got, content) {
		t.Errorf("%d bytes and %v, want all %d", len(got), err, len(content))
	}
	r.Hold()
	got, err := read(through(t, r), 1, 200*time.Millisecond)
	if late, ok := err.(net.Error); len(got) != 0 || !ok || !late.Timeout() {
		t.Errorf("a held relay gave %d bytes and %v, want silence and an open connection", len(got), err)
	}
}

func TestARelayGoesSilentAtTheByteItIsTold(t *testing.T) {
	t.Parallel()
	r := testdb.NewRelay(t, saying(t, content))
	r.HoldAfter(70_001)
	got, err := read(through(t, r), len(content), time.Second)
	if late, ok := err.(net.Error); !bytes.Equal(got, content[:70_001]) || !ok || !late.Timeout() {
		t.Errorf("%d bytes and %v, want the first 70,001, then silence and an open connection", len(got), err)
	}
	select {
	case <-r.Held():
	default:
		t.Error("the relay does not say that it is held")
	}
}

func TestARelayCutsOneConnectionAndCarriesTheNext(t *testing.T) {
	t.Parallel()
	r := testdb.NewRelay(t, saying(t, content))
	r.CutAfter(100_000)
	if got, err := read(through(t, r), len(content), 10*time.Second); err == nil || len(got) > 100_000 {
		t.Errorf("%d bytes and %v, want a connection cut by its 100,000th", len(got), err)
	}
	if got, err := read(through(t, r), len(content), 10*time.Second); err != nil {
		t.Errorf("the connection after the cut gave %d bytes and %v, want all", len(got), err)
	}
	if accepted, cuts := r.Counts(); accepted != 2 || cuts != 1 {
		t.Errorf("%d connections and %d cuts, want 2 and 1", accepted, cuts)
	}
}

// A silent server tells scoot nothing, so whether scoot closed its
// connections has to be seen from the other end.
func TestAHeldRelaySeesWhichConnectionsWereClosed(t *testing.T) {
	t.Parallel()
	r := testdb.NewRelay(t, saying(t, content))
	first, second := through(t, r), through(t, r)
	for _, conn := range []net.Conn{first, second} {
		if _, err := read(conn, 10, 10*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	r.Hold()
	first.Close()
	if left := r.LeftOpen(300 * time.Millisecond); left != 1 {
		t.Errorf("%d connections left open, want the second alone", left)
	}
	second.Close()
	if left := r.LeftOpen(10 * time.Second); left != 0 {
		t.Errorf("%d connections left open, want none", left)
	}
}

func TestARelayCanChangeWhatTheServerSaysAndStandInFrontOfAnotherAddress(t *testing.T) {
	t.Parallel()
	r := testdb.NewRelay(t, saying(t, []byte("data is on port A")))
	other := r.Front(saying(t, []byte("the data")))
	r.Rewrite(func(sent []byte) []byte { return bytes.ReplaceAll(sent, []byte("port A"), []byte("port B")) })
	if got, err := read(through(t, r), len("data is on port B"), 10*time.Second); err != nil || string(got) != "data is on port B" {
		t.Errorf("got %q and %v", got, err)
	}
	conn, err := net.Dial("tcp", other)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got, err := read(conn, len("the data"), 10*time.Second); err != nil || string(got) != "the data" {
		t.Errorf("by the other address: got %q and %v", got, err)
	}
	r.Hold()
	conn.Close()
	if left := r.LeftOpen(200 * time.Millisecond); left != 1 {
		t.Errorf("%d connections left open, want the first alone: both addresses are one relay", left)
	}
}

// A held relay is asked whether scoot has sent the server anything: the bytes
// it takes and passes no further are counted with those it passed on.
func TestARelaySaysHowMuchScootSentHeldOrNot(t *testing.T) {
	t.Parallel()
	r := testdb.NewRelay(t, saying(t, nil))
	conn := through(t, r)
	sends := func(text string, want int64) {
		t.Helper()
		if _, err := conn.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(10 * time.Second); r.Sent() != want; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the relay says scoot sent %d bytes, want %d", r.Sent(), want)
			}
		}
	}
	sends("hello", 5)
	r.Hold()
	sends("is anybody there", 21)
}
