package xmla_test

// The cases only a real server can answer (spec #123, "Cases, by layer:
// Live" and "Acceptance checks carried from the tickets").

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	// manyRows streams for longer than any test reads it.
	manyRows = `EVALUATE GENERATESERIES(1, 1000000)`
	// silent computes for some seconds before its first row, and ends by
	// itself: a server may work on after its client has gone.
	silent = `EVALUATE ROW("n", SUMX(CROSSJOIN(SELECTCOLUMNS(GENERATESERIES(1, 10000), "a", [Value]), SELECTCOLUMNS(GENERATESERIES(1, 10000), "b", [Value])), MOD([a] * [b], 7)))`
)

// readSome reads the first ten rows of manyRows.
func readSome(t *testing.T, ctx context.Context, conn *xmla.Conn) *xmla.Rows {
	t.Helper()
	rows, err := conn.Query(ctx, manyRows)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	for i := range 10 {
		if !rows.Next() {
			t.Fatalf("no row %d: %v", i+1, rows.Err())
		}
	}
	return rows
}

// Acceptance check 1.
func TestLiveASocketClosedMidResponseDoesNotStopTheNextLogin(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		cut := at.cfg
		var socket net.Conn // the last one dialled: after a lookup, the server's
		cut.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			socket = nc
			return nc, err
		}
		conn := openConfig(t, cut)
		rows := readSome(t, context.Background(), conn)

		_ = socket.Close()
		for rows.Next() {
		}
		wantKind(t, rows.Err(), xmla.Connection)
		wantBroken(t, conn)
		wantAnswers(t, at, openConfig(t, at.cfg))
	})
}

// Acceptance check 3.
func TestLiveACancelledStatementReturnsAndTheNextConnectionWorks(t *testing.T) {
	for name, stop := range map[string]func(t *testing.T, conn *xmla.Conn) error{
		"before the first byte": func(t *testing.T, conn *xmla.Conn) error {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(500*time.Millisecond, cancel)
			_, err := conn.Query(ctx, silent)
			return err
		},
		"among the rows": func(t *testing.T, conn *xmla.Conn) error {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			rows := readSome(t, ctx, conn)
			cancel()
			for rows.Next() {
			}
			return rows.Err()
		},
	} {
		t.Run(name, func(t *testing.T) {
			onLive(t, func(t *testing.T, at target) { wantStopped(t, at, stop, context.Canceled) })
		})
	}
}

func TestLiveTheDeadlineStopsAStatementAndTheNextConnectionWorks(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		wantStopped(t, at, func(t *testing.T, conn *xmla.Conn) error {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, err := conn.Query(ctx, silent)
			return err
		}, context.DeadlineExceeded)
	})
}

// wantStopped wants a stopped statement to return promptly with the reason,
// the connection to be broken, and a new one to work at once.
func wantStopped(t *testing.T, at target, stop func(t *testing.T, conn *xmla.Conn) error, reason error) {
	t.Helper()
	conn := openConfig(t, at.cfg)
	start := time.Now()
	err := stop(t, conn)
	if took := time.Since(start); took > prompt {
		t.Errorf("the statement returned after %v, want within %v", took, prompt)
	}
	if !errors.Is(err, reason) {
		t.Fatalf("the statement gave %v, want %v", err, reason)
	}
	notAKind(t, err)
	wantBroken(t, conn)
	wantAnswers(t, at, openConfig(t, at.cfg))
}

// Acceptance check 7, and a wrong password on each server mode. One attempt
// each: a run must not lock the account.
func TestLiveAWrongPasswordIsRefusedAlikeOnEachServerMode(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		at.cfg.Password = "not-the-password"

		conn, err := xmla.Open(context.Background(), at.cfg)
		if err == nil {
			_ = conn.Close()
			t.Fatal("Open succeeded")
		}
		wantKind(t, err, xmla.Refused)
		xe := asError(t, err)
		if xe.Code != "" || xe.Message != "" || xe.Transient {
			t.Errorf("code %q, message %q, transient %v; want a refusal the server says nothing about", xe.Code, xe.Message, xe.Transient)
		}
		if found := xe.Instance != nil; found != (at.cfg.Instance != "") {
			t.Errorf("the error holds the instance %+v; the server was named as %q", xe.Instance, at.cfg.Instance)
		}
	})
}

// Acceptance check 6: the statement doctor sends, on both server modes.
func TestLiveTheDoctorStatementRuns(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		conn := openConfig(t, at.cfg)
		rows := ask(t, at, conn, pingRow)
		if got, want := rows.Columns(), []xmla.Column{{Name: "[ok]", Type: xmla.Int, XSDType: "xsd:long"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("the columns are %+v, want %+v", got, want)
		}
		wantRows(t, readAll(t, rows), [][]xmla.Value{{integer(1)}})
	})
}

// Acceptance check 10. A decimal that DAX declares is its fixed decimal, with
// four places, on Multidimensional too: more are rounded by the server, so
// decimal(19,4) holds whatever it sends.
func TestLiveADecimalDeclaredByMultidimensionalHasFourPlaces(t *testing.T) {
	at := liveTarget(t, xmlatest.Multidimensional)

	rows := ask(t, at, openConfig(t, at.cfg),
		`EVALUATE ROW("long", CURRENCY(1.23456789), "third", CURRENCY(1) / 3, "sales", CURRENCY([Internet Sales Amount]) / 7)`)

	for _, col := range rows.Columns() {
		if col.Type != xmla.Decimal || col.XSDType != "xsd:decimal" {
			t.Errorf("column %s is declared %s, want xsd:decimal", col.Name, col.XSDType)
		}
	}
	wantRows(t, readAll(t, rows), [][]xmla.Value{{decimal("1.2346"), decimal("0.3333"), decimal("4194096.7458")}})
}

// dateColumn is a column of dates in a live server's database, as each
// language names it, and a day it holds whose day and month could be taken
// for one another.
func dateColumn(at target) (column, hierarchy string, day time.Time) {
	switch {
	case at.mode == xmlatest.Multidimensional:
		return "'Date'[Date.Value]", "[Date].[Date]", time.Date(2006, 2, 3, 0, 0, 0, 0, time.UTC)
	case isSample(at.mode, at.cube):
		return "'Date'[Date]", "[Date].[Date]", time.Date(2013, 2, 3, 0, 0, 0, 0, time.UTC)
	}
	// The runner job's model.
	return "'t'[at]", "[t].[at]", time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
}

// Acceptance check 11: the two literal forms of spec #123, section 11.
func TestLiveADateLiteralSelectsItsDate(t *testing.T) {
	onLive(t, func(t *testing.T, at target) {
		column, hierarchy, day := dateColumn(at)
		table, _, _ := strings.Cut(column, "[")
		level := hierarchy + hierarchy[strings.LastIndex(hierarchy, "."):]
		conn := openConfig(t, at.cfg)

		got := readAll(t, ask(t, at, conn, fmt.Sprintf(`EVALUATE SELECTCOLUMNS(FILTER(%s, %s = DATE(%d,%d,%d)), "day", %[2]s)`,
			table, column, day.Year(), day.Month(), day.Day())))
		wantRows(t, got, [][]xmla.Value{{{Kind: xmla.Time, Time: day}}})

		got = readAll(t, ask(t, at, conn, fmt.Sprintf(`WITH MEMBER [Measures].[value] AS %s.CURRENTMEMBER.MEMBER_VALUE
SELECT {[Measures].[value]} ON COLUMNS,
  FILTER(%s.MEMBERS, %[1]s.CURRENTMEMBER.MEMBER_VALUE = CDate("%[3]s")) ON ROWS FROM [{cube}]`,
			hierarchy, level, day.Format(time.DateOnly))))
		if len(got) != 1 || !got[0][1].Time.Equal(day) {
			t.Errorf("CDate selected %+v, want %v alone", got, day)
		}
	})
}

// administrator is the target with the server's administrator as the account.
// The job that requires a Tabular server must name one.
func administrator(t *testing.T, at target) target {
	t.Helper()
	admin := live(t, at.mode).Admin
	if admin.User == "" {
		if os.Getenv(xmlatest.EnvLiveRequire) != "" {
			t.Fatalf("%s is not set", xmlatest.EnvLiveAdminUser)
		}
		t.Skipf("no administrator: %s is not set", xmlatest.EnvLiveAdminUser)
	}
	at.cfg.User, at.cfg.Domain, at.cfg.Password = admin.User, admin.Domain, admin.Password
	return at
}

// refresh processes a Tabular database's calculations, which reads no data
// source and changes nothing, but commits. The client reads rowsets only, so
// the empty result of a refresh that worked is the error it gives.
func refresh(at target) error {
	var reply strings.Builder
	at.cfg.Trace = func(ev xmla.TraceEvent) {
		if ev.Activity == xmla.ActivityStatement && !ev.Sent {
			reply.Write(ev.Bytes)
		}
	}
	conn, err := xmla.Open(context.Background(), at.cfg)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, _, err = failure(conn, `{"refresh":{"type":"calculate","objects":[{"database":"`+at.cfg.Database+`"}]}}`)
	if strings.Contains(reply.String(), `"urn:schemas-microsoft-com:xml-analysis:empty"`) && !strings.Contains(reply.String(), "<Error") {
		return nil
	}
	return err
}

// Acceptance check 8, on Tabular, the one server mode it was seen on. A
// refresh waits for the statements that run before it, and after the
// server's ForceCommitTimeout, 30 seconds unless it is changed, has them
// cancelled. The reader takes its rows slowly until that has passed: one that
// stopped reading would have its socket reset in place of an error.
func TestLiveALockConflictIsTransientAndTheStatementWorksWhenSentAgain(t *testing.T) {
	at := liveTarget(t, xmlatest.Tabular)
	admin := administrator(t, at)
	const (
		count     = 600_000
		slowFor   = 45 * time.Second
		perSecond = 5_000
		statement = `EVALUATE ADDCOLUMNS(GENERATESERIES(1, 600000), "s", "row " & [Value], "d", [Value] / 7)`
	)
	conn := openConfig(t, at.cfg)
	rows, err := conn.Query(context.Background(), statement)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	refreshed := make(chan error, 1)
	go func() { refreshed <- refresh(admin) }()
	start, n := time.Now(), 0
	for rows.Next() {
		n++
		if due := time.Duration(n) * time.Second / perSecond; n%100 == 0 && due < slowFor {
			time.Sleep(time.Until(start.Add(due)))
		}
	}
	if err := <-refreshed; err != nil {
		t.Errorf("the refresh: %v", err)
	}
	err = rows.Err()
	if err == nil {
		t.Fatalf("all %d rows were read in %v and nothing conflicted", n, time.Since(start))
	}
	t.Logf("%d rows, then after %v: %v", n, time.Since(start).Round(time.Second), err)
	wantKind(t, err, xmla.Statement)
	if xe := asError(t, err); xe.Code != "0xC11C0009" || !xe.Transient {
		t.Errorf("code %q, transient %v; want 0xC11C0009, true", xe.Code, xe.Transient)
	}

	// What the engine does next, on the connection that is still good.
	if n, _, err := failure(conn, statement); err != nil || n != count {
		t.Errorf("sent again the statement gave %d rows and %v, want %d and no error", n, err, count)
	}
}
