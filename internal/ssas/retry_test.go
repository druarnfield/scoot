package ssas_test

// The seam: a chunk that fails is read again (SSAS spec #123, sections 7
// and 9), from the fake server into a DuckDB table.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// retries records the attempts an extract was told it tries again.
type retries struct {
	mu   sync.Mutex
	list []ssas.Retry
}

func (r *retries) add(retry ssas.Retry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, retry)
}

// A later chunk whose connection is lost while its rows arrive is read
// again on a new connection. The attempt that failed leaves none of its
// rows: each row is in the extract table once. The extract is told of the
// attempt it tries again, with its chunk value and its own cause.
func TestAChunkThatLosesItsConnectionIsReadAgain(t *testing.T) {
	const chunks, each = 4, 20000
	srv := xmlatest.Start(t, xmlatest.Options{})
	for i := range chunks {
		srv.Reply(chunkOf(i), rowsFrom(i*each, each))
	}
	whole := rowsFrom(2*each, each)
	srv.InTurn(chunkOf(2), xmlatest.Turn{Document: whole[:len(whole)/2], Cut: true}, xmlatest.Turn{Document: whole})
	c := chunked(srv, chunks)
	var told retries
	c.Retried = told.add

	db, n, err := read(t, srv, c)
	if err != nil {
		t.Fatal(err)
	}
	if n != chunks*each {
		t.Errorf("Stage read %d rows, want %d", n, chunks*each)
	}
	got := table(t, db, "SELECT count(*), count(DISTINCT id) FROM extract")[0]
	if want := []string{"80000", "80000"}; !equal(got, want) {
		t.Errorf("the extract table: count, distinct = %v, want %v", got, want)
	}
	if stats := srv.Stats(); stats.Statements != chunks+1 || stats.Connections < 2 || stats.Connections > 5 {
		t.Errorf("the server saw %d statements on %d connections, want %d on 2 to 5", stats.Statements, stats.Connections, chunks+1)
	}
	if len(told.list) != 1 {
		t.Fatalf("the extract told of %d retried attempts, want 1: %+v", len(told.list), told.list)
	}
	retry := told.list[0]
	if retry.Value == nil || retry.Value.String() != "2" || retry.Attempt != 1 || retry.Err == nil || !strings.Contains(retry.Err.Error(), "connection") {
		t.Errorf("the retried attempt: %+v", retry)
	}
}

// lockConflict is the error a processing commit causes, which the client
// marks transient, and unknownName one no retry cures.
var (
	lockConflict = xmlatest.Error{Code: 0xC11C0009, Description: "The operation was cancelled because of locking conflicts."}
	unknownName  = xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}
)

// values are the chunk values the retried attempts were of, with each
// attempt's number, in the order told.
func (r *retries) values() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, retry := range r.list {
		value := "none"
		if retry.Value != nil {
			value = retry.Value.String()
		}
		out = append(out, fmt.Sprintf("%s#%d", value, retry.Attempt))
	}
	return strings.Join(out, " ")
}

// Each failure another attempt can cure is cured by one, wherever in the
// chunk it falls and whichever chunk it is: the first chunk, which creates
// the extract table, is read again as a later one is. Every row is in the
// table once.
func TestAFailureARetryCanCureIsRetried(t *testing.T) {
	const chunks, each = 3, 20000
	for name, failing := range map[string]func(whole string) xmlatest.Turn{
		"the connection lost before the schema block": func(string) xmlatest.Turn { return xmlatest.Turn{Cut: true} },
		"the connection lost among the rows": func(whole string) xmlatest.Turn {
			return xmlatest.Turn{Document: whole[:len(whole)/2], Cut: true}
		},
		"a lock conflict before the schema block": func(string) xmlatest.Turn {
			return xmlatest.Turn{Document: xmlatest.Fault(lockConflict)}
		},
		"a lock conflict after the last row": func(whole string) xmlatest.Turn {
			return xmlatest.Turn{Document: xmlatest.AfterRows(whole, xmlatest.Exception(lockConflict))}
		},
	} {
		for _, chunk := range []int{0, 2} {
			t.Run(fmt.Sprintf("%s, chunk %d", name, chunk), func(t *testing.T) {
				t.Parallel()
				srv := xmlatest.Start(t, xmlatest.Options{})
				for i := range chunks {
					srv.Reply(chunkOf(i), rowsFrom(i*each, each))
				}
				whole := rowsFrom(chunk*each, each)
				srv.InTurn(chunkOf(chunk), failing(whole), xmlatest.Turn{Document: whole})
				c := chunked(srv, chunks)
				var told retries
				c.Retried = told.add

				db, n, err := read(t, srv, c)
				if err != nil {
					t.Fatal(err)
				}
				got := table(t, db, "SELECT count(*), count(DISTINCT id) FROM extract")[0]
				if want := []string{"60000", "60000"}; n != chunks*each || !equal(got, want) {
					t.Errorf("Stage read %d rows and the extract table has count, distinct = %v, want %v", n, got, want)
				}
				if got, want := told.values(), fmt.Sprintf("%d#1", chunk); got != want {
					t.Errorf("the retried attempts: %s, want %s", got, want)
				}
				if stats := srv.Stats(); stats.Statements != chunks+1 {
					t.Errorf("the server saw %d statements, want %d", stats.Statements, chunks+1)
				}
			})
		}
	}
}

// A session the server no longer holds is a lost connection: the chunk
// that meets it is read again on a new one, and that counts as one of its
// two retries.
func TestAStaleSessionCountsAgainstTheChunksRetries(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.InTurn(chunkOf(0), xmlatest.Turn{Document: rowsFrom(0, 3), Before: srv.ForgetSessions})
	whole := rowsFrom(3, 20000)
	srv.InTurn(chunkOf(1), xmlatest.Turn{Document: whole[:len(whole)/2], Cut: true}, xmlatest.Turn{Document: whole})
	c := chunked(srv, 2)
	c.Connections = 1
	var told retries
	c.Retried = told.add

	_, n, err := read(t, srv, c)
	if err != nil || n != 20003 {
		t.Fatalf("Stage read %d rows, %v; want 20003", n, err)
	}
	if got, want := told.values(), "1#1 1#2"; got != want {
		t.Errorf("the retried attempts: %s, want %s", got, want)
	}
	if stats := srv.Stats(); stats.Connections != 3 || stats.Statements != 3 {
		t.Errorf("the server saw %d statements on %d connections, want 3 on 3", stats.Statements, stats.Connections)
	}
}

// A chunk whose retries are spent fails the extract. The error names its
// chunk value, says how many attempts were made and gives the last one's
// cause; the chunks in flight are cancelled, and no chunk is skipped.
func TestAChunkWhoseRetriesAreSpentFailsTheExtract(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	head, _, _ := strings.Cut(rowsFrom(0, 3), "</xsd:schema>")
	for i := range 6 {
		srv.Stall(chunkOf(i), head+"</xsd:schema>")
	}
	srv.Reply(chunkOf(0), rowsFrom(0, 3))
	srv.InTurn(chunkOf(2), xmlatest.Turn{Cut: true}, xmlatest.Turn{Document: xmlatest.Fault(lockConflict)})
	c := chunked(srv, 6)
	var told retries
	c.Retried = told.add

	conn, err := ssas.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.Begin(context.Background(), conn)
	if err == nil {
		_, err = c.Stage(context.Background(), first, duckDB(t), "extract", ssas.Staging{Names: serverNames(first)})
	}
	conn.Close()
	var (
		chunk    *ssas.ChunkError
		attempts *ssas.AttemptsError
	)
	if !errors.As(err, &chunk) || chunk.Value.String() != "2" {
		t.Fatalf("the error names %+v, want chunk value 2: %v", chunk, err)
	}
	if !errors.As(err, &attempts) || attempts.Attempts != 3 {
		t.Errorf("the error counts %+v, want 3 attempts: %v", attempts, err)
	}
	for _, want := range []string{"chunk value 2", "after 3 attempts", "0xC11C0009", lockConflict.Description} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q: %v", want, err)
		}
	}
	if got, want := told.values(), "2#1 2#2"; got != want {
		t.Errorf("the retried attempts: %s, want %s", got, want)
	}
	srv.AwaitDisconnect(t)
}

// A failure no retry can cure fails its chunk at once: the statement is
// sent once, nothing is told of a retry, and the error carries no attempt
// count.
func TestAFailureNoRetryCuresFailsTheChunkAtOnce(t *testing.T) {
	// Ten blocks or so of rows, compressed.
	const long = 20_000
	for name, tc := range map[string]struct {
		reply string
		// badBlock, when set, is the compression block of the reply that
		// does not decompress.
		badBlock int
		says     []string
	}{
		"a statement error before the schema block": {reply: xmlatest.Fault(unknownName), says: []string{"0xC1010009"}},
		"a statement error after the last row":      {reply: xmlatest.AfterRows(rowsFrom(9, 3), xmlatest.Exception(unknownName)), says: []string{"0xC1010009"}},
		"a response that breaks the protocol":       {reply: strings.Replace(rowsFrom(9, 3), "</row>", "</raw>", 1)},
		// What the operating page says of it: a bad response, which names
		// the compression block by its number, and is not retried.
		"a compression block among the rows that does not decompress": {
			reply: rowsFrom(9, long), badBlock: 3,
			says: []string{"compression block 3 (", "does not decompress", " rows had arrived)"},
		},
	} {
		for _, at := range []int{0, 2} {
			t.Run(fmt.Sprintf("%s, chunk %d", name, at), func(t *testing.T) {
				t.Parallel()
				srv := xmlatest.Start(t, xmlatest.Options{})
				for i := range 3 {
					srv.Reply(chunkOf(i), rowsFrom(i, 1))
				}
				srv.ReplyWithBadBlock(chunkOf(at), tc.reply, tc.badBlock)
				c := chunked(srv, 3)
				c.Connections = 1
				var told retries
				c.Retried = told.add
				_, _, err := read(t, srv, c)
				var (
					chunk    *ssas.ChunkError
					attempts *ssas.AttemptsError
				)
				if !errors.As(err, &chunk) || chunk.Value.String() != fmt.Sprint(at) {
					t.Fatalf("the error is %v, want chunk value %d's", err, at)
				}
				for _, want := range tc.says {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("the error does not say %q: %v", want, err)
					}
				}
				if tc.badBlock > 0 && strings.Contains(err.Error(), "(0 rows had arrived)") {
					t.Errorf("the failure came before the first row: %v", err)
				}
				if errors.As(err, &attempts) || strings.Contains(err.Error(), "attempt") {
					t.Errorf("the error counts attempts: %v", err)
				}
				if told.values() != "" {
					t.Errorf("retried attempts were told of: %s", told.values())
				}
				if stats := srv.Stats(); stats.Statements != at+1 {
					t.Errorf("the server saw %d statements, want %d", stats.Statements, at+1)
				}
			})
		}
	}
}

// A refused login is not retried, whichever connection meets it: one wrong
// password is one bad login for each connection opened, not three.
func TestARefusedLoginIsNotRetried(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(chunkOf(0), rowsFrom(0, 1))
	// The other chunks are answered once a login has been refused. The second
	// connection is opened only when there is a chunk for it, and the first
	// could otherwise read both before it had a turn.
	for i := 1; i < 3; i++ {
		srv.Stream(chunkOf(i), func(w io.Writer) error {
			for end := time.Now().Add(30 * time.Second); srv.Stats().Refusals == 0 && time.Now().Before(end); {
				time.Sleep(time.Millisecond)
			}
			_, err := io.WriteString(w, rowsFrom(i, 1))
			return err
		})
	}
	c := chunked(srv, 3)
	c.Connections = 2
	c.Open = func(ctx context.Context) (*ssas.Connection, error) {
		cfg := config(srv)
		cfg.Password = "not-the-password"
		return ssas.Open(ctx, cfg)
	}
	var told retries
	c.Retried = told.add
	_, _, err := read(t, srv, c)
	var e *xmla.Error
	if !errors.As(err, &e) || e.Kind != xmla.Refused {
		t.Fatalf("the error is %v, want a refused login", err)
	}
	if stats := srv.Stats(); stats.Refusals != 1 || told.values() != "" {
		t.Errorf("the server refused %d logins and %q was retried, want 1 and none", stats.Refusals, told.values())
	}

	cfg := config(srv)
	cfg.Password = "not-the-password"
	if _, err := ssas.OpenRetrying(context.Background(), cfg, told.add); !errors.As(err, &e) || e.Kind != xmla.Refused {
		t.Fatalf("the error of the first connection is %v, want a refused login", err)
	}
	if stats := srv.Stats(); stats.Refusals != 2 || told.values() != "" {
		t.Errorf("the server refused %d logins and %q was retried, want 2 and none", stats.Refusals, told.values())
	}
}

// Cancel and the time limit fail a chunk at once.
func TestACancelAndTheTimeLimitAreNotRetried(t *testing.T) {
	head, _, _ := strings.Cut(rowsFrom(0, 3), "</xsd:schema>")
	for name, limit := range map[string]time.Duration{"cancel": time.Hour, "the time limit": 2 * time.Second} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply(chunkOf(0), rowsFrom(0, 1))
			srv.Stall(chunkOf(1), head+"</xsd:schema>")
			c := chunked(srv, 2)
			c.TimeLimit = limit
			var told retries
			c.Retried = told.add
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if limit == time.Hour {
				time.AfterFunc(time.Second, cancel)
			}
			conn, err := ssas.Open(ctx, config(srv))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			first, err := c.Begin(ctx, conn)
			if err == nil {
				_, err = c.Stage(ctx, first, duckDB(t), "extract", ssas.Staging{Names: serverNames(first)})
			}
			if err == nil || told.values() != "" {
				t.Errorf("the extract ended with %v after retrying %q", err, told.values())
			}
			if stats := srv.Stats(); stats.Statements != 2 {
				t.Errorf("the server saw %d statements, want 2", stats.Statements)
			}
		})
	}
}

// An extract that is not chunked is read again as one chunk is, from its
// schema block or from its rows, and neither a retry nor its error names a
// chunk value.
func TestAnUnchunkedExtractIsRetriedAsOneChunk(t *testing.T) {
	whole := rowsFrom(0, 20000)
	cut := xmlatest.Turn{Document: whole[:len(whole)/2], Cut: true}
	for name, tc := range map[string]struct {
		turns []xmlatest.Turn
		told  string
		rows  int64
	}{
		"cured":     {[]xmlatest.Turn{{Cut: true}, cut, {Document: whole}}, "none#1 none#2", 20000},
		"not cured": {[]xmlatest.Turn{cut}, "none#1 none#2", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.InTurn(statement, tc.turns...)
			c := &ssas.Chunked{
				Whole: true, Chunks: []ssas.Chunk{{Statement: statement}}, TimeLimit: time.Hour,
				Open: func(ctx context.Context) (*ssas.Connection, error) { return ssas.Open(ctx, config(srv)) },
			}
			var told retries
			c.Retried = told.add
			c.Finished = func(ssas.ChunkValue, int64, time.Duration) { t.Error("a chunk was reported finished") }
			db, n, err := read(t, srv, c)
			if got := told.values(); got != tc.told {
				t.Errorf("the retried attempts: %s, want %s", got, tc.told)
			}
			if tc.rows == 0 {
				var chunk *ssas.ChunkError
				if err == nil || errors.As(err, &chunk) || !strings.Contains(err.Error(), "after 3 attempts") || strings.Contains(err.Error(), "chunk value") {
					t.Errorf("the error: %v", err)
				}
				if got := tables(t, db); len(got) != 0 {
					t.Errorf("the failed extract left tables: %v", got)
				}
				return
			}
			if err != nil || n != tc.rows {
				t.Fatalf("Stage read %d rows, %v; want %d", n, err, tc.rows)
			}
			if got := table(t, db, "SELECT count(*), count(DISTINCT id) FROM extract")[0]; !equal(got, []string{"20000", "20000"}) {
				t.Errorf("the extract table: count, distinct = %v", got)
			}
		})
	}
}

// held is what the DuckDB holds, in memory and in its spill files.
func held(t *testing.T, db *duck.DB) int64 {
	t.Helper()
	var bytes int64
	if err := db.QueryRow("SELECT sum(memory_usage_bytes) + sum(temporary_storage_bytes) FROM duckdb_memory()").Scan(&bytes); err != nil {
		t.Fatal(err)
	}
	return bytes
}

// Failed attempts leave nothing behind (acceptance check 17 of #123): with
// the statements run as the engine runs them, each chunk's an insert of its
// own on its own DuckDB connection, an extract whose every later chunk
// fails twice with nearly all its rows read holds each row once, and the
// DuckDB holds no more in memory and spill than after the same extract
// with no failure.
func TestFailedAttemptsLeaveNoRowsAndNoMemoryOrSpill(t *testing.T) {
	const chunks, each = 9, 60000
	read := func(failing bool) (rows []string, bytes int64, statements int) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		for i := range chunks {
			whole := rowsFrom(i*each, each)
			cut := xmlatest.Turn{Document: whole[:len(whole)*9/10], Cut: true}
			if !failing || i == 0 {
				srv.Reply(chunkOf(i), whole)
			} else {
				srv.InTurn(chunkOf(i), cut, cut, xmlatest.Turn{Document: whole})
			}
		}
		db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir(), MemoryLimit: "1GB"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		c := chunked(srv, chunks)
		first, err := c.Begin(context.Background(), open(t, srv))
		if err != nil {
			t.Fatal(err)
		}
		n, err := c.Stage(context.Background(), first, db, "extract", ssas.Staging{Names: serverNames(first)})
		if err != nil || n != chunks*each {
			t.Fatalf("Stage read %d rows, %v; want %d", n, err, chunks*each)
		}
		return table(t, db, "SELECT count(*), count(DISTINCT id) FROM extract")[0], held(t, db), srv.Stats().Statements
	}
	rows, clean, _ := read(false)
	again, failed, statements := read(true)
	if want := []string{"540000", "540000"}; !equal(rows, want) || !equal(again, want) {
		t.Errorf("the extract tables: count, distinct = %v and, with failed attempts, %v; want %v", rows, again, want)
	}
	if want := chunks + 2*(chunks-1); statements != want {
		t.Fatalf("the server saw %d statements, want %d: the attempts did not fail", statements, want)
	}
	t.Logf("held with no failure %d bytes, with 16 failed attempts %d bytes", clean, failed)
	if failed > clean+clean/4 {
		t.Errorf("the DuckDB holds %d bytes after failed attempts and %d after none", failed, clean)
	}
}

// The rows so far that an extract reports are rows it will keep: an attempt
// that fails takes the rows it had counted back, so a chunk that is read
// again is not counted twice.
func TestTheRowsSoFarLeaveOutAnAttemptThatFailed(t *testing.T) {
	const chunks, each = 3, 20000
	srv := xmlatest.Start(t, xmlatest.Options{})
	for i := range chunks {
		srv.Reply(chunkOf(i), rowsFrom(i*each, each))
	}
	// The second chunk's first attempt gives every row and then fails.
	late := xmlatest.AfterRows(rowsFrom(each, each), xmlatest.Exception(lockConflict))
	srv.InTurn(chunkOf(1), xmlatest.Turn{Document: late}, xmlatest.Turn{Document: rowsFrom(each, each)})
	c := chunked(srv, chunks)
	var told retries
	c.Retried = told.add

	var soFar atomic.Int64
	db := duckDB(t)
	conn := open(t, srv)
	ctx := duck.CountRows(context.Background(), &soFar)
	first, err := c.Begin(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.Stage(ctx, first, db, "extract", ssas.Staging{Names: serverNames(first)})
	if err != nil {
		t.Fatal(err)
	}
	if len(told.list) != 1 {
		t.Fatalf("the extract told of %d retried attempts, want 1", len(told.list))
	}
	if n != chunks*each || soFar.Load() != n {
		t.Errorf("Stage read %d rows and counted %d so far, want %d of each", n, soFar.Load(), chunks*each)
	}
}
