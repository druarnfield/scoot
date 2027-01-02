package xmla_test

// A reply that ends too soon, at every byte of it, in both encodings (the
// SSAS reader spec #581, section 5, and ticket #593): the message ends and
// the socket stays open, so what is cut is the document and not the
// connection. The sockets that are cut are in cut_test.go.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// A reply that ends too soon is never a shorter result. The message is
// ended normally and the socket stays open: the reply is the document's
// first n bytes, framed whole, for every n from 0 to its length less one,
// its head included. Wherever it is cut, in both encodings, the read ends
// with a Response error that is not transient, in the words of a cut and
// never of a refusal; the rows handed on before it are the reply's first
// rows; and the connection is broken. Among the rows the words are the text
// reader's in both: "the reply ends before its document is closed".
//
// It is so however the reply is split: with frames of 7 bytes and records of
// 5, where the end falls against a piece's edge changes with every byte, so
// the split reply is cut at every byte too.
//
// The reply is the small rowset of the split test: a typed schema block, a
// null, an empty string, a missing cell, and a character beyond the BMP,
// which is a surrogate pair in binary XML, so a cut between its halves must
// be a cut. It is written by hand and not in the recorded form; replies in
// the form a server sent are cut at every byte in the decoder's own test
// (binxml, TestTheReaderReadsRealRepliesCutAtEveryByte).
func TestAReplyCutAtAnyByteIsACutAndNeverAShorterResult(t *testing.T) {
	want := [][]xmla.Value{
		{integer(1), text("Sales & Ops \U0001F600")},
		{null, text("")},
		{integer(-3), null},
	}
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		whole := []byte(shortRowset)
		// Where the first element begins: before it a binary reply holds
		// no element at all.
		firstElement := strings.Index(shortRowset, "<")
		if as.binary() {
			whole = binaryOf(t, shortRowset)
			firstElement = bytes.IndexByte(whole, 0xF8)
		}
		for how, opts := range map[string]xmlatest.Options{
			"whole": {},
			"split": {FrameBytes: 7, RecordBytes: 5},
		} {
			t.Run(how, func(t *testing.T) {
				// The reply that is not cut reads to all its rows, so the
				// test does not pass on a reply that always fails.
				srv := xmlatest.Start(t, opts)
				setReply(as, srv, whole)
				if got := as.readFrom(t, srv); got.err != nil {
					t.Fatalf("the whole reply: %v", got.err)
				} else {
					wantRows(t, got.rows, want)
				}

				var made, inQuery, inRows, amongRows, asBinary, compressed atomic.Int64
				t.Run("cuts", func(t *testing.T) {
					const parts = 8
					for part := range parts {
						t.Run(fmt.Sprintf("part %d", part+1), func(t *testing.T) {
							t.Parallel()
							// A server to a part: a reply is set for the one
							// statement each time.
							srv := xmlatest.Start(t, opts)
							for cut := part; cut < len(whole); cut += parts {
								setReply(as, srv, whole[:cut])
								rows, fromQuery := cutDocument(t, as, srv, cut, firstElement)
								wantRows(t, rows, want[:len(rows)])
								made.Add(1)
								switch {
								case fromQuery:
									inQuery.Add(1)
								default:
									inRows.Add(1)
									if len(rows) > 0 && len(rows) < len(want) {
										amongRows.Add(1)
									}
								}
							}
							stats := srv.Stats()
							asBinary.Add(int64(stats.BinaryReplies))
							// All but the three replies of each login.
							compressed.Add(int64(stats.CompressedReplies))
						})
					}
				})
				if got := made.Load(); got != int64(len(whole)) {
					t.Errorf("%d cuts were made of a reply of %d bytes; want one at every byte", got, len(whole))
				}
				if q, r, among := inQuery.Load(), inRows.Load(), amongRows.Load(); q == 0 || r == 0 || among == 0 {
					t.Errorf("%d cuts were met by Query and %d by Rows, %d of them after one or two of the three rows; want some of each", q, r, among)
				} else {
					t.Logf("%d bytes: %d cuts were met by Query and %d by Rows, %d of them after one or two of the three rows", len(whole), q, r, among)
				}
				// Each cut reply went out as what was asked, compressed.
				wantBinary := int64(0)
				if as.binary() {
					wantBinary = made.Load()
				}
				if got := asBinary.Load(); got != wantBinary {
					t.Errorf("%d replies went out as binary XML, want %d", got, wantBinary)
				}
				if got := compressed.Load(); got < made.Load() {
					t.Errorf("%d replies went out compressed, want the %d that were cut at least", got, made.Load())
				}
			})
		}
	})
}

// setReply makes the fake answer EVALUATE t with the bytes: a text reply,
// or a binary XML reply as it is, by the run's encoding.
func setReply(as *encoding, srv *xmlatest.Server, reply []byte) {
	if as.binary() {
		srv.ReplyInBinary("EVALUATE t", "", reply)
		return
	}
	srv.Reply("EVALUATE t", string(reply))
}

// The words a cut may have. Among the rows they are one sentence in both
// encodings. Before the rows a binary reply has that sentence too, or says
// that it holds no rowset where no element had begun; a text reply's head
// is read by encoding/xml, which has words of its own for a document that
// ends. These are pinned, so that neither reader's words drift unseen.
const (
	cutWords      = "the reply ends before its document is closed, after row "
	noRowsetWords = "xmla: the server's reply holds no rowset"
	parserWords   = "xmla: the server's XML does not parse: XML syntax error on line 1: unexpected EOF"
	refusalWords  = "the server's binary XML is not read"
)

// cutDocument reads the statement, which the fake answers with the first
// cut bytes of a document, and checks that the read fails as a cut. It
// returns the rows read before the failure, and whether Query gave the
// error, not Rows.
func cutDocument(t *testing.T, as *encoding, srv *xmlatest.Server, cut, firstElement int) (read [][]xmla.Value, fromQuery bool) {
	t.Helper()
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
			read = append(read, append([]xmla.Value(nil), rows.Row()...))
		}
		err = rows.Err()
	}
	what := fmt.Sprintf("cut after %d bytes, %d rows read", cut, len(read))
	var xe *xmla.Error
	switch {
	case err == nil:
		t.Fatalf("%s: the read ended cleanly: a shorter result", what)
	case !errors.As(err, &xe) || xe.Kind != xmla.Response || xe.Transient:
		t.Fatalf("%s: %v, want a Response error that is not transient", what, err)
	}
	words := err.Error()
	switch {
	case strings.Contains(words, refusalWords):
		t.Errorf("%s: a cut was read as a refusal: %v", what, err)
	case !fromQuery || as.binary() && words != noRowsetWords:
		if !strings.Contains(words, cutWords) {
			t.Errorf("%s: the error is not a cut's: %v", what, err)
		}
	case as.binary():
		// No rowset: only where no element had begun.
		if cut > firstElement {
			t.Errorf("%s: the reply holds an element, and the error says it holds no rowset", what)
		}
	case words != noRowsetWords && words != parserWords && !strings.Contains(words, cutWords):
		t.Errorf("%s: the error before the rows is not a cut's: %v", what, err)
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
