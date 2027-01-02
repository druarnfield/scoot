package xmla_test

// Three behaviours the review of spec #123 found wrong: rows read after their
// connection was closed, a soap:Fault among the rows, and a statement holding
// a character XML cannot carry.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestRowsReadAfterTheirConnectionWasClosedSayItWasClosed(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("good", threeRows())
		conn := open(t, srv)

		rows, err := as.send(context.Background(), conn, "good")
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
		}
		err = rows.Err()
		if !errors.Is(err, xmla.ErrClosed) {
			t.Fatalf("Rows.Err is %v, want ErrClosed", err)
		}
		if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "cancelled") || strings.Contains(err.Error(), "%!") {
			t.Errorf("Rows.Err is %q: the statement was not cancelled", err)
		}
	})
}

// faultElement is a soap:Fault as an element, to put inside a reply that has
// begun.
func faultElement(e xmlatest.Error) string {
	whole := xmlatest.Fault(e)
	from, to := strings.Index(whole, "<soap:Fault"), strings.Index(whole, "</soap:Fault>")
	return whole[from : to+len("</soap:Fault>")]
}

func TestAFaultAnywhereInTheStreamIsAStatementError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		lock := xmlatest.Error{Code: 0xC11C0009, Description: " The operation was cancelled because of locking conflicts."}
		boom := xmlatest.Error{Code: 0xC13A0162, Description: "Query (1, 74) boom at the end"}

		for name, tc := range map[string]struct {
			document  string
			rows      int
			fromQuery bool
			code      string
			transient bool
		}{
			"a lock conflict after the last row":  {xmlatest.AfterRows(threeRows(), faultElement(lock)), 3, false, "0xC11C0009", true},
			"another fault after the last row":    {xmlatest.AfterRows(threeRows(), faultElement(boom)), 3, false, "0xC13A0162", false},
			"between two rows":                    {strings.Replace(threeRows(), "</row>", "</row>"+faultElement(lock), 1), 1, false, "0xC11C0009", true},
			"in the root before the schema block": {strings.Replace(threeRows(), "<xsd:schema", faultElement(lock)+"<xsd:schema", 1), 0, true, "0xC11C0009", true},
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 61, RecordBytes: 37})
				srv.Reply("bad", tc.document)
				conn := open(t, srv)

				n, fromQuery, err := as.failure(t, conn, "bad")
				if err == nil {
					t.Fatalf("the rows ended cleanly after %d", n)
				}
				if fromQuery != tc.fromQuery || n != tc.rows {
					t.Errorf("read %d rows, error from Query: %v; want %d and %v", n, fromQuery, tc.rows, tc.fromQuery)
				}
				wantKind(t, err, xmla.Statement)
				if xe := asError(t, err); xe.Code != tc.code || xe.Transient != tc.transient {
					t.Errorf("code %q, transient %v; want %q, %v", xe.Code, xe.Transient, tc.code, tc.transient)
				}
			})
		}
	})
}

// The statement is never sent, so no reply comes in either encoding.
func TestAStatementXMLCannotCarryIsRefusedAndNotRewritten(t *testing.T) {
	for name, statement := range map[string]string{
		"a control character":      "EVALUATE ROW(\"a\", \"\x01\")",
		"a vertical tab":           "EVALUATE\vROW(\"a\", 1)",
		"bytes that are not UTF-8": "EVALUATE ROW(\"a\", \"\xff\xfe\")",
		"U+FFFE":                   "EVALUATE ROW(\"a\", \"\uFFFE\")",
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			conn := open(t, srv)

			rows, err := conn.Query(context.Background(), statement)
			if err == nil {
				rows.Close()
				t.Fatal("the statement was sent")
			}
			if !strings.Contains(err.Error(), "XML cannot carry") {
				t.Errorf("the error is %q, want it to say XML cannot carry a character of the statement", err)
			}
			if strings.Contains(err.Error(), "EVALUATE") {
				t.Errorf("the error holds the statement: %q", err)
			}
			// Nothing was sent, so the connection is as it was.
			wantUsable(t, srv, conn)
		})
	}
}

func TestAStatementWithTabsLineEndsAndAnyOtherCharacterIsSentAsWritten(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		statement := "EVALUATE\r\n\tROW(\"a\", \"<&>é\U0001F600\")"
		srv.Reply(statement, threeRows())
		conn := open(t, srv)
		if n, _, err := as.failure(t, conn, statement); err != nil || n != 3 {
			t.Errorf("read %d rows and %v, want the reply of the statement as written", n, err)
		}
	})
}
