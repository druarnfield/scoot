package xmla_test

// Sockets cut through Config.Dial, at a chosen byte of a chosen reply.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The client's messages in the order it sends them, each in one write: a cut
// is placed in the reply to one of them.
const (
	toNegotiate = iota + 1
	toAuthenticate
	toBeginSession
	toFirstStatement
	toSecondStatement
)

// cutConn fails every read once it has given bytes of the reply to the
// client's message numbered reply. It is used by one goroutine at a time.
type cutConn struct {
	net.Conn
	reply, bytes int
	err          error

	sent, got int
}

func (c *cutConn) Write(p []byte) (int, error) {
	c.sent++
	c.got = 0
	return c.Conn.Write(p)
}

func (c *cutConn) Read(p []byte) (int, error) {
	if c.sent == c.reply {
		left := c.bytes - c.got
		if left <= 0 {
			_ = c.Close()
			return 0, c.err
		}
		p = p[:min(len(p), left)]
	}
	n, err := c.Conn.Read(p)
	c.got += n
	return n, err
}

var reset error = &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}

// cuts are the two ways a socket ends.
var cuts = map[string]error{"closed": io.EOF, "reset": reset}

// openCut opens a connection that is cut after the given bytes of a reply.
func openCut(srv *xmlatest.Server, reply, bytes int, err error) (*xmla.Conn, *cutConn, error) {
	cut := &cutConn{reply: reply, bytes: bytes, err: err}
	cfg := config(srv)
	cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		cut.Conn = nc
		return cut, err
	}
	conn, err := xmla.Open(context.Background(), cfg)
	return conn, cut, err
}

// Only the first read after AUTHENTICATE is a refusal. A reply that began and
// was cut is a lost connection, as it is anywhere else in the login. A login
// has no response encoding: binary XML is asked for on a statement alone.
func TestACutDuringTheLoginIsARefusalOnlyOnTheFirstReadAfterAuthenticate(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reply, bytes int
		want         xmla.ErrorKind
	}{
		{"before the challenge", toNegotiate, 0, xmla.Connection},
		{"inside the challenge", toNegotiate, 40, xmla.Connection},
		{"before the verdict", toAuthenticate, 0, xmla.Refused},
		{"inside the verdict's header", toAuthenticate, 1, xmla.Connection},
		{"inside the verdict", toAuthenticate, 40, xmla.Connection},
		{"before the session", toBeginSession, 0, xmla.Connection},
		{"inside the session's frame", toBeginSession, 40, xmla.Connection},
	} {
		for how, cutWith := range cuts {
			t.Run(tc.name+", "+how, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				_, _, err := openCut(srv, tc.reply, tc.bytes, cutWith)
				wantKind(t, err, tc.want)
			})
		}
	}
}

// The statement's reply is cut at every few bytes: in a DIME header, in a
// frame's header, inside a frame, between frames, inside a compression block
// and between two, in the schema block, among the rows and after the last of
// them. It is read in both forms, since a compressed reply hands on nothing
// of a block until the whole of it has arrived: in one block, as three rows
// are by default, every cut but the last byte's is met before the schema.
func TestACutInsideAReplyIsALostConnectionWhereverItFalls(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for name, opts := range map[string]xmlatest.Options{
			// Blocks smaller than a row, and frames smaller than a block or a row.
			"compressed": {BlockBytes: 30, FrameBytes: 20, RecordBytes: 50},
			"plain":      {NoCompression: true, FrameBytes: 20, RecordBytes: 50},
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, opts)
				srv.Reply("good", threeRows())
				conn, whole, err := openCut(srv, 0, 0, nil)
				if err != nil {
					t.Fatal(err)
				}
				if _, _, err := as.failure(t, conn, "good"); err != nil {
					t.Fatal(err)
				}
				size := whole.got
				_ = conn.Close()
				if compressed := srv.Stats().CompressedReplies > 0; compressed != (name == "compressed") {
					t.Fatalf("the server compressed its replies: %v", compressed)
				}

				const step = 7 // prime to every size on the path
				var offsets []int
				for at := 0; at < size; at += step {
					offsets = append(offsets, at)
				}
				// The last byte is cut too, and is left out of what the counts
				// below must show: every row has been read by then.
				last := len(offsets)
				offsets = append(offsets, size-1)
				var fromQuery, fromRows, amongRows atomic.Int64
				// The group returns when its parallel parts have.
				t.Run("cuts", func(t *testing.T) {
					const parts = 4
					for how, cutWith := range cuts {
						for part := range parts {
							t.Run(fmt.Sprintf("%s, part %d", how, part+1), func(t *testing.T) {
								t.Parallel()
								for i := part; i < len(offsets); i += parts {
									rows, inQuery := cutInStatement(t, as, srv, offsets[i], cutWith)
									switch {
									case i == last:
									case inQuery:
										fromQuery.Add(1)
									default:
										fromRows.Add(1)
										if rows > 0 && rows < 3 {
											amongRows.Add(1)
										}
									}
								}
							})
						}
					}
				})
				if q, r, among := fromQuery.Load(), fromRows.Load(), amongRows.Load(); q == 0 || r == 0 || among == 0 {
					t.Errorf("%d cuts were met by Query and %d by Rows, %d of them with one or two of the three rows read; want some of each", q, r, among)
				} else {
					t.Logf("%d cuts were met by Query and %d by Rows, %d of them with one or two of the three rows read", q, r, among)
				}
			})
		}
	})
}

// cutInStatement cuts the reply to a connection's first statement, asked in
// the run's encoding, after at bytes and checks the error. It reports how many rows were read before it,
// and whether Query gave it, not Rows.
func cutInStatement(t *testing.T, as *encoding, srv *xmlatest.Server, at int, cutWith error) (rows int, fromQuery bool) {
	t.Helper()
	conn, _, err := openCut(srv, toFirstStatement, at, cutWith)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	// Not through as.failure: where a cut falls is each encoding's own, so
	// the two runs are not told the same.
	n := 0
	reply, err := as.send(context.Background(), conn, "good")
	if fromQuery = err != nil; !fromQuery {
		for reply.Next() {
			n++
		}
		err = reply.Err()
	}
	what := fmt.Sprintf("after %d bytes, %d rows read", at, n)
	var xe *xmla.Error
	if !errors.As(err, &xe) || xe.Kind != xmla.Connection || xe.Transient {
		t.Errorf("%s: %v, want a connection error", what, err)
	}
	if cutWith == reset && !errors.Is(err, syscall.ECONNRESET) {
		t.Errorf("%s: the error does not carry the reset: %v", what, err)
	}
	if _, err := as.send(context.Background(), conn, "good"); !errors.Is(err, xmla.ErrBroken) {
		t.Errorf("%s: the next Query gave %v, want ErrBroken", what, err)
	}
	return n, fromQuery
}

func TestACutBetweenResponsesIsALostConnection(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for how, cutWith := range cuts {
			t.Run(how, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.Reply("good", threeRows())
				conn, _, err := openCut(srv, toSecondStatement, 0, cutWith)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = conn.Close() }()
				if n, _, err := as.failure(t, conn, "good"); err != nil || n != 3 {
					t.Fatalf("the first statement read %d rows and gave %v", n, err)
				}
				_, err = as.send(context.Background(), conn, "good")
				wantKind(t, err, xmla.Connection)
				wantBroken(t, conn)
			})
		}
	})
}

// A server that goes away for real, with nothing injected.
func TestAServerThatGoesAwayBetweenResponsesIsALostConnection(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		conn := open(t, srv)
		srv.DropConnections()

		_, err := as.send(context.Background(), conn, "good")
		wantKind(t, err, xmla.Connection)
		wantBroken(t, conn)
	})
}
