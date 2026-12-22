package testdb

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// text is a query's rows as the tests compare them: each value printed, and
// a NULL as <nil>.
func text(rows [][]any) string {
	var lines []string
	for _, row := range rows {
		lines = append(lines, strings.TrimSuffix(fmt.Sprintln(row...), "\n"))
	}
	return strings.Join(lines, "\n")
}

// The checker is not the path under test: the fixture's statements reach
// Oracle through go-ora, whatever scoot reads with. Each of its sessions is
// at +00:00 and American, wherever the tests run: go-ora by itself takes the
// time zone from the machine.
func TestTheOracleFixtureTalksThroughGoOraInTheSameSessionEverywhere(t *testing.T) {
	t.Parallel()
	o := NewOracle(t)
	const session = `SELECT (SELECT MAX(CLIENT_DRIVER) FROM V$SESSION_CONNECT_INFO WHERE SID = SYS_CONTEXT('USERENV', 'SID')) AS DRIVER,
	SESSIONTIMEZONE AS ZONE, SYS_CONTEXT('USERENV', 'LANGUAGE') AS LANGUAGE,
	(SELECT VALUE FROM NLS_SESSION_PARAMETERS WHERE PARAMETER = 'NLS_NUMERIC_CHARACTERS') AS NUMERIC FROM DUAL`
	// Side by side, so that the pool opens more than its first connection.
	got := make([]string, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = text(o.Query(session)) })
	}
	wg.Wait()
	for _, g := range got {
		if !strings.HasPrefix(g, "OracleClientGo") || !strings.Contains(g, " +00:00 AMERICAN_AMERICA.") || !strings.HasSuffix(g, " .,") {
			t.Errorf("a session of the fixture is %q, want go-ora's, at +00:00, AMERICAN_AMERICA and with a decimal point", g)
		}
	}
}

// What a test is given of a value is what Oracle holds, printed in full.
func TestTheOracleFixtureGivesValuesAsTheTestsCompareThem(t *testing.T) {
	t.Parallel()
	o := NewOracle(t)
	for query, want := range map[string]string{
		"SELECT COUNT(*), 1000000, 12345678901234567890, 1.5, -0.01, LENGTH('abc') FROM DUAL": "1 1000000 12345678901234567890 1.5 -0.01 3",
		"SELECT 'é€😀', TO_CLOB('a clob'), '', CAST(NULL AS NUMBER) FROM DUAL":                 "é€😀 a clob <nil> <nil>",
		"SELECT LEVEL FROM DUAL CONNECT BY LEVEL <= 3":                                        "1\n2\n3",
		"SELECT 1 FROM DUAL WHERE 1 = 0":                                                      "",
	} {
		if got := text(o.Query(query)); got != want {
			t.Errorf("%s\n got %q\nwant %q", query, got, want)
		}
	}
}

// A statement is sent as it is written, a colon or a question mark in a
// literal included, and is committed: any other session sees its rows.
func TestTheOracleFixtureSendsAStatementAsWrittenAndCommitsIt(t *testing.T) {
	t.Parallel()
	o := NewOracle(t)
	table := o.CreateTable("KEPT", "ID NUMBER(4), V VARCHAR2(40)")
	o.Exec("INSERT INTO " + table + ` VALUES (1, '{"a":1, "b":":x"} 12:34:56 ?')`)
	o.Exec("INSERT INTO " + table + " VALUES (2, 'gone')")
	o.Exec("DELETE FROM " + table + " WHERE ID = 2")
	got := make([]string, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = text(o.Query("SELECT ID, V FROM " + table)) })
	}
	wg.Wait()
	for _, g := range got {
		if want := `1 {"a":1, "b":":x"} 12:34:56 ?`; g != want {
			t.Errorf("got %q, want %q", g, want)
		}
	}
}
