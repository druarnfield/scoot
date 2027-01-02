package ssas_test

// The seam: a chunked extract read from the fake server into a DuckDB
// table (ADR 0011, and the SSAS spec #123, sections 6 and 9).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// chunkOf is the statement of one chunk value here.
func chunkOf(value int) string { return fmt.Sprintf("EVALUATE c%d", value) }

// chunked is an extract of n chunks, valued from 0, read from the fake.
func chunked(srv *xmlatest.Server, n int) *ssas.Chunked {
	c := &ssas.Chunked{
		Connections: 4,
		TimeLimit:   time.Hour,
		Open:        func(ctx context.Context) (*ssas.Connection, error) { return ssas.Open(ctx, config(srv)) },
	}
	for i := range n {
		c.Chunks = append(c.Chunks, ssas.Chunk{Value: ssas.ChunkValue{Type: "integer", Text: fmt.Sprint(i)}, Statement: chunkOf(i)})
	}
	return c
}

// read begins and stages the extract in a new DuckDB.
func read(t *testing.T, srv *xmlatest.Server, c *ssas.Chunked) (*duck.DB, int64, error) {
	t.Helper()
	db := duckDB(t)
	first, err := c.Begin(context.Background(), open(t, srv))
	if err != nil {
		return db, 0, err
	}
	n, err := c.Stage(context.Background(), first, db, "extract", ssas.Staging{Names: serverNames(first)})
	return db, n, err
}

// rowsFrom is a rowset of n rows of ids, numbered from start.
func rowsFrom(start, n int) string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = row(ids, fmt.Sprint(start+i))
	}
	return xmlatest.Rowset(ids, rows...)
}

// Every row of every chunk is in the extract table once, whichever chunk's
// statement put it there, and each finished chunk is reported with its rows.
// From a server that compresses its replies and from one with compression
// switched off, whose plain replies are read by the same reader for good.
func TestEveryRowOfEveryChunkIsStagedOnce(t *testing.T) {
	const chunks, each = 7, 5000
	for form, opts := range map[string]xmlatest.Options{"compressed": {}, "plain": {NoCompression: true}} {
		t.Run(form, func(t *testing.T) {
			srv := xmlatest.Start(t, opts)
			for i := range chunks {
				srv.Reply(chunkOf(i), rowsFrom(i*each, each))
			}
			c := chunked(srv, chunks)
			var mu sync.Mutex
			finished := map[string]int64{}
			c.Finished = func(value ssas.ChunkValue, rows int64, took time.Duration) {
				mu.Lock()
				defer mu.Unlock()
				finished[value.String()] = rows
				if took <= 0 {
					t.Errorf("chunk %s took %s", value, took)
				}
			}
			db, n, err := read(t, srv, c)
			if err != nil {
				t.Fatal(err)
			}
			if n != chunks*each {
				t.Errorf("Stage read %d rows, want %d", n, chunks*each)
			}
			got := table(t, db, "SELECT count(*), count(DISTINCT id), min(id), max(id) FROM extract")[0]
			if want := []string{"35000", "35000", "0", "34999"}; !equal(got, want) {
				t.Errorf("the extract table: count, distinct, min, max = %v, want %v", got, want)
			}
			if len(finished) != chunks || finished["0"] != each || finished["6"] != each {
				t.Errorf("the finished chunks: %v", finished)
			}
			stats := srv.Stats()
			if stats.Connections > 4 || stats.Statements != chunks {
				t.Errorf("the server saw %d statements on %d connections, want %d on at most 4", stats.Statements, stats.Connections, chunks)
			}
			if compressed := stats.CompressedReplies > 0; compressed != (form == "compressed") {
				t.Errorf("%d of the server's %d replies were compressed", stats.CompressedReplies, stats.Replies)
			}
		})
	}
}

func equal(a, b []string) bool { return strings.Join(a, "|") == strings.Join(b, "|") }

// The time limit applies to each chunk's statement, not to the extract:
// three chunks that each answer within the limit are read one after
// another for longer than it.
func TestTheTimeLimitIsOfEachChunksStatement(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	for i := range 3 {
		srv.ReplyAfter(chunkOf(i), rowsFrom(i, 1), 1200*time.Millisecond)
	}
	c := chunked(srv, 3)
	c.Connections, c.TimeLimit = 1, 3*time.Second
	started := time.Now()
	_, n, err := read(t, srv, c)
	if err != nil || n != 3 {
		t.Fatalf("Stage read %d rows, %v; want 3 rows", n, err)
	}
	if took := time.Since(started); took < c.TimeLimit {
		t.Fatalf("the extract took %s, which does not pass the limit of %s: the test shows nothing", took, c.TimeLimit)
	}
}

// A chunk whose statement runs past the time limit is stopped and fails the
// extract, naming its chunk value and saying so; it is the first chunk's
// too, while the server is silent and while its rows are being read.
func TestAChunkPastItsTimeLimitFailsTheExtract(t *testing.T) {
	head, _, _ := strings.Cut(rowsFrom(0, 3), "</xsd:schema>")
	head += "</xsd:schema>"
	for name, tc := range map[string]struct {
		late  int
		stall string
	}{
		"the first chunk, silent":   {0, ""},
		"the first chunk, mid-rows": {0, head},
		"a later chunk, silent":     {2, ""},
		"a later chunk, mid-rows":   {2, head},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := xmlatest.Start(t, xmlatest.Options{})
			for i := range 4 {
				srv.Reply(chunkOf(i), rowsFrom(i, 1))
			}
			srv.Stall(chunkOf(tc.late), tc.stall)
			c := chunked(srv, 4)
			c.TimeLimit = 3 * time.Second
			started := time.Now()
			// The connection the first chunk is read on is the caller's,
			// and is closed here; the extract closes those it opened.
			conn, err := ssas.Open(context.Background(), config(srv))
			if err != nil {
				t.Fatal(err)
			}
			first, err := c.Begin(context.Background(), conn)
			if err == nil {
				_, err = c.Stage(context.Background(), first, duckDB(t), "extract", ssas.Staging{Names: serverNames(first)})
			}
			conn.Close()
			var limit *ssas.TimeLimitError
			var chunk *ssas.ChunkError
			if !errors.As(err, &limit) || !errors.Is(err, context.DeadlineExceeded) || limit.Limit != c.TimeLimit {
				t.Fatalf("the error is %v, want the time limit's", err)
			}
			if !errors.As(err, &chunk) || chunk.Value.String() != fmt.Sprint(tc.late) {
				t.Errorf("the error names %+v, want chunk value %d: %v", chunk, tc.late, err)
			}
			if !strings.Contains(err.Error(), "time limit of 3s") || strings.Contains(err.Error(), "EVALUATE") {
				t.Errorf("the error: %v", err)
			}
			if took := time.Since(started); took > 30*time.Second {
				t.Errorf("the extract ended after %s", took)
			}
			srv.AwaitDisconnect(t)
		})
	}
}
