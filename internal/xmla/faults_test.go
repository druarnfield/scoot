package xmla_test

// Failures classified (spec #123, section 7), driven through Open, Query and
// Rows against the fake server. A cut socket is injected through Config.Dial.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// threeRows is a good rowset of the numbers 1 to 3.
func threeRows() string {
	return xmlatest.Rowset(idField, cells(idField, "1"), cells(idField, "2"), cells(idField, "3"))
}

// failure sends a statement and reads its rows to their end. It returns the
// rows read and the error, whichever of Query and Rows.Err gave it.
func failure(conn *xmla.Conn, statement string) (read int, fromQuery bool, err error) {
	rows, err := conn.Query(context.Background(), statement)
	if err != nil {
		return 0, true, err
	}
	for rows.Next() {
		read++
	}
	return read, false, rows.Err()
}

// asError fails unless err is an *xmla.Error, which it returns.
func asError(t *testing.T, err error) *xmla.Error {
	t.Helper()
	var xe *xmla.Error
	if !errors.As(err, &xe) {
		t.Fatalf("error is %T (%v), not an *xmla.Error", err, err)
	}
	return xe
}

// wantUsable fails unless the connection still answers a good statement.
func wantUsable(t *testing.T, srv *xmlatest.Server, conn *xmla.Conn) {
	t.Helper()
	srv.Reply("good", threeRows())
	if n, _, err := failure(conn, "good"); err != nil || n != 3 {
		t.Errorf("the next statement read %d rows and gave %v, want 3 and no error", n, err)
	}
	if got := srv.Stats().Connections; got != 1 {
		t.Errorf("the client opened %d connections, want 1", got)
	}
}

func wantBroken(t *testing.T, conn *xmla.Conn) {
	t.Helper()
	if _, err := conn.Query(context.Background(), "good"); !errors.Is(err, xmla.ErrBroken) {
		t.Errorf("the next Query gave %v, want ErrBroken", err)
	}
}

func TestAFaultIsAStatementErrorFromQueryAndLeavesTheConnectionUsable(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for name, tc := range map[string]struct {
			code      uint32
			message   string
			want      string
			transient bool
		}{
			"an unknown table":       {0xC13A002D, "Query (1, 10) Failed to resolve name 'NoSuchTable'.", "0xC13A002D", false},
			"a lock conflict":        {0xC11C0009, " The operation was cancelled because of locking conflicts.", "0xC11C0009", true},
			"a cancel from outside":  {0xC11C000A, "The operation was cancelled by the user.", "0xC11C000A", false},
			"an unknown database":    {0xC1180001, "Either the user does not have access, or the database does not exist.", "0xC1180001", false},
			"a refused DRILLTHROUGH": {0xC118002A, "Drillthrough is not allowed.", "0xC118002A", false},
			"an unknown cube":        {0xC10A0004, "The No Such Cube cube does not exist.", "0xC10A0004", false},
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.Reply("bad", xmlatest.Fault(xmlatest.Error{Code: tc.code, Description: tc.message}))
				conn := open(t, srv)

				_, fromQuery, err := as.failure(t, conn, "bad")
				if !fromQuery {
					t.Errorf("the fault came from the rows (%v), not from Query", err)
				}
				wantKind(t, err, xmla.Statement)
				xe := asError(t, err)
				if xe.Code != tc.want || xe.Message != tc.message || xe.Transient != tc.transient {
					t.Errorf("code %q, message %q, transient %v; want %q, %q, %v", xe.Code, xe.Message, xe.Transient, tc.want, tc.message, tc.transient)
				}
				as.wantUsable(t, srv, conn)
			})
		}
	})
}

func TestALateErrorShowsInRowsErrAndLeavesTheConnectionUsable(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		lock := xmlatest.Error{Code: 0xC11C0009, Description: " The operation was cancelled because of locking conflicts."}
		cancel := xmlatest.Error{Code: 0xC11C000A, Description: "The operation was cancelled by the user."}
		denied := xmlatest.Error{Code: 0xC1180016, Description: "The user does not have permission to call the Discover method."}
		boom := xmlatest.Error{Code: 0xC13A0162, Description: "Query (1, 74) boom at the end"}
		none := xmlatest.Rowset(idField)

		for name, tc := range map[string]struct {
			document  string
			rows      int
			code      string
			transient bool
		}{
			"after the last row":                  {xmlatest.AfterRows(threeRows(), xmlatest.Exception(boom)), 3, "0xC13A0162", false},
			"a lock conflict":                     {xmlatest.AfterRows(threeRows(), xmlatest.Exception(lock)), 3, "0xC11C0009", true},
			"a cancel from outside":               {xmlatest.AfterRows(threeRows(), xmlatest.Exception(cancel)), 3, "0xC11C000A", false},
			"a permission, after no rows":         {xmlatest.AfterRows(none, xmlatest.Exception(denied)), 0, "0xC1180016", false},
			"Messages with no Exception":          {xmlatest.AfterRows(threeRows(), strings.TrimPrefix(xmlatest.Exception(boom), `<Exception xmlns="urn:schemas-microsoft-com:xml-analysis:exception"/>`)), 3, "0xC13A0162", false},
			"inside a row":                        {strings.Replace(threeRows(), "3</t_x005B_id_x005D_>", "3</t_x005B_id_x005D_>"+xmlatest.Exception(boom), 1), 2, "0xC13A0162", false},
			"after the root has closed":           {strings.Replace(threeRows(), "</root>", "</root>"+xmlatest.Exception(boom), 1), 3, "0xC13A0162", false},
			"an Exception that names no error":    {xmlatest.AfterRows(threeRows(), xmlatest.Exception()), 3, "", false},
			"under a namespace prefix of its own": {xmlatest.AfterRows(threeRows(), `<e:Messages xmlns:e="urn:schemas-microsoft-com:xml-analysis:exception"><e:Error ErrorCode="3241804130" Description="Query (1, 74) boom at the end"><e:Location>&lt;</e:Location></e:Error></e:Messages>`), 3, "0xC13A0162", false},
		} {
			for form, opts := range forms {
				t.Run(name+", "+form, func(t *testing.T) {
					opts.FrameBytes, opts.RecordBytes = 61, 37
					srv := xmlatest.Start(t, opts)
					srv.Reply("bad", tc.document)
					conn := open(t, srv)

					n, fromQuery, err := as.failure(t, conn, "bad")
					if err == nil {
						t.Fatalf("the rows ended cleanly after %d", n)
					}
					if fromQuery || n != tc.rows {
						t.Errorf("read %d rows, error from Query: %v; want %d rows and an error from Rows.Err", n, fromQuery, tc.rows)
					}
					wantKind(t, err, xmla.Statement)
					if xe := asError(t, err); xe.Code != tc.code || xe.Transient != tc.transient {
						t.Errorf("code %q, transient %v; want %q, %v", xe.Code, xe.Transient, tc.code, tc.transient)
					}
					as.wantUsable(t, srv, conn)
					wantReplyForm(t, srv, form)
				})
			}
		}
	})
}

// What the server said stands, whatever follows it. The connection is only
// kept when the reply was read to its end, and it is never drained for that.
func TestALateErrorWhoseReplyIsNotReadToItsEndBreaksTheConnection(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		late := xmlatest.Exception(xmlatest.Error{Code: 0xC11C0009, Description: "locking conflicts"})
		whole := xmlatest.AfterRows(threeRows(), late)
		for name, document := range map[string]string{
			"more rows follow":          strings.Replace(threeRows(), "<row>", late+"<row>", 1),
			"the document is cut short": whole[:strings.Index(whole, "</root>")],
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.Reply("bad", document)
				conn := open(t, srv)

				_, _, err := as.failure(t, conn, "bad")
				wantKind(t, err, xmla.Statement)
				if xe := asError(t, err); xe.Code != "0xC11C0009" || !xe.Transient {
					t.Errorf("code %q, transient %v", xe.Code, xe.Transient)
				}
				wantBroken(t, conn)
			})
		}
	})
}

// [MS-SSAS] lets a reply hold its error with no rowset around it: the form
// prototype/xmla-read-only-account saw, with its code written signed.
func TestAnErrorBeforeTheSchemaIsFromQuery(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		late := `<Exception xmlns="urn:schemas-microsoft-com:xml-analysis:exception" />` +
			xmlatest.Messages(`<Error ErrorCode="-1055784777" Description="The request failed."/>`)
		whole := xmlatest.Rowset(idField)
		for name, document := range map[string]string{
			"in an empty result":     `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty">` + late + `</root></return></ExecuteResponse></Body></Envelope>`,
			"in place of the schema": whole[:strings.Index(whole, "<xsd:schema")] + late + whole[strings.Index(whole, "</root>"):],
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.Reply("bad", document)
				conn := open(t, srv)

				_, fromQuery, err := as.failure(t, conn, "bad")
				wantKind(t, err, xmla.Statement)
				if xe := asError(t, err); !fromQuery || xe.Code != "0xC11200B7" || xe.Message != "The request failed." {
					t.Errorf("from Query: %v, code %q, message %q", fromQuery, xe.Code, xe.Message)
				}
				as.wantUsable(t, srv, conn)
			})
		}
	})
}

func TestMessagesThatHoldOnlyAWarningAreNotAnError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		// The code is one that would count if it were an Error's.
		warning := xmlatest.Messages(`<Warning WarningCode="3239837705" ErrorCode="3239837705" Description="careful" Source="Microsoft Analysis Services"/>`)
		for name, document := range map[string]string{
			"after the rows":    xmlatest.AfterRows(threeRows(), warning),
			"between rows":      strings.Replace(threeRows(), "</row>", "</row>"+warning, 1),
			"inside a row":      strings.Replace(threeRows(), "</row>", warning+"</row>", 1),
			"before the schema": strings.Replace(threeRows(), "<xsd:schema", warning+"<xsd:schema", 1),
			"after the root":    strings.Replace(threeRows(), "</root>", "</root>"+warning, 1),
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.Reply("warned", document)
				conn := open(t, srv)

				if n, _, err := as.failure(t, conn, "warned"); err != nil || n != 3 {
					t.Errorf("read %d rows and gave %v, want 3 and no error", n, err)
				}
				as.wantUsable(t, srv, conn)
			})
		}
	})
}

func TestAnErrorInsideACellNamesTheColumnAndTheRow(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for name, tc := range map[string]struct {
			code      string
			want      string
			transient bool
		}{
			"a measure that fails": {"3238658224", "0xC10A00B0", false},
			"a lock conflict":      {"3239837705", "0xC11C0009", true},
		} {
			t.Run(name, func(t *testing.T) {
				fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "[Measures].[boom]"}}
				boom := `<Error xmlns="urn:schemas-microsoft-com:xml-analysis:exception"><ErrorCode>` + tc.code +
					`</ErrorCode><Description>Query (8, 98) boom &amp; bust</Description></Error>`
				rows := as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, "1", "-"), cells(fields, "2", boom), cells(fields, "3", "-")))

				n := 0
				for rows.Next() {
					n++
				}
				_ = as.told(t, n, rows.Err())
				wantKind(t, rows.Err(), xmla.Statement)
				xe := asError(t, rows.Err())
				if n != 1 || xe.Row != 2 || xe.Column != "[Measures].[boom]" {
					t.Errorf("read %d rows, then row %d, column %q; want 1, 2 and [Measures].[boom]", n, xe.Row, xe.Column)
				}
				if xe.Code != tc.want || xe.Message != "Query (8, 98) boom & bust" || xe.Transient != tc.transient {
					t.Errorf("code %q, message %q, transient %v", xe.Code, xe.Message, xe.Transient)
				}
			})
		}
	})
}

func TestSeveralErrorsKeepTheFirstsCodeAndEveryText(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		first := xmlatest.Error{Code: 0xC1180020, Description: "The first."}
		second := xmlatest.Error{Code: 0xC1120088, Description: "The second."}
		third := xmlatest.Error{Code: 0xC1000007, Description: "The third."}
		errs := []xmlatest.Error{first, second, first, third, second}
		// The fake repeats the last error in faultstring, as SSAS does. Here it
		// and faultcode say something else again.
		misleading := strings.NewReplacer(
			"<faultstring>The second.", "<faultstring>Never read.",
			"XMLAnalysisError.0xc1120088", "XMLAnalysisError.0xc11c0009",
		).Replace(xmlatest.Fault(errs...))
		for name, document := range map[string]string{
			"as a fault":      misleading,
			"as a late error": xmlatest.AfterRows(threeRows(), xmlatest.Exception(errs...)),
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, xmlatest.Options{})
				srv.Reply("bad", document)

				_, _, err := as.failure(t, open(t, srv), "bad")
				wantKind(t, err, xmla.Statement)
				xe := asError(t, err)
				if xe.Code != "0xC1180020" || xe.Message != "The first." || xe.Transient {
					t.Errorf("code %q, message %q, transient %v; want the first error's", xe.Code, xe.Message, xe.Transient)
				}
				const want = "0xC1180020 The first.; 0xC1120088 The second.; 0xC1000007 The third."
				if !strings.HasSuffix(err.Error(), want) {
					t.Errorf("the text is %q, want it to end %q", err, want)
				}
				if strings.Contains(err.Error(), "Never read") {
					t.Errorf("the text holds the faultstring: %s", err)
				}
			})
		}
	})
}

func TestAnyOfAResponsesErrorsMakesItStaleOrTransient(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		other := xmlatest.Error{Code: 0xC1000007, Description: "Internal error."}
		for name, tc := range map[string]struct {
			code      uint32
			kind      xmla.ErrorKind
			transient bool
		}{
			"transient": {0xC11C0009, xmla.Statement, true},
			"stale":     {0xC10C000A, xmla.Connection, false},
		} {
			second := xmlatest.Error{Code: tc.code, Description: "The second."}
			for form, document := range map[string]string{
				"fault":      xmlatest.Fault(other, second),
				"late error": xmlatest.AfterRows(threeRows(), xmlatest.Exception(other, second)),
			} {
				t.Run(name+", "+form, func(t *testing.T) {
					srv := xmlatest.Start(t, xmlatest.Options{})
					srv.Reply("bad", document)
					_, _, err := as.failure(t, open(t, srv), "bad")
					wantKind(t, err, tc.kind)
					if xe := asError(t, err); xe.Transient != tc.transient || xe.Code != "0xC1000007" {
						t.Errorf("code %q, transient %v; want the first error's code and %v", xe.Code, xe.Transient, tc.transient)
					}
				})
			}
		}
	})
}

func TestAStaleSessionIsAConnectionFailureThoughTheSocketIsOpen(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("good", threeRows())
		conn := open(t, srv)
		srv.ForgetSessions()

		_, err := as.send(context.Background(), conn, "good")
		wantKind(t, err, xmla.Connection)
		if xe := asError(t, err); xe.Code != "0xC10C000A" || !strings.Contains(xe.Message, "session ID cannot be found") {
			t.Errorf("code %q, message %q", xe.Code, xe.Message)
		}
		wantBroken(t, conn)
	})
}

func TestAnUnknownDatabaseFailsTheFirstQueryAndNotOpen(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{Databases: []string{"Other"}})
		conn := open(t, srv)

		for range 2 { // the connection is still usable after the first
			_, err := as.send(context.Background(), conn, "EVALUATE t")
			wantKind(t, err, xmla.Statement)
			if xe := asError(t, err); xe.Code != "0xC1180001" || !strings.Contains(xe.Message, "'Sales' database") || xe.Transient {
				t.Errorf("code %q, message %q, transient %v", xe.Code, xe.Message, xe.Transient)
			}
		}
	})
}

// A login has no response encoding: binary XML is asked for on a statement
// alone.
func TestAFaultInReplyToTheLoginIsARefusal(t *testing.T) {
	fault := xmlatest.Fault(xmlatest.Error{Code: 0xC11C0009, Description: "Not you."})
	for name, opts := range map[string]xmlatest.Options{
		"to the first token":  {NegotiateReply: fault},
		"to the second token": {AuthenticateReply: fault},
		"to BeginSession":     {BeginSessionReply: fault},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, opts)
			_, err := xmla.Open(context.Background(), config(srv))
			wantKind(t, err, xmla.Refused)
			if xe := asError(t, err); xe.Code != "0xC11C0009" || xe.Message != "Not you." || xe.Transient {
				t.Errorf("code %q, message %q, transient %v", xe.Code, xe.Message, xe.Transient)
			}
		})
	}
}

func TestBytesThatAreNotTheProtocolAreAResponseError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		good := threeRows()
		for name, setUp := range map[string]func(*xmlatest.Server){
			"a DIME record of version 2":          func(s *xmlatest.Server) { s.ReplyRaw("bad", []byte{2<<3 | 6, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) },
			"a DIME message that does not begin":  func(s *xmlatest.Server) { s.ReplyRaw("bad", []byte{1<<3 | 2, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) },
			"XML that does not parse":             func(s *xmlatest.Server) { s.Reply("bad", "<a></b>") },
			"XML in an encoding that is not read": func(s *xmlatest.Server) { s.Reply("bad", `<?xml version="1.0" encoding="utf-16"?>`+good) },
			"a late error that does not parse":    func(s *xmlatest.Server) { s.Reply("bad", xmlatest.AfterRows(good, `<Messages><Error></Messages>`)) },
			"a document that ends in its head":    func(s *xmlatest.Server) { s.Reply("bad", good[:200]) },
			"a document that ends in its schema":  func(s *xmlatest.Server) { s.Reply("bad", good[:strings.Index(good, "</xsd:schema>")]) },
			"a document that ends in its rows":    func(s *xmlatest.Server) { s.Reply("bad", good[:strings.Index(good, "</root>")]) },
			"a value that is not its type":        func(s *xmlatest.Server) { s.Reply("bad", xmlatest.Rowset(idField, cells(idField, "x"))) },
		} {
			t.Run(name, func(t *testing.T) {
				switch name {
				case "XML that does not parse", "XML in an encoding that is not read", "a late error that does not parse":
					as.textOnly(t, notWellFormed)
				case "a document that ends in its head", "a document that ends in its schema":
					as.ownWords(t, readByTheParser)
				case "a value that is not its type":
					// In binary XML it is a value sent as another type: the
					// refusal of a pair, held in binary_rows_test.go.
					as.textOnly(t, neverPrinted)
				}
				srv := xmlatest.Start(t, xmlatest.Options{})
				setUp(srv)
				conn := open(t, srv)
				_, _, err := as.failure(t, conn, "bad")
				wantKind(t, err, xmla.Response)
				wantBroken(t, conn)
			})
		}
	})
}

// A schema rowset may well have a column of either name.
func TestAColumnMayBeNamedAsTheElementsThatReportErrors(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		as.textOnly(t, numberedElements)
		fields := []xmlatest.Field{{Name: "Messages", Type: "xsd:string"}, {Name: "Exception", Type: "xsd:long"}}
		rows := as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, "none", "0")))
		wantRows(t, readAll(t, rows), [][]xmla.Value{{text("none"), integer(0)}})
	})
}
