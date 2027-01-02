package xmla_test

// The replies of the login and of the instance lookup are bounded as text
// (the owner's ruling of 2 January 2027). They come before anything is
// staged, the lookup's from a peer that has proved nothing, and a compressed
// reply of a few KB can be hundreds of MiB as text.

import (
	"context"
	"net"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestAReplyOfTheLoginOrTheLookupThatExpandsPastOneMiBIsRefused(t *testing.T) {
	const large = 256 << 20
	for name, tc := range map[string]struct {
		reply xmlatest.ExpandingReply
		says  string
	}{
		"the login's challenge":         {xmlatest.ExpandChallenge, "the server's reply to the login"},
		"the session's beginning":       {xmlatest.ExpandBeginSession, "the server's reply to BeginSession"},
		"the SQL Server Browser's rows": {xmlatest.ExpandLookup, "the SQL Server Browser's reply"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{
				Browser:   &xmlatest.Browser{Instance: "FINANCE"},
				Expanding: &xmlatest.Expanding{Reply: tc.reply, Bytes: large},
			})
			cfg := named(srv, "FINANCE")
			var on int64
			cfg.Dial = countingDial(&on)

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			conn, err := xmla.Open(context.Background(), cfg)
			runtime.ReadMemStats(&after)
			if err == nil {
				_ = conn.Close()
				t.Fatal("Open read the reply and succeeded")
			}
			wantKind(t, err, xmla.Response)
			if !strings.Contains(err.Error(), tc.says) || !strings.Contains(err.Error(), "more than 1 MiB as text") {
				t.Errorf("the error does not name the reply and the limit: %v", err)
			}
			// One block is decompressed before the bound is met, and a
			// block may hold 16 MiB: its buffer, as it grew, is most of
			// what is allocated. Without the bound it was over 1,000 MiB.
			if got := after.TotalAlloc - before.TotalAlloc; got > 128<<20 {
				t.Errorf("Open allocated %d MiB to refuse it", got>>20)
			}
			// The reply really was small: what would have been read is on
			// the wire in well under 1 MiB.
			if on == 0 || on > 100<<10 {
				t.Errorf("the sockets received %d bytes, want a few KB", on)
			}
		})
	}
}

// The bound is on those replies alone: a statement's reply of any length is
// read, and a login's reply just under the bound is too.
func TestAReplyOfTheLoginJustUnderOneMiBIsRead(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{
		Expanding: &xmlatest.Expanding{Reply: xmlatest.ExpandBeginSession, Bytes: 1<<20 - 4096},
	})
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	wantUsable(t, srv, conn)
}

// countingConn adds what it reads to a count.
type countingConn struct {
	net.Conn
	read *int64
}

func (c countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	*c.read += int64(n)
	return n, err
}

// countingDial dials sockets that count the bytes they receive. The
// connections of one Open are used one after another.
func countingDial(read *int64) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		return countingConn{nc, read}, err
	}
}
