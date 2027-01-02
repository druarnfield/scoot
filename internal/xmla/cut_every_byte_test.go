package xmla_test

// A reply that ends too soon, at every byte of it, in both encodings (the
// SSAS reader spec #581, section 5, and ticket #593): the message ends and
// the socket stays open, so what is cut is the document and not the
// connection. The sockets that are cut are in cut_test.go.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// A reply cut at any byte, its head included, fails as a cut, and is never
// a shorter result: the read ends with a Response error whatever was read
// before it, among the rows in the same words from both encodings, and the
// connection is broken. It is so however the reply is split into frames and
// records, since a cut that falls on a frame's edge is still inside the
// document.
func TestAReplyCutAtAnyByteIsACutAndNeverAShorterResult(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		// A small reply, since each cut is a login: three rows, one of them
		// with a null and an empty string, and one with a cell left out.
		whole := []byte(shortRowset)
		if as.binary() {
			whole = binaryOf(t, shortRowset)
		}
		for how, c := range map[string]struct {
			opts xmlatest.Options
			step int
		}{
			"whole": {xmlatest.Options{}, 1},
			// A cut is a login, so the split reply is cut at every third
			// byte: 3, 7 and 5 are prime to each other, so the cuts fall on a
			// frame's edge, on a record's, and at every place inside both.
			"split": {xmlatest.Options{FrameBytes: 7, RecordBytes: 5}, 3},
		} {
			t.Run(how, func(t *testing.T) {
				var inQuery, amongRows atomic.Int64
				t.Run("cuts", func(t *testing.T) {
					const parts = 8
					for part := range parts {
						t.Run(fmt.Sprintf("part %d", part+1), func(t *testing.T) {
							t.Parallel()
							// A server to a part: a reply is set for the one
							// statement each time.
							srv := xmlatest.Start(t, c.opts)
							for cut := part * c.step; cut < len(whole); cut += parts * c.step {
								rows, fromQuery := cutDocument(t, as, srv, whole[:cut])
								switch {
								case fromQuery:
									inQuery.Add(1)
								case rows > 0 && rows < 3:
									amongRows.Add(1)
								}
							}
						})
					}
				})
				if q, among := inQuery.Load(), amongRows.Load(); q == 0 || among == 0 {
					t.Errorf("%d cuts were met by Query, and %d after one or two of the three rows; want some of each", q, among)
				}
			})
		}
	})
}

// cutDocument reads a statement that is answered with the start of a
// document and checks that the read fails as a cut. It reports how many
// rows were read before it, and whether Query gave the error, not Rows.
func cutDocument(t *testing.T, as *encoding, srv *xmlatest.Server, start []byte) (read int, fromQuery bool) {
	t.Helper()
	if as.binary() {
		srv.ReplyInBinary("EVALUATE t", "", start)
	} else {
		srv.Reply("EVALUATE t", string(start))
	}
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	// Not through as.failure: the two encodings' replies are of two lengths,
	// so the two runs are not told the same.
	rows, err := as.send(context.Background(), conn, "EVALUATE t")
	if fromQuery = err != nil; !fromQuery {
		for rows.Next() {
			read++
		}
		err = rows.Err()
	}
	what := fmt.Sprintf("cut after %d bytes, %d rows read", len(start), read)
	var xe *xmla.Error
	switch {
	case err == nil:
		t.Fatalf("%s: the read ended cleanly: a shorter result", what)
	case !errors.As(err, &xe) || xe.Kind != xmla.Response || xe.Transient:
		t.Fatalf("%s: %v, want a Response error that is not transient", what, err)
	case !fromQuery && !strings.Contains(err.Error(), "the reply ends before its document is closed, after row "):
		t.Errorf("%s: the error among the rows is not a cut's: %v", what, err)
	}
	if _, err := as.send(context.Background(), conn, "EVALUATE t"); !errors.Is(err, xmla.ErrBroken) {
		t.Errorf("%s: the next statement gave %v, want ErrBroken", what, err)
	}
	return read, fromQuery
}

// A server's error that is cut is a cut, or the whole error: never a part
// of one, and never a clean end. The reply is cut at every byte from where
// its error begins, in both encodings: a fault in place of the rowset, an
// error after rows have begun, and an error in a cell. Once the error has
// arrived whole it stands, with its code and its words, and the connection
// is broken, since the reply was not read to its end.
func TestAServersErrorCutAtAnyByteIsACutOrTheWholeError(t *testing.T) {
	const code, message = "0xC13A0162", "Query (1, 74) boom & bust at the end"
	boom := xmlatest.Error{Code: 0xC13A0162, Description: message}
	inCell := `<Error xmlns="urn:schemas-microsoft-com:xml-analysis:exception"><ErrorCode>3241804130</ErrorCode>` +
		`<Description>Query (1, 74) boom &amp; bust at the end</Description></Error>`
	for what, c := range map[string]struct {
		document string
		from     string // where the error begins
	}{
		"a fault in place of the rowset": {xmlatest.Fault(boom), "<soap:Fault"},
		"an error after rows have begun": {xmlatest.AfterRows(shortRowset, xmlatest.Exception(boom)), "<Exception"},
		"an error in a cell":             {strings.Replace(shortRowset, "<n>-3</n>", "<n>"+inCell+"</n>", 1), "<Error"},
	} {
		t.Run(what, func(t *testing.T) {
			inBothEncodings(t, func(t *testing.T, as *encoding) {
				at := strings.Index(c.document, c.from)
				if at < 0 {
					t.Fatalf("the document holds no %s", c.from)
				}
				whole, from := []byte(c.document), at
				if as.binary() {
					// What the writer has written when the error begins.
					whole, from = binaryOf(t, c.document), len(binaryOf(t, c.document[:at]))
				}
				var cut, stood atomic.Int64
				t.Run("cuts", func(t *testing.T) {
					const parts = 8
					for part := range parts {
						t.Run(fmt.Sprintf("part %d", part+1), func(t *testing.T) {
							t.Parallel()
							srv := xmlatest.Start(t, xmlatest.Options{})
							for n := from + part; n < len(whole); n += parts {
								if as.binary() {
									srv.ReplyInBinary("EVALUATE t", "", whole[:n])
								} else {
									srv.Reply("EVALUATE t", string(whole[:n]))
								}
								conn, err := xmla.Open(context.Background(), config(srv))
								if err != nil {
									t.Fatal(err)
								}
								rows, err := as.send(context.Background(), conn, "EVALUATE t")
								if err == nil {
									for rows.Next() {
									}
									err = rows.Err()
								}
								var xe *xmla.Error
								switch {
								case !errors.As(err, &xe):
									t.Fatalf("cut after %d bytes of %d: the read ended with %v", n, len(whole), err)
								case xe.Kind == xmla.Response:
									cut.Add(1)
								case xe.Kind == xmla.Statement && xe.Code == code && xe.Message == message:
									stood.Add(1)
								default:
									t.Fatalf("cut after %d bytes of %d: %+v is neither a cut nor the whole error", n, len(whole), xe)
								}
								if _, err := as.send(context.Background(), conn, "EVALUATE t"); !errors.Is(err, xmla.ErrBroken) {
									t.Errorf("cut after %d bytes: the next statement gave %v, want ErrBroken", n, err)
								}
								_ = conn.Close()
							}
						})
					}
				})
				if c, s := cut.Load(), stood.Load(); c == 0 || s == 0 {
					t.Errorf("%d cuts were a cut and %d left the whole error; want some of each", c, s)
				} else {
					t.Logf("%d cuts were a cut and %d left the whole error", c, s)
				}
			})
		})
	}
}
