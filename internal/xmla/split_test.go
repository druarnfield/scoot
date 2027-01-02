package xmla_test

// A statement's response cut at every boundary of every layer, cut short, and
// damaged (spec #123, section 4).
//
// Ported from test/cpp/test_client.cpp of druarnfield/xmla-extension,
// Apache-2.0, translated to Go: the split-at-every-byte tests, over the fake
// server's real seal.

import (
	"context"
	"fmt"
	"io"
	"net"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// shortReads gives at most n bytes a read. The kernel joins small writes, so
// the client's side of the socket is where a TCP split is certain.
type shortReads struct {
	net.Conn
	n *int // 0 is no limit
}

func (s shortReads) Read(p []byte) (int, error) {
	if *s.n > 0 && len(p) > *s.n {
		p = p[:*s.n]
	}
	return s.Conn.Read(p)
}

// openShort opens a connection whose reads are limited to *n bytes.
func openShort(t *testing.T, srv *xmlatest.Server, n *int) *xmla.Conn {
	t.Helper()
	cfg := config(srv)
	cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		return shortReads{nc, n}, err
	}
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// shortRowset has a typed schema, references, a character of four bytes, an
// empty element, a null and a missing cell, and little else: it is read once
// for every byte it holds, at every layer.
const shortRowset = `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body>` +
	`<ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return>` +
	`<root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
	`<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:sql="urn:schemas-microsoft-com:xml-sql"><xsd:complexType name="row"><xsd:sequence>` +
	`<xsd:element sql:field="t[n]" name="n" type="xsd:long"/><xsd:element sql:field="t[s]" name="s" type="xsd:string"/>` +
	`</xsd:sequence></xsd:complexType></xsd:schema>` +
	"<row><n>1</n><s>Sales &amp; Ops &#x1F600;</s></row>\n" +
	`<row><n xsi:nil="true"/><s></s></row><row><n>-3</n></row>` +
	`</root></return></ExecuteResponse></Body></Envelope>`

func TestARowsetReadsTheSameSplitAtEveryByte(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		const statement = "EVALUATE t"
		document := shortRowset
		reference := as.mustQuery(t, document)
		wantColumns := reference.Columns()
		want := [][]xmla.Value{
			{integer(1), text("Sales & Ops \U0001F600")},
			{null, text("")},
			{integer(-3), null},
		}
		wantRows(t, readAll(t, reference), want)

		// A size of n puts the layer's first boundary after byte n, and the
		// sizes run past the sealed reply's whole length, so every byte is a
		// boundary once.
		layers := map[string]func(n int) (xmlatest.Split, int){
			"sealed frames": func(n int) (xmlatest.Split, int) { return xmlatest.Split{FrameBytes: n}, 0 },
			"DIME records":  func(n int) (xmlatest.Split, int) { return xmlatest.Split{RecordBytes: n}, 0 },
			"TCP reads":     func(n int) (xmlatest.Split, int) { return xmlatest.Split{}, n },
			"all three":     func(n int) (xmlatest.Split, int) { return xmlatest.Split{FrameBytes: n, RecordBytes: n + 1}, n + 2 },
		}
		// In both forms. Of a compressed reply the splits fall in its blocks,
		// and the reader of the text gets each block whole; of a plain one they
		// fall in the text itself, in a reference and in the character of four
		// bytes.
		for form, opts := range forms {
			for layer, split := range layers {
				t.Run(form+", "+layer, func(t *testing.T) {
					t.Parallel()
					srv := xmlatest.Start(t, opts)
					srv.Reply(statement, document)
					readSize := 0
					conn := openShort(t, srv, &readSize)
					for n := 1; n <= len(document)+64; n++ {
						var s xmlatest.Split
						s, readSize = split(n)
						srv.SetSplit(s)
						rows, err := as.send(context.Background(), conn, statement)
						if err != nil {
							t.Fatalf("at size %d: Query: %v", n, err)
						}
						if got := rows.Columns(); !reflect.DeepEqual(got, wantColumns) {
							t.Fatalf("at size %d the columns are %+v", n, got)
						}
						wantRows(t, readAll(t, rows), want)
						if t.Failed() {
							t.Fatalf("at size %d", n)
						}
					}
					wantReplyForm(t, srv, form)
				})
			}
		}
	})
}

func TestTheThreeSplitsComposeOverManyRows(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		const n = 400
		document := bigRowset(n)
		for _, tc := range []struct {
			split xmlatest.Split
			read  int
		}{
			{xmlatest.Split{FrameBytes: 80, RecordBytes: 300}, 32},
			{xmlatest.Split{FrameBytes: 512, RecordBytes: 200}, 37},
			{xmlatest.Split{FrameBytes: 64, RecordBytes: 128, WriteBytes: 1000}, 17},
		} {
			t.Run(fmt.Sprintf("%+v read %d", tc.split, tc.read), func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.SetSplit(tc.split)
				srv.Reply("EVALUATE t", document)
				conn := openShort(t, srv, &tc.read)
				// Twice: the first reply must leave the connection at the start
				// of the second.
				for range 2 {
					rows, err := as.send(context.Background(), conn, "EVALUATE t")
					if err != nil {
						t.Fatalf("Query: %v", err)
					}
					checkBigRowset(t, rows, n)
				}
			})
		}
	})
}

// failingRows reads the rows of a reply, asked in the run's encoding, that
// fails somewhere, in Query or after it, and returns the error.
func failingRows(t *testing.T, as *encoding, conn *xmla.Conn) (n int, err error) {
	t.Helper()
	rows, err := as.send(context.Background(), conn, "EVALUATE t")
	if err == nil {
		for rows.Next() {
			n++
		}
		err = rows.Err()
	}
	if err == nil {
		t.Fatalf("the rows ended cleanly after %d", n)
	}
	if _, again := as.send(context.Background(), conn, "EVALUATE t"); again != xmla.ErrBroken {
		t.Errorf("Query on the connection after the failure gave %v, want ErrBroken", again)
	}
	return n, err
}

func TestADamagedFrameOfAReplyIsAResponseError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for name, damage := range map[string]xmlatest.Damage{
			"the token does not match":       xmlatest.DamageToken,
			"the data does not match":        xmlatest.DamageData,
			"the message ends in the header": xmlatest.CutHeader,
			"the message ends in the data":   xmlatest.CutData,
			"the message ends in the token":  xmlatest.CutToken,
		} {
			for _, frame := range []int{1, 100} {
				for _, record := range []int{0, 333} {
					t.Run(fmt.Sprintf("%s, frame %d, records of %d", name, frame, record), func(t *testing.T) {
						// The reply is compressed, in blocks of several frames
						// each, so that the hundredth frame is well inside it
						// and whole blocks come before.
						srv := xmlatest.Start(t, xmlatest.Options{
							BlockBytes: 1000, FrameBytes: 100, RecordBytes: record, ReplyDamage: damage, DamagedFrame: frame,
						})
						srv.Reply("EVALUATE t", bigRowset(2_000))

						n, err := failingRows(t, as, open(t, srv))
						wantKind(t, err, xmla.Response)
						if frame > 1 && n == 0 {
							t.Error("no row of the frames before the damaged one was read")
						}
					})
				}
			}
		}
	})
}

// eofConn ends the stream after a number of bytes, as a server that went
// away inside a message would.
type eofConn struct {
	net.Conn
	left *int // negative is no limit
}

func (c eofConn) Read(p []byte) (int, error) {
	if *c.left < 0 {
		return c.Conn.Read(p)
	}
	if *c.left == 0 {
		return 0, io.EOF
	}
	n, err := c.Conn.Read(p[:min(len(p), *c.left)])
	*c.left -= n
	return n, err
}

// The message's own end is the server's doing; the socket's is not. The
// offsets are the same in both encodings and fall inside both replies: the
// reply is some 21,900 bytes on the wire as text and some 16,200 as binary
// XML. The deepest is many frames and records in, after rows were handed
// on, which the test asserts; if a reply shrinks below it, the read ends
// cleanly and the test fails aloud.
func TestASocketThatClosesInsideAFrameIsAConnectionError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 1000, RecordBytes: 1500})
		srv.Reply("EVALUATE t", bigRowset(2_000))
		const deepest = 14_000
		for _, after := range []int{0, 1, 11, 30, 900, 1530, deepest} {
			t.Run(fmt.Sprint(after), func(t *testing.T) {
				left := -1
				cfg := config(srv)
				cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
					nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
					return eofConn{nc, &left}, err
				}
				conn, err := xmla.Open(context.Background(), cfg)
				if err != nil {
					t.Fatalf("Open: %v", err)
				}
				defer func() { _ = conn.Close() }()
				left = after

				n, err := failingRows(t, as, conn)
				wantKind(t, err, xmla.Connection)
				if after == deepest && n == 0 {
					t.Errorf("no row was read before the cut after %d bytes", after)
				}
			})
		}
	})
}
