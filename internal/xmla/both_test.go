package xmla_test

// The one helper through which a test of the text reader is also a test of
// the binary reader (the SSAS reader spec #581, Testing Decisions, "Without a
// server"). A test's body is written once and run once in each response
// encoding, against a fake that writes the same reply in both, and what the
// two runs were told is then compared: the rows read before a failure, and a
// failure's kind, code, message, column, row and words.
//
// A test that stays text only says so, with its reason, through textOnly:
// the binary run is then skipped by name, so `go test -v` lists every one.
// The reasons are the constants at the end of this file. The two that
// matter most: text that no server prints is sent by the fake as a string,
// which in a typed column is a type pair with no entry; and text that is not
// well formed has no binary twin, since binary XML has no name on an end, no
// reference and no quote to get wrong.
//
// Where the two readers refuse the same thing in words of their own, the
// test says so through ownWords or ownPlace, with the reason, and the rest
// is still compared.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// encoding is one run of a test's body: the response encoding its statements
// ask for, and what the run was told.
type encoding struct {
	asked xmla.Encoding
	run   string // the name of the subtest that is the run

	mu      sync.Mutex
	said    map[string][]outcome // by the subtest's name inside the run
	own     map[string]string    // the subtests whose words are the encoding's own, and why
	place   map[string]string    // those whose column and row are too, and why
	skipped []string             // the subtests the run left out
}

// outcome is how one read ended.
type outcome struct {
	what  string // the rows read, and the error's kind
	where string // the error's code, message, column and row
	words string // the error's text
}

// inBothEncodings runs the body once asking for text and once for binary
// XML, as the subtests text and binary, and fails unless the two runs were
// told the same.
func inBothEncodings(t *testing.T, body func(t *testing.T, as *encoding)) {
	t.Helper()
	runs := [2]*encoding{{asked: xmla.Text}, {asked: xmla.Binary}}
	for _, as := range runs {
		as.said, as.own, as.place = map[string][]outcome{}, map[string]string{}, map[string]string{}
		t.Run(as.asked.String(), func(t *testing.T) {
			as.run = t.Name()
			body(t, as)
		})
	}
	if t.Failed() {
		return
	}
	text, binary := runs[0], runs[1]
	for name, want := range text.said {
		if binary.left(name) {
			continue
		}
		got := binary.said[name]
		switch {
		case text.place[name] != "" || binary.place[name] != "":
			got, want = less(got, true), less(want, true)
		case text.own[name] != "" || binary.own[name] != "":
			got, want = less(got, false), less(want, false)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s%s: the text read was told\n%+v\nand the binary read\n%+v", t.Name(), name, want, got)
		}
	}
	for name := range binary.said {
		if _, ok := text.said[name]; !ok {
			t.Errorf("%s%s: the binary read was told %+v, and the text read nothing", t.Name(), name, binary.said[name])
		}
	}
}

// less is what was said without each error's words, and without its column
// and row too.
func less(said []outcome, place bool) []outcome {
	out := make([]outcome, len(said))
	for i, o := range said {
		out[i] = outcome{what: o.what, where: o.where}
		if place {
			out[i].where = ""
		}
	}
	return out
}

// within is a subtest's name inside the run.
func (e *encoding) within(t *testing.T) string { return strings.TrimPrefix(t.Name(), e.run) }

// left says whether the run left the named subtest out, or one around it.
func (e *encoding) left(name string) bool {
	for _, s := range e.skipped {
		if name == s || strings.HasPrefix(name, s+"/") {
			return true
		}
	}
	return false
}

// binary says whether the run asks for binary XML.
func (e *encoding) binary() bool { return e.asked == xmla.Binary }

// textOnly leaves the test out of the binary run, and says why.
func (e *encoding) textOnly(t *testing.T, why string) {
	t.Helper()
	if !e.binary() {
		return
	}
	e.mu.Lock()
	e.skipped = append(e.skipped, e.within(t))
	e.mu.Unlock()
	t.Skip("text only: " + why)
}

// ownWords says that the words of this test's failures are each encoding's
// own, and why: the rows read and the error's fields are still compared.
func (e *encoding) ownWords(t *testing.T, why string) {
	t.Helper()
	e.mu.Lock()
	e.own[e.within(t)] = why
	e.mu.Unlock()
}

// ownPlace says that a failure of this test names a cell in one encoding and
// not in the other, and why: the rows read and the error's kind are still
// compared.
func (e *encoding) ownPlace(t *testing.T, why string) {
	t.Helper()
	e.mu.Lock()
	e.place[e.within(t)] = why
	e.mu.Unlock()
}

// told keeps how a read ended, for the comparison of the two runs, and
// returns the error. A lost connection is compared by its kind alone: its
// words name a port, and where the socket was when it went.
func (e *encoding) told(t *testing.T, rows int, err error) error {
	t.Helper()
	o := outcome{what: fmt.Sprintf("%d rows, then ", rows)}
	var xe *xmla.Error
	switch {
	case err == nil:
		o.what += "the end"
	case !errors.As(err, &xe):
		o.what += fmt.Sprintf("an error of no kind, cancelled: %t, past its deadline: %t",
			errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded))
	case xe.Kind == xmla.Connection:
		o.what += fmt.Sprintf("a connection error, transient: %t", xe.Transient)
	default:
		o.what += fmt.Sprintf("a %v error, transient: %t", xe.Kind, xe.Transient)
		o.where = fmt.Sprintf("code %q, message %q, column %q, row %d", xe.Code, xe.Message, xe.Column, xe.Row)
		o.words = err.Error()
	}
	name := e.within(t)
	e.mu.Lock()
	e.said[name] = append(e.said[name], o)
	e.mu.Unlock()
	return err
}

// send sends a statement on the connection, asking for the run's encoding.
func (e *encoding) send(ctx context.Context, conn *xmla.Conn, statement string) (*xmla.Rows, error) {
	return conn.QueryAs(ctx, statement, e.asked)
}

// query opens a connection to a fake that answers one statement with the
// document, and sends that statement.
func (e *encoding) query(t *testing.T, document string) (*xmla.Rows, error) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE t", document)
	rows, err := e.send(context.Background(), open(t, srv), "EVALUATE t")
	if err != nil {
		_ = e.told(t, 0, err)
	}
	return rows, err
}

func (e *encoding) mustQuery(t *testing.T, document string) *xmla.Rows {
	t.Helper()
	rows, err := e.query(t, document)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	return rows
}

// failure sends a statement and reads its rows to their end. It returns the
// rows read and the error, whichever of Query and Rows.Err gave it.
func (e *encoding) failure(t *testing.T, conn *xmla.Conn, statement string) (read int, fromQuery bool, err error) {
	t.Helper()
	rows, err := e.send(context.Background(), conn, statement)
	if err != nil {
		return 0, true, e.told(t, 0, err)
	}
	read, err = e.toTheEnd(t, rows)
	return read, false, err
}

// toTheEnd reads rows to their end, and returns how many there were and the
// error that ended them.
func (e *encoding) toTheEnd(t *testing.T, rows *xmla.Rows) (read int, err error) {
	t.Helper()
	for rows.Next() {
		read++
	}
	return read, e.told(t, read, rows.Err())
}

// printed is the value of an undeclared column's cell as the run hands it
// on: with the text it was printed as from a text reply, and without it from
// binary XML, which does not carry it.
func (e *encoding) printed(v xmla.Value, text string) xmla.Value {
	if !e.binary() {
		v.Text = text
	}
	return v
}

// wantUsable fails unless the connection still answers a good statement.
func (e *encoding) wantUsable(t *testing.T, srv *xmlatest.Server, conn *xmla.Conn) {
	t.Helper()
	srv.Reply("good", threeRows())
	if n, _, err := e.failure(t, conn, "good"); err != nil || n != 3 {
		t.Errorf("the next statement read %d rows and gave %v, want 3 and no error", n, err)
	}
	if got := srv.Stats().Connections; got != 1 {
		t.Errorf("the client opened %d connections, want 1", got)
	}
}

// inBoth reads one statement's reply as text and as binary XML, from a fake
// that answers with the document, written again as binary XML as o says,
// and returns what each read gave: the columns, the rows, and the error that
// ended the read.
type readOf struct {
	columns []xmla.Column
	rows    [][]xmla.Value
	err     error
}

func readAs(t *testing.T, srv *xmlatest.Server, as xmla.Encoding) readOf {
	t.Helper()
	rows, err := open(t, srv).QueryAs(context.Background(), "EVALUATE t", as)
	if err != nil {
		return readOf{err: err}
	}
	got := readOf{columns: rows.Columns()}
	for rows.Next() {
		got.rows = append(got.rows, append([]xmla.Value(nil), rows.Row()...))
	}
	got.err = rows.Err()
	return got
}

func inBoth(t *testing.T, document string, o xmlatest.BinaryOptions) (text, binary readOf) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{BinaryReplies: o})
	srv.Reply("EVALUATE t", document)
	return readAs(t, srv, xmla.Text), readAs(t, srv, xmla.Binary)
}

// unprinted is a row as the binary reader hands it on where the text reader
// handed on the given one: the same, but for the printed text of a cell of
// an undeclared column, which binary XML does not carry.
func unprinted(rows [][]xmla.Value) [][]xmla.Value {
	out := make([][]xmla.Value, len(rows))
	for i, row := range rows {
		out[i] = append([]xmla.Value(nil), row...)
		for j := range out[i] {
			out[i][j].Text = ""
		}
	}
	return out
}

// sameRead fails unless the binary read gave what the text read gave: the
// columns, every value by kind and value, and the same failure or none.
func sameRead(t *testing.T, text, binary readOf) {
	t.Helper()
	if !reflect.DeepEqual(binary.columns, text.columns) {
		t.Errorf("the columns read from binary XML are\n%+v\nand from text\n%+v", binary.columns, text.columns)
	}
	if (text.err == nil) != (binary.err == nil) || text.err != nil && text.err.Error() != binary.err.Error() {
		t.Fatalf("the text read ended with %v, and the binary read with %v", text.err, binary.err)
	}
	wantRows(t, binary.rows, unprinted(text.rows))
}

// The two reasons a test stays text only.
const (
	// notWellFormed: binary XML has no name on an end, no reference, no
	// quote and no declared encoding to get wrong, so the fake can write no
	// such reply.
	notWellFormed = "text that is not well formed has no binary twin"
	// neverPrinted: the fake sends a cell whose text its type cannot hold as
	// a string, which in a typed column is a type pair with no entry.
	neverPrinted = "text that no server prints is sent as a string in binary XML, and is then a type pair with no entry"
)

// readByTheParser is why the words of a reply that ends before its rows, or
// inside a server's error, are each encoding's own: the head of a text reply
// and an error in one are read by encoding/xml, which has its own words for
// a document that ends, and the binary reader has the words of a cut among
// the rows there too. Both are Response errors.
const readByTheParser = "the head of a text reply, and a server's error in one, are read by encoding/xml, which has its own words for a document that ends"

// Two more, narrower reasons.
const (
	// neverSent: a type no statement's reply was seen to carry in binary
	// XML is sent by the fake as a string, and an undeclared cell that is a
	// string is read as one.
	neverSent = "a type no reply was seen to carry in binary XML is sent as a string, and is read as one"
	// untilPrinted: a typed value in a column declared a string is a type
	// pair with no entry until the printing of #598.
	untilPrinted = "a typed value in a column declared a string is refused from binary XML until #598 prints it"
)

// afterTheRows is why the words for what stands among the rows, or after
// the document, are each encoding's own: the binary reader names what it
// met, an element or a value, as what follows the rows, and the text reader
// has words for text between elements and for a reply that carries on.
const afterTheRows = "what stands among the rows or after the document is named by each reader in its own words"

// The helper's own test: the run named binary is answered in binary XML
// and the run named text in text, so a test that passes in both has read
// both.
func TestTheHelperReadsEachEncodingsReply(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		var types []string
		xmla.SeeReplies(t, func(_ *xmla.Conn, activity xmla.Activity, contentType string) {
			if activity == xmla.ActivityStatement {
				types = append(types, contentType)
			}
		})
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE t", smallRowset)
		conn := open(t, srv)
		wantRows(t, readAll(t, as.mustQuery(t, smallRowset)), smallRowsetRead)
		if n, _, err := as.failure(t, conn, "EVALUATE t"); n != 3 || err != nil {
			t.Fatalf("read %d rows and %v", n, err)
		}
		as.wantUsable(t, srv, conn)
		want := "application/xml+xpress"
		if as.binary() {
			want = "application/sx+xpress"
		}
		if !reflect.DeepEqual(types, []string{want, want, want}) {
			t.Errorf("the replies came as %q, want three of %q", types, want)
		}
	})
}
