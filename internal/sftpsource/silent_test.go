package sftpsource_test

// A server that goes silent (issue #421, after flake2): every wait on it has
// a limit, a cancel ends one at once, and a close never waits for long. The
// server is reached through a relay that can stop relaying, since a
// container cannot be told to say nothing.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/sftpsource"
	"github.com/druarnfield/scoot/internal/sftpsource/sftptest"
	"github.com/druarnfield/scoot/internal/testdb"
)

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

func relayed(t *testing.T, server sftptest.Server, root string) (*testdb.Relay, sftpsource.Config) {
	r := testdb.NewRelay(t, server.Address())
	cfg := server.Config(t, root)
	cfg.Host, cfg.Port = "127.0.0.1", r.Port()
	return r, cfg
}

func TestAServerSilentAtTheLoginIsGivenUpOnWhenTheTimeToConnectHasPassed(t *testing.T) {
	server := sftptest.Find(t)
	sftpsource.Limits(t, 300*time.Millisecond, time.Minute, 2*time.Second)
	r, cfg := relayed(t, server, server.Root(t))
	r.Hold()
	err := within(t, 3*time.Second, "Connect", func() error {
		_, err := sftpsource.Connect(context.Background(), cfg)
		return err
	})
	var failed *sftpsource.Error
	if !errors.As(err, &failed) || failed.Part != sftpsource.PartReach || !strings.Contains(err.Error(), "did not answer within") {
		t.Errorf("got %v, want a failure to reach the host that says it did not answer in time", err)
	}
}

func TestAServerThatGoesSilentUnderAFetch(t *testing.T) {
	server := sftptest.Find(t)
	root := server.Root(t, sftptest.File{Name: "large.bin", Content: bytes.Repeat([]byte("0123456789abcdef"), 1<<18)})
	t.Run("a cancel ends the fetch at once, and the close after it", func(t *testing.T) {
		r, cfg := relayed(t, server, root)
		driver, err := sftpsource.Connect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		r.HoldAfter(200 << 10)
		time.AfterFunc(500*time.Millisecond, cancel)
		err = within(t, 3*time.Second, "Fetch", func() error { return driver.Fetch(ctx, "large.bin", io.Discard) })
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v, want the cancel", err)
		}
		_ = within(t, time.Second, "Close", driver.Close)
	})
	t.Run("with no cancel, the fetch fails once the server has sent nothing for the limit", func(t *testing.T) {
		sftpsource.Limits(t, 30*time.Second, 400*time.Millisecond, 2*time.Second)
		r, cfg := relayed(t, server, root)
		driver, err := sftpsource.Connect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer driver.Close()
		r.HoldAfter(200 << 10)
		var got bytes.Buffer
		err = within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", &got) })
		if err == nil || !strings.Contains(err.Error(), "sent nothing for") {
			t.Errorf("got %v, want an error that says the server sent nothing", err)
		}
		// The end of a stream is under the library's error, and is no whole file.
		if got.Len() >= 4<<20 {
			t.Errorf("the fetch wrote all %d bytes through a relay that stopped", got.Len())
		}
	})
	t.Run("a close beside the fetch ends it", func(t *testing.T) {
		r, cfg := relayed(t, server, root)
		driver, err := sftpsource.Connect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		r.HoldAfter(200 << 10)
		time.AfterFunc(300*time.Millisecond, func() { driver.Close() })
		err = within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", io.Discard) })
		if err == nil {
			t.Error("a fetch whose driver was closed under it gave no error")
		}
	})
}

func TestAListingOfASilentServerFailsAtTheLimit(t *testing.T) {
	server := sftptest.Find(t)
	sftpsource.Limits(t, 30*time.Second, 300*time.Millisecond, 500*time.Millisecond)
	r, cfg := relayed(t, server, server.Root(t))
	driver, err := sftpsource.Connect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	r.Hold()
	err = within(t, 3*time.Second, "List", func() error {
		_, err := driver.List(context.Background(), "", true)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "sent nothing for") {
		t.Errorf("got %v, want an error that says the server sent nothing", err)
	}
}
