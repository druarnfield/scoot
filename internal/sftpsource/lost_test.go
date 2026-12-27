package sftpsource_test

// Which failures of the sftp driver are a lost connection (issue #422): a
// call that failed with one is made again on a new connection, and a failure
// of the file itself is not.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/sftpsource"
	"github.com/druarnfield/scoot/internal/sftpsource/sftptest"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAFailureOfTheConnectionIsMarkedLostAndOneOfTheFileIsNot(t *testing.T) {
	server := sftptest.Find(t)
	root := server.Root(t, sftptest.File{Name: "large.bin", Content: bytes.Repeat([]byte("0123456789abcdef"), 1<<18)})
	connect := func(t *testing.T) (*testdb.Relay, *sftpsource.Driver) {
		r, cfg := relayed(t, server, root)
		driver, err := sftpsource.Connect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = driver.Close() })
		return r, driver
	}
	t.Run("a connection cut under a fetch", func(t *testing.T) {
		r, driver := connect(t)
		r.HoldAfter(200 << 10)
		time.AfterFunc(300*time.Millisecond, r.Close)
		err := within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", io.Discard) })
		if !errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want a lost connection", err)
		}
		// Every call after it finds the connection lost too.
		if _, err := driver.List(context.Background(), "", false); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a listing on the cut connection gave %v, want a lost connection", err)
		}
		if err := driver.Fetch(context.Background(), "large.bin", io.Discard); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a fetch on the cut connection gave %v, want a lost connection", err)
		}
	})
	t.Run("a server that sends nothing for the limit", func(t *testing.T) {
		sftpsource.Limits(t, 30*time.Second, 400*time.Millisecond, 2*time.Second)
		r, driver := connect(t)
		r.HoldAfter(200 << 10)
		err := within(t, 5*time.Second, "Fetch", func() error { return driver.Fetch(context.Background(), "large.bin", io.Discard) })
		if !errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want a lost connection", err)
		}
	})
	t.Run("a call on a driver that was closed", func(t *testing.T) {
		_, driver := connect(t)
		_ = driver.Close()
		if _, err := driver.List(context.Background(), "", false); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("a listing gave %v, want a lost connection", err)
		}
		if err := driver.Fetch(context.Background(), "large.bin", io.Discard); !errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want a lost connection", err)
		}
	})
	t.Run("a file that is not there is no lost connection", func(t *testing.T) {
		_, driver := connect(t)
		err := driver.Fetch(context.Background(), "missing.bin", io.Discard)
		if err == nil || errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want a failure of the file", err)
		}
	})
	t.Run("a cancel is no lost connection", func(t *testing.T) {
		r, driver := connect(t)
		ctx, cancel := context.WithCancel(context.Background())
		r.HoldAfter(200 << 10)
		time.AfterFunc(300*time.Millisecond, cancel)
		err := within(t, 3*time.Second, "Fetch", func() error { return driver.Fetch(ctx, "large.bin", io.Discard) })
		if !errors.Is(err, context.Canceled) || errors.Is(err, filesource.ErrLost) {
			t.Errorf("got %v, want the cancel alone", err)
		}
	})
}
