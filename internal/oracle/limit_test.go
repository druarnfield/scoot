package oracle

import (
	"context"
	"database/sql/driver"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/sijms/go-ora/v3/configurations"
)

// shortLimit is the limit of a connect in these tests, in place of the 30
// seconds.
const shortLimit = 300 * time.Millisecond

// withLimit shortens the limit of a connect for one test.
func withLimit(t *testing.T, limit time.Duration) {
	t.Helper()
	was := connectLimit
	connectLimit = limit
	t.Cleanup(func() { connectLimit = was })
}

// unansweredIn is the whole sentence of a connect whose limit ran out.
const unansweredIn = "could not connect to the Oracle server at db.example:1521: the server did not answer within 300ms"

// A driver that never comes back from the server, with nobody to cancel it
// (issue #436): the connect ends at its limit, and says so in the sentence
// every other failure of a connect gives.
func TestAConnectNobodyCancelsEndsAtItsLimit(t *testing.T) {
	withLimit(t, shortLimit)
	var deadline time.Duration
	never := func(ctx context.Context, _ *configurations.ConnectionConfig) (driver.Conn, error) {
		if at, ok := ctx.Deadline(); ok {
			deadline = time.Until(at)
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	returned := make(chan error, 1)
	go func() {
		_, err := connectBy(context.Background(), nil, Config{Host: "db.example", Port: 1521, ServiceName: "S", User: "u", Password: "hidden-pw"}, never)
		returned <- err
	}()
	select {
	case err := <-returned:
		var e *Error
		if !errors.As(err, &e) || e.Text != unansweredIn {
			t.Errorf("the error is %v, want %q", err, unansweredIn)
		}
		if LoginRefused(err) {
			t.Errorf("a refused login: %v", err)
		}
		// It is a server that could not be reached, and nobody's cancel: the
		// engine tries it again, which it does not for a context that is done.
		for _, done := range []error{context.DeadlineExceeded, context.Canceled} {
			if errors.Is(err, done) {
				t.Errorf("the error is %v: %v", done, err)
			}
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the connect had not returned after 10s, with a limit of 300ms")
	}
	// The dial has no timer of its own: the limit is the context's, which
	// the driver dials under.
	if deadline <= 0 || deadline > shortLimit {
		t.Errorf("the driver was given %s to connect in, want the limit of %s", deadline, shortLimit)
	}
}

// A cancel still ends the connect at once, and is the cancel (issue #236).
func TestACancelledConnectIsTheCancelAndNotTheLimit(t *testing.T) {
	withLimit(t, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	never := func(ctx context.Context, _ *configurations.ConnectionConfig) (driver.Conn, error) {
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	}
	_, err := connectBy(ctx, nil, Config{Host: "db.example", Port: 1521, ServiceName: "S", User: "u", Password: "p"}, never)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the error is %v, want one that is context.Canceled", err)
	}
}

// The caller's own deadline is the caller's, not the limit.
func TestACallersDeadlineIsNotTheLimit(t *testing.T) {
	withLimit(t, time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	never := func(ctx context.Context, _ *configurations.ConnectionConfig) (driver.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	_, err := connectBy(ctx, nil, Config{Host: "db.example", Port: 1521, ServiceName: "S", User: "u", Password: "p"}, never)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the error is %v, want one that is context.DeadlineExceeded", err)
	}
}

// The driver itself, at a server that takes the connection and says nothing:
// over TCP it waits for the answer to its first packet, and over TCPS for a
// TLS handshake, with no regard for the context.
func TestTheDriverAtAServerThatSaysNothingEndsAtTheLimit(t *testing.T) {
	for name, tcps := range map[string]bool{"TCP": false, "TCPS": true} {
		t.Run(name, func(t *testing.T) {
			withLimit(t, shortLimit)
			silent, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer silent.Close()
			go func() {
				for {
					conn, err := silent.Accept()
					if err != nil {
						return
					}
					defer conn.Close()
				}
			}()
			port := silent.Addr().(*net.TCPAddr).Port
			returned := make(chan error, 1)
			go func() {
				d, err := Connect(context.Background(), nil, Config{Host: "127.0.0.1", Port: port, ServiceName: "S", User: "u", Password: "p", TCPS: tcps, TrustServerCertificate: tcps})
				d.Close()
				returned <- err
			}()
			select {
			case err := <-returned:
				want := "could not connect to the Oracle server at " + silent.Addr().String() + ": the server did not answer within 300ms"
				if err == nil || err.Error() != want {
					t.Errorf("the error is %v, want %q", err, want)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the connect had not returned after 10s, with a limit of 300ms")
			}
		})
	}
}
