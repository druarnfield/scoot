package local_test

// Retries of an SSAS extract and what a failed one says (SSAS spec #123,
// sections 7, 9 and 13), through the engine against the fake server.

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// manyMonths is a month's rowset of n rows, long enough that a reply cut
// half way has sent rows.
func manyMonths(month string, n int) string {
	rows := make([][]string, n)
	for i := range rows {
		rows[i] = []string{month, fmt.Sprintf("region-%s-%d", month, i), "1.5"}
	}
	return cubeRowset(cubeMonths, rows...)
}

// cutHalfWay is a reply that ends, with the socket closed, half way through
// the document. The client has rows of it only from a server that does not
// compress: one that does holds back the block it is filling,
// of up to 65,535 bytes of text, and of a few thousand rows it has then sent
// nothing.
func cutHalfWay(document string) xmlatest.Turn {
	return xmlatest.Turn{Document: document[:len(document)/2], Cut: true}
}

// uncompressed is a server with compression switched off, for the tests that
// lose a connection among the rows.
var uncompressed = xmlatest.Options{NoCompression: true}

// someRowsArrived matches what a failure says of the rows that came before
// it, when there were some.
var someRowsArrived = regexp.MustCompile(`\([1-9][0-9,]* rows? had arrived\)`)

// lostAmongRows fails the test unless the text, a warning or an error of a
// lost connection, says rows had arrived before it: a connection lost before
// the first row is another case, and a test of the one must not pass on the
// other.
func lostAmongRows(t *testing.T, text string) {
	t.Helper()
	if !someRowsArrived.MatchString(text) {
		t.Errorf("the connection was not lost among the rows: the text does not say how many had arrived: %s", text)
	}
}

// retried runs the cube and returns the result with the warnings of the
// attempts that were tried again.
func (c *cube) retried(t *testing.T) (engine.RunResult, []string, error) {
	t.Helper()
	return c.retriedUnder(context.Background(), t)
}

// retriedUnder is retried under a context of the test's.
func (c *cube) retriedUnder(ctx context.Context, t *testing.T) (engine.RunResult, []string, error) {
	t.Helper()
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(c.vars), Sink: sink, MinLevel: engine.LevelInfo})
	result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: c.dir})
	var warnings []string
	for _, ev := range sink.list {
		if ev.Event != engine.EventAttemptRetried {
			continue
		}
		if ev.Level != engine.LevelWarn || ev.Pipeline == nil || *ev.Pipeline != "sales" || ev.RunID == nil {
			t.Errorf("a retried attempt's line is not a warning of the pipeline run: %+v", ev)
		}
		warnings = append(warnings, ev.Message)
	}
	return result, warnings, err
}

// never fails the test when a text scoot printed holds something that must
// stay out of a log: the statement, a cell's value or the password.
func never(t *testing.T, text string) {
	t.Helper()
	for _, secret := range []string{"EVALUATE", "region-", xmlatest.Password} {
		if strings.Contains(text, secret) {
			t.Errorf("the text holds %q: %s", secret, text)
		}
	}
}

// A connection dropped in the middle of a run is retried and the run
// succeeds (acceptance bar 4 of #123, the offline half): the chunk that
// lost its connection is read again on a new one, the failed attempt
// leaves none of its rows in the target, and the attempt is logged as a
// warning under an `event` value of its own, with its chunk value and its
// cause. An extract that is not chunked is read again as one chunk.
func TestAConnectionDroppedMidRunIsRetriedAndTheRunSucceeds(t *testing.T) {
	t.Parallel()
	const each = 3000
	t.Run("chunked", func(t *testing.T) {
		t.Parallel()
		c := newChunkedCubeOn(t, uncompressed, "1, 2, 3", "strategy: full\n")
		for _, month := range []string{"1", "2", "3"} {
			c.srv.Reply(monthOf(month), manyMonths(month, each))
		}
		c.srv.InTurn(monthOf("2"), cutHalfWay(manyMonths("2", each)), xmlatest.Turn{Document: manyMonths("2", each)})
		result, warnings, err := c.retried(t)
		p := succeeded(t, result, err)
		if p.RowsExtracted == nil || *p.RowsExtracted != 3*each {
			t.Errorf("the run extracted %v rows, want %d", p.RowsExtracted, 3*each)
		}
		got := c.f.Query("SELECT COUNT(*), COUNT(DISTINCT Region) FROM " + c.f.Table("sales"))[0]
		if mssql.Int(got[0]) != 3*each || mssql.Int(got[1]) != 3*each {
			t.Errorf("the target holds %d rows of %d regions, want %d of each", mssql.Int(got[0]), mssql.Int(got[1]), 3*each)
		}
		if len(warnings) != 1 {
			t.Fatalf("%d attempts were logged as retried, want 1: %q", len(warnings), warnings)
		}
		says(t, warnings[0], "attempt 1 of 3", "chunk 2", "connection", net.JoinHostPort(c.srv.Host(), fmt.Sprint(c.srv.Port())))
		lostAmongRows(t, warnings[0])
		never(t, warnings[0])
		if stats := c.srv.Stats(); stats.Statements != 4 {
			t.Errorf("the server saw %d statements, want 4", stats.Statements)
		}
	})
	t.Run("unchunked", func(t *testing.T) {
		t.Parallel()
		c := newCubeOn(t, uncompressed, "", "strategy: full\n")
		c.srv.InTurn(cubeStatement, cutHalfWay(manyMonths("1", each)), xmlatest.Turn{Document: manyMonths("1", each)})
		result, warnings, err := c.retried(t)
		succeeded(t, result, err)
		got := c.f.Query("SELECT COUNT(*), COUNT(DISTINCT Region) FROM " + c.f.Table("sales"))[0]
		if mssql.Int(got[0]) != each || mssql.Int(got[1]) != each {
			t.Errorf("the target holds %d rows of %d regions, want %d of each", mssql.Int(got[0]), mssql.Int(got[1]), each)
		}
		if len(warnings) != 1 {
			t.Fatalf("%d attempts were logged as retried, want 1: %q", len(warnings), warnings)
		}
		says(t, warnings[0], "attempt 1 of 3", "the extract")
		lostAmongRows(t, warnings[0])
		if strings.Contains(warnings[0], "chunk") {
			t.Errorf("the warning of an extract that is not chunked names a chunk: %s", warnings[0])
		}
		never(t, warnings[0])
	})
}

// What a failed extract says, for each failure the spec's section 13 lists,
// and what it never holds. A failure that was never retried carries no
// attempt count.
func TestAFailedExtractSaysWhatAnOnCallEngineerNeeds(t *testing.T) {
	t.Parallel()
	const each = 3000
	noRole := xmlatest.Error{Code: 0xC1180001, Description: "Either the user, 'FAKE\\reader', does not have access to the 'Sales' database, or the database does not exist."}
	unknown := xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}
	conflict := xmlatest.Error{Code: 0xC11C0009, Description: "The operation was cancelled because of locking conflicts."}
	for name, tc := range map[string]struct {
		// turns are what the fake does with chunk value 2's statement.
		turns    []xmlatest.Turn
		says     []string
		warnings int
		// lost is how many of the attempts, from the first, lost their
		// connection among the rows.
		lost int
		// badBlock, when set, is the compression block of the first turn's
		// reply that does not decompress.
		badBlock int
	}{
		// As the operating page has it: a bad response, which names the
		// compression block by its number, and is not retried.
		"a compressed reply that cannot be decompressed": {
			[]xmlatest.Turn{{Document: manyMonths("2", each)}},
			[]string{"chunk value 2", "compression block 2 (", "does not decompress", " rows had arrived)"}, 0, 0, 2,
		},
		"an error before the schema block": {
			[]xmlatest.Turn{{Document: xmlatest.Fault(unknown)}},
			[]string{"chunk value 2", "0xC1010009", unknown.Description}, 0, 0, 0,
		},
		"a late error": {
			[]xmlatest.Turn{{Document: xmlatest.AfterRows(manyMonths("2", each), xmlatest.Exception(unknown))}},
			[]string{"chunk value 2", "0xC1010009", unknown.Description, "3,000 rows had arrived"}, 0, 0, 0,
		},
		"a database that cannot be opened": {
			[]xmlatest.Turn{{Document: xmlatest.Fault(noRole)}},
			[]string{"chunk value 2", "0xC1180001", noRole.Description, "database does not exist, or the account has no role on it"}, 0, 0, 0,
		},
		"a connection lost on every attempt": {
			[]xmlatest.Turn{cutHalfWay(manyMonths("2", each))},
			[]string{"chunk value 2", "after 3 attempts", "connection to %addr"}, 2, 3, 0,
		},
		"a lock conflict on every attempt": {
			[]xmlatest.Turn{{Document: xmlatest.AfterRows(manyMonths("2", each), xmlatest.Exception(conflict))}},
			[]string{"chunk value 2", "after 3 attempts", "0xC11C0009", conflict.Description, "3,000 rows had arrived"}, 2, 0, 0,
		},
		"a retry that meets another failure": {
			[]xmlatest.Turn{cutHalfWay(manyMonths("2", each)), {Document: xmlatest.Fault(unknown)}},
			[]string{"chunk value 2", "after 2 attempts", "0xC1010009", unknown.Description}, 1, 1, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var opts xmlatest.Options
			if tc.lost > 0 {
				opts = uncompressed
			}
			c := newChunkedCubeOn(t, opts, "1, 2, 3", "strategy: full\n")
			c.srv.Reply(monthOf("1"), manyMonths("1", 2))
			c.srv.Reply(monthOf("3"), manyMonths("3", 2))
			c.srv.InTurn(monthOf("2"), tc.turns...)
			if tc.badBlock > 0 {
				c.srv.ReplyWithBadBlock(monthOf("2"), tc.turns[0].Document, tc.badBlock)
			}
			result, warnings, err := c.retried(t)
			message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
			if tc.badBlock > 0 {
				lostAmongRows(t, message)
			}
			addr := net.JoinHostPort(c.srv.Host(), fmt.Sprint(c.srv.Port()))
			for _, want := range tc.says {
				says(t, message, strings.ReplaceAll(want, "%addr", addr))
			}
			if tc.warnings == 0 && strings.Contains(message, "attempt") {
				t.Errorf("a failure that was never retried counts attempts: %s", message)
			}
			if len(warnings) != tc.warnings {
				t.Errorf("%d attempts were logged as retried, want %d: %q", len(warnings), tc.warnings, warnings)
			}
			never(t, message)
			for i, warning := range warnings {
				never(t, warning)
				if i < tc.lost {
					lostAmongRows(t, warning)
				}
			}
			if tc.lost > len(warnings) {
				lostAmongRows(t, message)
			}
			if exists(t, c.f, "sales") {
				t.Error("the target was created")
			}
		})
	}
}

// A source that cannot be connected to is tried again by a run, since the
// first connection is the first chunk's: an instance that is restarting
// comes back. When it does not, the error gives the host and port, says
// "after 3 attempts" and gives the last attempt's cause. Plan tries once.
func TestARunTriesAnSSASSourceThatCannotBeConnectedToThreeTimes(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serve(cubeMonths, []string{"1", "north", "1"})
	// A port nothing listens on: the one a listener just gave up.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	file := filepath.Join(c.dir, "sources", "cube.yaml")
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(text), fmt.Sprintf("port: %d", c.srv.Port()), fmt.Sprintf("port: %d", gone), 1)
	if err := os.WriteFile(file, []byte(moved), 0o644); err != nil {
		t.Fatal(err)
	}

	result, warnings, err := c.retried(t)
	message := failedPipeline(t, result, err, engine.BlockSourceUnreachable).Error.Message
	says(t, message, fmt.Sprintf("127.0.0.1:%d", gone), "after 3 attempts", "connection refused")
	if len(warnings) != 2 {
		t.Errorf("%d attempts were logged as retried, want 2: %q", len(warnings), warnings)
	}
	for _, warning := range warnings {
		says(t, warning, "of 3", "connection refused")
	}
	if planned := planned(t, c.plan(t), "sales"); planned.Block == nil || strings.Contains(planned.Block.Message, "attempt") {
		t.Errorf("plan: %+v, want the source blocked as unreachable after one attempt", planned.Block)
	}
}

// A refused login is not retried: the server sees one bad login. The error
// gives the account as DOMAIN\user and a hint to check the account and its
// password, and never the password.
func TestARefusedLoginIsNotRetriedAndNamesTheAccount(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.vars["CUBE_PASSWORD"] = "not-the-password"
	result, warnings, err := c.retried(t)
	message := failedPipeline(t, result, err, engine.BlockSourceUnreachable).Error.Message
	says(t, message, `FAKE\reader`, "Check the account and its password")
	if strings.Contains(message, "not-the-password") || strings.Contains(message, "attempt") {
		t.Errorf("the error holds the password or an attempt count: %s", message)
	}
	if stats := c.srv.Stats(); stats.Refusals != 1 || len(warnings) != 0 {
		t.Errorf("the server refused %d logins and %d attempts were retried, want 1 and 0", stats.Refusals, len(warnings))
	}
}
