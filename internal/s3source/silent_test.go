package s3source_test

// A store that goes silent, and a connection that is lost (issue #423, after
// flake2 and #422): every wait on the store has a limit, a cancel ends one
// at once, a close never waits, and a failure of the connection is marked
// lost where one of the file is not. The store is reached through a relay
// that can stop relaying, over HTTP and over HTTPS.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
)

// eachStore runs a test against the store over HTTP and over HTTPS, where
// the TLS handshake is one more wait.
func eachStore(t *testing.T, run func(t *testing.T, store s3test.Store)) {
	t.Run("over HTTP", func(t *testing.T) { run(t, s3test.Find(t)) })
	t.Run("over HTTPS", func(t *testing.T) { run(t, s3test.FindTLS(t)) })
}

func TestAStoreSilentFromTheFirstByteIsGivenUpOnWhenTheTimeToReachItHasPassed(t *testing.T) {
	eachStore(t, func(t *testing.T, store s3test.Store) {
		s3source.Limits(t, 300*time.Millisecond, time.Minute)
		r, cfg := relayed(t, store, store.Root(t))
		r.Hold()
		driver := connect(t, cfg)
		err := within(t, 3*time.Second, "Check", func() error { return driver.Check(context.Background()) })
		var failed *s3source.Error
		if !errors.As(err, &failed) || failed.Part != s3source.PartReach || !strings.Contains(err.Error(), "did not answer") {
			t.Errorf("got %v, want a failure to reach the store that says it did not answer in time", err)
		}
	})
}

func TestAListingOfASilentStoreFailsAtTheLimit(t *testing.T) {
	eachStore(t, func(t *testing.T, store s3test.Store) {
		s3source.Limits(t, 30*time.Second, 300*time.Millisecond)
		r, cfg := relayed(t, store, store.Root(t))
		driver := connect(t, cfg)
		if err := driver.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		r.Hold()
		err := within(t, 3*time.Second, "List", func() error {
			_, err := driver.List(context.Background(), "", true)
			return err
		})
		if !errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want a lost connection", err)
		}
	})
}

// The TLS handshake of a new connection has the time to connect, not the
// silence allowed later, and a listing or a fetch may be what makes it.
func TestATLSHandshakeTheStoreNeverAnswersIsWordedByTheTimeToConnect(t *testing.T) {
	store := s3test.FindTLS(t)
	s3source.Limits(t, 300*time.Millisecond, time.Minute)
	r, cfg := relayed(t, store, store.Root(t))
	r.Hold()
	driver := connect(t, cfg)
	err := within(t, 3*time.Second, "List", func() error {
		_, err := driver.List(context.Background(), "", true)
		return err
	})
	if !errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "did not answer within 300ms") {
		t.Errorf("got %v, want a lost connection that says the store did not answer within the time to connect", err)
	}
}

// The HTTP client goes on with a connection being made when the call that
// wanted it has ended, and closes only those nobody waits for. The driver's
// close leaves none, whatever a connection was at.
func TestClosingADriverClosesAConnectionThatIsBeingMade(t *testing.T) {
	eachStore(t, func(t *testing.T, store s3test.Store) {
		r, cfg := relayed(t, store, store.Root(t))
		r.Hold()
		driver := connect(t, cfg)
		checked := make(chan error, 1)
		go func() { checked <- driver.Check(context.Background()) }()
		for made := 0; made == 0; made, _ = r.Counts() {
			time.Sleep(time.Millisecond)
		}
		_ = within(t, time.Second, "Close", driver.Close)
		if err := within(t, time.Second, "Check", func() error { return <-checked }); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("the call beside the close gave %v, want a lost connection", err)
		}
		if n := r.LeftOpen(3 * time.Second); n != 0 {
			t.Errorf("%d connections to the store are still open", n)
		}
	})
}

func TestAStoreThatGoesSilentUnderAFetch(t *testing.T) {
	eachStore(t, func(t *testing.T, store s3test.Store) {
		root := store.Root(t, s3test.File{Name: "large.bin", Content: large(4 << 20)})
		t.Run("a cancel ends the fetch at once, and the close after it", func(t *testing.T) {
			r, cfg := relayed(t, store, root)
			driver := connect(t, cfg)
			ctx, cancel := context.WithCancel(context.Background())
			r.HoldAfter(200 << 10)
			time.AfterFunc(300*time.Millisecond, cancel)
			err := within(t, 3*time.Second, "Fetch", func() error { return driver.Fetch(ctx, "large.bin", io.Discard) })
			if !errors.Is(err, context.Canceled) || errors.Is(err, filesource.ErrLost) {
				t.Errorf("got %v, want the cancel alone", err)
			}
			_ = within(t, time.Second, "Close", driver.Close)
		})
		t.Run("with no cancel, the fetch fails once the store has sent nothing for the limit", func(t *testing.T) {
			s3source.Limits(t, 30*time.Second, 400*time.Millisecond)
			r, cfg := relayed(t, store, root)
			driver := connect(t, cfg)
			r.HoldAfter(200 << 10)
			var got bytes.Buffer
			err := within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", &got) })
			if !errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "sent nothing for 400ms") {
				t.Errorf("got %v, want a lost connection that says the store sent nothing for the limit", err)
			}
			if got.Len() >= 4<<20 {
				t.Errorf("the fetch wrote all %d bytes through a relay that stopped", got.Len())
			}
		})
		t.Run("a close beside the fetch ends it", func(t *testing.T) {
			r, cfg := relayed(t, store, root)
			driver := connect(t, cfg)
			r.HoldAfter(200 << 10)
			time.AfterFunc(300*time.Millisecond, func() { driver.Close() })
			err := within(t, 3*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", io.Discard) })
			if !errors.Is(err, filesource.ErrLost) {
				t.Errorf("got %v, want a lost connection", err)
			}
		})
	})
}

func TestAFailureOfTheConnectionIsMarkedLostAndOneOfTheFileIsNot(t *testing.T) {
	store := s3test.Find(t)
	root := store.Root(t, s3test.File{Name: "large.bin", Content: large(4 << 20)})
	t.Run("a connection cut under a fetch", func(t *testing.T) {
		r, cfg := relayed(t, store, root)
		driver := connect(t, cfg)
		r.HoldAfter(200 << 10)
		time.AfterFunc(300*time.Millisecond, r.Close)
		var got bytes.Buffer
		err := within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", &got) })
		// The end of the stream is no whole file.
		if !errors.Is(err, filesource.ErrLost) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("got %v after %d bytes, want a lost connection with no end of a stream in its chain", err, got.Len())
		}
		// The relay is gone: the next call finds nothing to reach.
		if _, err := driver.List(context.Background(), "", false); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a listing after the cut gave %v, want a lost connection", err)
		}
	})
	t.Run("a call on a driver that was closed", func(t *testing.T) {
		driver := connect(t, store.Config(root))
		_ = driver.Close()
		if _, err := driver.List(context.Background(), "", false); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a listing gave %v, want a lost connection", err)
		}
		if err := driver.Fetch(context.Background(), "large.bin", io.Discard); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want a lost connection", err)
		}
	})
	t.Run("a file that is not there is no lost connection", func(t *testing.T) {
		err := connect(t, store.Config(root)).Fetch(context.Background(), "missing.bin", io.Discard)
		if err == nil || errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "missing.bin is no longer there") {
			t.Errorf("got %v, want a failure of the file", err)
		}
	})
	t.Run("a writer that fails is no lost connection, and its error is given", func(t *testing.T) {
		full := errors.New("the disk is full")
		err := connect(t, store.Config(root)).Fetch(context.Background(), "large.bin", failing{full})
		if !errors.Is(err, full) || errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want the writer's error", err)
		}
	})
}

type failing struct{ err error }

func (f failing) Write([]byte) (int, error) { return 0, f.err }
