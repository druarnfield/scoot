package xmla_test

// What the client asks a reply to come as, and that it reads each reply as
// what its TYPE says (the SSAS reader spec #581, section 3).

import (
	"context"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	// The two bits of a record's OPTIONS that ask for a reply's form
	// ([MS-SSAS] 2.1.1).
	asksBinary     = 0x08
	asksCompressed = 0x10
)

// smallRowset is a small rowset of declared columns, with a null and an empty
// string in it.
var smallRowset = func() string {
	fields := []xmlatest.Field{{Name: "t[n]", Type: "xsd:long"}, {Name: "t[s]", Type: "xsd:string"}}
	return xmlatest.Rowset(fields,
		cells(fields, "1", "one"),
		"<"+xmlatest.ElementName("t[s]")+"/>",
		cells(fields, "3", "trois"))
}()

var smallRowsetRead = [][]xmla.Value{
	{integer(1), text("one")},
	{null, text("")},
	{integer(3), text("trois")},
}

// queryAs opens a connection to a fake that answers one statement with the
// document, and sends that statement, asking for the response encoding.
func queryAs(t *testing.T, o xmlatest.Options, document string, as xmla.Encoding) (*xmlatest.Server, *xmla.Rows) {
	t.Helper()
	srv := xmlatest.Start(t, o)
	srv.Reply("EVALUATE t", document)
	rows, err := open(t, srv).QueryAs(context.Background(), "EVALUATE t", as)
	if err != nil {
		t.Fatalf("QueryAs: %v", err)
	}
	return srv, rows
}

// Binary XML is asked for on the message that carries a statement and on no
// other: not on the login's two, not on the one that begins the session, not
// on the one that ends it. And never without compression.
func TestBinaryXMLIsAskedForOnlyOnAStatementAndNeverWithoutCompression(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE t", smallRowset)
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatal(err)
	}
	for _, as := range []xmla.Encoding{xmla.Binary, xmla.Text, xmla.Binary} {
		rows, err := conn.QueryAs(context.Background(), "EVALUATE t", as)
		if err != nil {
			t.Fatalf("QueryAs: %v", err)
		}
		wantRows(t, readAll(t, rows), smallRowsetRead)
	}
	// Query, with no encoding named, asks for text.
	rows, err := conn.Query(context.Background(), "EVALUATE t")
	if err != nil {
		t.Fatal(err)
	}
	wantRows(t, readAll(t, rows), smallRowsetRead)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	srv.AwaitDisconnect(t)

	var asked []byte
	for _, r := range srv.Requests() {
		asked = append(asked, r.Options&(asksBinary|asksCompressed))
	}
	both := byte(asksBinary | asksCompressed)
	want := []byte{
		asksCompressed, asksCompressed, // the login
		asksCompressed,             // BeginSession
		both, asksCompressed, both, // the three statements
		asksCompressed, // Query
		asksCompressed, // EndSession
	}
	if !reflect.DeepEqual(asked, want) {
		t.Errorf("the records asked for % x, want % x", asked, want)
	}
}

// A reply is read as what its TYPE says, whatever was asked: a server with
// binary XML switched off answers in text, one with compression switched off
// in plain binary XML, and one with both in plain text.
func TestAReplyIsReadAsWhatItsTypeSays(t *testing.T) {
	for what, c := range map[string]struct {
		o    xmlatest.Options
		as   xmla.Encoding
		want string
	}{
		"binary asked of a whole server":                      {xmlatest.Options{}, xmla.Binary, "application/sx+xpress"},
		"text asked of a whole server":                        {xmlatest.Options{}, xmla.Text, "application/xml+xpress"},
		"binary asked of a server with binary switched off":   {xmlatest.Options{NoBinaryXML: true}, xmla.Binary, "application/xml+xpress"},
		"binary asked of a server with compression off":       {xmlatest.Options{NoCompression: true}, xmla.Binary, "application/sx"},
		"binary asked of a server with both switched off":     {xmlatest.Options{NoCompression: true, NoBinaryXML: true}, xmla.Binary, "text/xml"},
		"text asked of a server with binary XML switched off": {xmlatest.Options{NoBinaryXML: true}, xmla.Text, "application/xml+xpress"},
	} {
		t.Run(what, func(t *testing.T) {
			var types []string
			xmla.SeeReplies(t, func(_ *xmla.Conn, activity xmla.Activity, contentType string) {
				if activity == xmla.ActivityStatement {
					types = append(types, contentType)
				}
			})
			_, rows := queryAs(t, c.o, smallRowset, c.as)
			if got, want := rows.Columns(), []xmla.Column{
				{Name: "t[n]", Type: xmla.Int, XSDType: "xsd:long"},
				{Name: "t[s]", Type: xmla.String, XSDType: "xsd:string"},
			}; !reflect.DeepEqual(got, want) {
				t.Errorf("the columns are %+v, want %+v", got, want)
			}
			wantRows(t, readAll(t, rows), smallRowsetRead)
			if !reflect.DeepEqual(types, []string{c.want}) {
				t.Errorf("the statement's reply came as %q, want %q", types, c.want)
			}
		})
	}
}
