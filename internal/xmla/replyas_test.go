package xmla_test

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// Rows says what its reply came as, which is not always what was asked: a
// server with binary XML switched off answers in text.
func TestRowsSayWhetherTheirReplyCameAsBinaryXML(t *testing.T) {
	for name, tc := range map[string]struct {
		server xmlatest.Options
		asked  xmla.Encoding
		want   bool
	}{
		"asked as text":                       {xmlatest.Options{}, xmla.Text, false},
		"asked as binary":                     {xmlatest.Options{}, xmla.Binary, true},
		"asked as binary of a server without": {xmlatest.Options{NoBinaryXML: true}, xmla.Binary, false},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, tc.server)
			srv.Reply("EVALUATE t", oneCellOf("xsd:long", "7"))
			rows, err := open(t, srv).QueryAs(context.Background(), "EVALUATE t", tc.asked)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			if got := rows.Binary(); got != tc.want {
				t.Errorf("before a row is read, Binary() = %v, want %v", got, tc.want)
			}
			for rows.Next() {
			}
			if got := rows.Binary(); got != tc.want || rows.Err() != nil {
				t.Errorf("after the last row, Binary() = %v, want %v; the read ended with %v", got, tc.want, rows.Err())
			}
		})
	}
}
