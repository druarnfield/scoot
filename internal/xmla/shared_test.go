package xmla_test

// The shared cases (spec #123, "The live suite"): each runs against the fake,
// answering with the replies recorded from a server of each mode, and against
// the real servers.

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
)

// ask sends one of the shared statements and fails if it is refused.
func ask(t *testing.T, at target, conn *xmla.Conn, statement string) *xmla.Rows {
	t.Helper()
	rows, err := conn.Query(context.Background(), inCube(statement, at.cube))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	return rows
}

// wantAnswers fails unless the connection answers the statement doctor sends
// (spec #123, section 12).
func wantAnswers(t *testing.T, at target, conn *xmla.Conn) {
	t.Helper()
	wantRows(t, readAll(t, ask(t, at, conn, pingRow)), [][]xmla.Value{{integer(1)}})
}

// Every message after the login is sealed, so a statement answered is the
// seal working in both directions.
func TestSharedLoginAndATypedDAXRowset(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		rows := ask(t, at, openConfig(t, at.cfg), typedRow)

		want := []xmla.Column{
			{Name: "[i]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[big]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[neg]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[dbl]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "[third]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "[huge]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "[cur]", Type: xmla.Decimal, XSDType: "xsd:decimal"},
			{Name: "[s]", Type: xmla.String, XSDType: "xsd:string"},
			{Name: "[empty]", Type: xmla.String, XSDType: "xsd:string"},
			{Name: "[dt]", Type: xmla.Time, XSDType: "xsd:dateTime"},
			{Name: "[d]", Type: xmla.Time, XSDType: "xsd:dateTime"},
			{Name: "[b]", Type: xmla.Bool, XSDType: "xsd:boolean"},
			{Name: "[blank]", Type: xmla.Int, XSDType: "xsd:long"},
		}
		if got := rows.Columns(); !reflect.DeepEqual(got, want) {
			t.Errorf("Columns:\n got %+v\nwant %+v", got, want)
		}
		wantRows(t, readAll(t, rows), [][]xmla.Value{{
			integer(42), integer(9007199254740993), integer(-7),
			double(0.1), double(1.0 / 3), double(1.5e300),
			decimal("1234.5678"),
			text(`héllo <&> "wörld" 日本`), text(""),
			leapDay, lastDayOf1899,
			boolean(true),
			null,
		}})
	})
}

var (
	leapDay       = at(2024, 2, 29, 13, 14, 15, 0)
	lastDayOf1899 = at(1899, 12, 31, 0, 0, 0, 0)
)

func TestSharedAnUntypedMDXRowset(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		rows := ask(t, at, openConfig(t, at.cfg), untypedRow)

		wantUndeclared(t, rows.Columns(),
			"[Measures].[p_int]", "[Measures].[p_dbl]", "[Measures].[p_str]", "[Measures].[p_empty]",
			"[Measures].[p_date]", "[Measures].[p_bool]", "[Measures].[p_null]")
		wantRows(t, readAll(t, rows), [][]xmla.Value{{
			printed(integer(42), "42"),
			printed(double(0.1), "1.E-1"),
			printed(text("héllo <&> 日本"), "héllo <&> 日本"),
			printed(text(""), ""),
			printed(leapDay, "2024-02-29T13:14:15"),
			printed(boolean(true), "true"),
			null,
		}})
	})
}

// An empty result still carries the schema block.
func TestSharedAnEmptyResultCarriesItsColumns(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		conn := openConfig(t, at.cfg)

		rows := ask(t, at, conn, emptyDAX)
		if got, want := rows.Columns(), []xmla.Column{
			{Name: "[n]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[s]", Type: xmla.String, XSDType: "xsd:string"},
			{Name: "[c]", Type: xmla.Decimal, XSDType: "xsd:decimal"},
		}; !reflect.DeepEqual(got, want) {
			t.Errorf("DAX: the columns are %+v, want %+v", got, want)
		}
		wantRows(t, readAll(t, rows), nil)

		rows = ask(t, at, conn, emptyMDX)
		if got, want := rows.Columns(), []xmla.Column{{Name: "[Measures].[one]", Type: xmla.None}}; !reflect.DeepEqual(got, want) {
			t.Errorf("MDX: the columns are %+v, want %+v", got, want)
		}
		wantRows(t, readAll(t, rows), nil)
	})
}

func TestSharedASyntaxErrorIsAFaultBeforeTheSchema(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		conn := openConfig(t, at.cfg)

		_, fromQuery, err := failure(conn, badSyntax)
		if !fromQuery {
			t.Errorf("the error came from the rows (%v), not from Query", err)
		}
		wantKind(t, err, xmla.Statement)
		if xe := asError(t, err); xe.Code != "0xC10E0002" || xe.Transient || !strings.Contains(xe.Message, "syntax") {
			t.Errorf("code %q, message %q, transient %v; want 0xC10E0002, a message about the syntax, false", xe.Code, xe.Message, xe.Transient)
		}
		wantAnswers(t, at, conn)
	})
}

func TestSharedALateErrorComesAfterTheRows(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		conn := openConfig(t, at.cfg)

		n, fromQuery, err := failure(conn, lateError)
		if fromQuery || n != 2 {
			t.Errorf("read %d rows, error from Query: %v; want 2 rows and an error from Rows.Err", n, fromQuery)
		}
		wantKind(t, err, xmla.Statement)
		if xe := asError(t, err); xe.Code != "0xC13A0162" || !strings.Contains(xe.Message, "boom at the end") {
			t.Errorf("code %q, message %q; want 0xC13A0162 and boom at the end", xe.Code, xe.Message)
		}
		wantAnswers(t, at, conn)
	})
}

// Close sends EndSession on the sealed connection and reads the reply, which
// unseals, whole, and is an empty result.
func TestSharedEndSessionIsAnsweredWithAnEmptyResult(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		var sent, received strings.Builder
		at.cfg.Trace = func(ev xmla.TraceEvent) {
			switch {
			case ev.Activity != xmla.ActivityClose:
			case ev.Sent:
				sent.Write(ev.Bytes)
			default:
				received.Write(ev.Bytes)
			}
		}
		conn := openConfig(t, at.cfg)
		wantAnswers(t, at, conn)

		start := time.Now()
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took >= xmla.EndSessionWait() {
			t.Errorf("Close took %v: the reply did not end", took)
		}
		if !strings.Contains(sent.String(), "<EndSession ") {
			t.Errorf("Close sent %q, want an EndSession", sent.String())
		}
		got := received.String()
		if !strings.Contains(got, `"urn:schemas-microsoft-com:xml-analysis:empty"`) || !strings.HasSuffix(got, "</soap:Envelope>") || strings.Contains(got, "Fault") {
			t.Errorf("the reply is %q, want a whole empty result", got)
		}
	})
}

// A session the server has ended, as it does to an idle one. The client
// reports a lost connection, which the engine retries on a new one.
func TestSharedAStaleSessionIsALostConnection(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		conn := openConfig(t, at.cfg)
		wantAnswers(t, at, conn)
		xmla.EndSession(conn)

		_, _, err := failure(conn, pingRow)
		wantKind(t, err, xmla.Connection)
		if xe := asError(t, err); xe.Code != "0xC10C000A" {
			t.Errorf("code %q, want 0xC10C000A", xe.Code)
		}
		wantBroken(t, conn)
		wantAnswers(t, at, openConfig(t, at.cfg))
	})
}

// wantNoDatabase opens a connection that names the database and wants its
// first statement refused, and the connection and its session to answer the
// account's own database afterwards.
func wantNoDatabase(t *testing.T, at target, database string) {
	t.Helper()
	own := at.cfg.Database
	at.cfg.Database = database
	conn := openConfig(t, at.cfg)

	for range 2 {
		_, fromQuery, err := failure(conn, pingRow)
		if !fromQuery {
			t.Errorf("the error came from the rows (%v), not from Query", err)
		}
		wantKind(t, err, xmla.Statement)
		if xe := asError(t, err); xe.Code != "0xC1180001" || xe.Transient {
			t.Errorf("code %q, transient %v; want 0xC1180001, false", xe.Code, xe.Transient)
		}
	}
	xmla.SetDatabase(conn, own)
	wantAnswers(t, at, conn)
}

func TestSharedADatabaseTheAccountHasNoRoleOnIsRefusedByTheFirstStatement(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		if at.noRole == "" {
			t.Skip("the server has no database the account has no role on")
		}
		wantNoDatabase(t, at, at.noRole)
	})
}

func TestSharedAWrongDatabaseIsRefusedByTheFirstStatementAndNotAtLogin(t *testing.T) {
	shared(t, func(t *testing.T, at target) { wantNoDatabase(t, at, "no_such_database") })
}

// byInstance skips a server that is named by its port.
func byInstance(t *testing.T, at target) {
	t.Helper()
	if at.cfg.Instance == "" {
		t.Skip("the server is named by its port, not as an instance")
	}
}

// A connection opened by instance name, and statements run over it: the port
// the Browser gave is the sealed server's.
func TestSharedAnInstanceIsLookedUpAndThenQueried(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		byInstance(t, at)
		lookups := 0
		at.cfg.Trace = func(ev xmla.TraceEvent) {
			if ev.Activity == xmla.ActivityLookup && ev.Sent {
				lookups++
			}
		}
		// The name matches without regard to case.
		at.cfg.Instance = strings.ToLower(at.cfg.Instance)
		conn := openConfig(t, at.cfg)

		wantAnswers(t, at, conn)
		if got := readAll(t, ask(t, at, conn, untypedRow)); len(got) != 1 || got[0][0] != printed(integer(42), "42") {
			t.Errorf("read %+v, want one row that begins with 42", got)
		}
		if lookups != 1 {
			t.Errorf("the Browser was asked %d times, want once for the connection", lookups)
		}
	})
}

func TestSharedAnUnknownInstanceIsRefusedByTheLookup(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		byInstance(t, at)
		at.cfg.Instance = "NOSUCHINSTANCE"

		conn, err := xmla.Open(context.Background(), at.cfg)
		if err == nil {
			_ = conn.Close()
			t.Fatal("Open succeeded")
		}
		wantKind(t, err, xmla.Refused)
		if xe := asError(t, err); xe.Instance != nil {
			t.Errorf("the error says the instance was found: %+v", xe.Instance)
		}
	})
}
