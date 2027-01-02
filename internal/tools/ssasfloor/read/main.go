// Read is one read of the SSAS read floor (docs/maintainers/benchmarks.md):
// the statement on its standard input, through scoot's extract stage, in a
// process of its own. It prints what the read took and what landed as a line
// of JSON.
//
// The same source is built twice: in this checkout, and laid over a checkout
// of the release the floor is measured against (scripts/ssas-runner/
// floor-build.sh). So it may use only what both have of the packages it
// imports, and it asks for nothing: each build reads on its own default path.
// The one thing this checkout's build can be told that the release's cannot
// is the response encoding, the key response_encoding of an SSAS source
// (-response-encoding, in asks.go), which the release does not have: its
// build is made with the tag scoot_floor_release, and refuses the flag
// (asks_release.go).
//
// A third build, of this checkout with the tag scoot_readsplit, also says
// where the read's time went and records the reply (split_on.go). Its file
// is in no other build, so it may use what the release does not have.
//
// The account is SCOOT_TEST_SSAS_USER and SCOOT_TEST_SSAS_PASSWORD, as the
// live suite's is.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
)

// commit is the commit of scoot this was built from, set by the build with
// -X main.commit.
var commit = "not recorded"

// request is one read: the server, the statement and whether what landed is
// summed up after the clock has stopped.
type request struct {
	host               string
	port               int    // or
	instance           string // which the SQL Server Browser gives the port of
	database           string
	user, password     string
	statement          string
	language           string // dax or mdx
	digest             bool
	temporaryDirectory string // DuckDB's
	// record, when set, is the file the reply is written to as it arrived
	// below its decode stage, for the floor to play back. Only the build
	// that measures records (split_on.go).
	record string
	// responseEncoding, when set, is the value of the source's key
	// response_encoding: binary or text. Empty, the key is not set, and
	// the read is on the build's default path.
	responseEncoding string
}

// result is what the floor's program reads back (ssasfloor.reading).
type result struct {
	Commit  string  `json:"commit"`
	DuckDB  string  `json:"duckdb"`
	Rows    int64   `json:"rows"`
	Columns int     `json:"columns"`
	Seconds float64 `json:"seconds"` // from opening the connection to the last row landed
	// What the process held at most, DuckDB's table in it, until the last row
	// landed: the digest comes after.
	PeakMemory int64  `json:"peak_memory"`
	Digest     string `json:"digest,omitempty"`
	// Split and Below are the build's that measures, which is made with the
	// tag scoot_readsplit (split_on.go), and nil from any other.
	Split *split `json:"split,omitempty"`
	Below *below `json:"below,omitempty"`
}

// split is where a read's time went: how often the read was found in each
// of its parts, by a goroutine that looked about every millisecond, from
// opening the connection to the last row landed.
type split struct {
	// Samples is how many times it looked. Parts are all of them, by the
	// part the reading goroutine was in: wire, unseal, decompress, xml,
	// tokens, values, batch, handing and other.
	Samples int64            `json:"samples"`
	Parts   map[string]int64 `json:"parts"`
	// DuckDB is the other side of the hand-off, for the samples of the
	// extract alone: waiting for a batch, copying one into its chunk, or at
	// DuckDB's own work.
	DuckDB map[string]int64 `json:"duckdb"`
	// Spans are the seconds of connect, open and extract.
	Spans map[string]float64 `json:"spans"`
}

// below is the statement's reply as it arrived below its decode stage, on a
// read that sums up what landed: the digest of its frames and of the sizes
// of its DIME records, in the form of a recording.
type below struct {
	SHA256  string `json:"sha256"`
	Type    string `json:"type"`
	Bytes   int64  `json:"bytes"` // of the frames' plaintext
	Frames  int    `json:"frames"`
	Records int    `json:"records"`
}

func main() {
	r := request{user: os.Getenv("SCOOT_TEST_SSAS_USER"), password: os.Getenv("SCOOT_TEST_SSAS_PASSWORD")}
	flag.StringVar(&r.host, "host", "localhost", "the server")
	flag.IntVar(&r.port, "port", 0, "its port, or")
	flag.StringVar(&r.instance, "instance", "", "its instance")
	flag.StringVar(&r.database, "database", "", "the database")
	flag.StringVar(&r.language, "language", "mdx", "the statement's language, mdx or dax")
	flag.BoolVar(&r.digest, "digest", false, "sum up the extract table, after the clock has stopped")
	flag.StringVar(&r.record, "record", "", "the file to record the reply in, as it arrived below its decode stage; the build that measures alone")
	flag.StringVar(&r.responseEncoding, "response-encoding", "", "the source's key response_encoding, binary or text; empty leaves it unset, which is all the release's build takes")
	flag.Parse()
	if err := run(r); err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(1)
	}
}

func run(r request) error {
	statement, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	r.statement = string(statement)
	if r.temporaryDirectory, err = os.MkdirTemp("", "ssas-floor-"); err != nil {
		return err
	}
	defer os.RemoveAll(r.temporaryDirectory)
	res, err := read(context.Background(), r)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(res)
}

// read does what a run's extract stage does with an SSAS statement: connect,
// open the statement, and stage its rows in the extract table of a DuckDB
// opened as a run opens one. An attempt that is tried again fails the read:
// its time would be of two.
func read(ctx context.Context, r request) (result, error) {
	res := result{Commit: commit}
	measured, err := measure(r)
	if err != nil {
		return res, err
	}
	defer measured.end()
	db, err := duck.Open(ctx, duck.Options{TempDir: r.temporaryDirectory})
	if err != nil {
		return res, err
	}
	defer db.Close()
	res.DuckDB = db.Version

	declared := &project.SSASSource{
		Host: literal(r.host), Database: literal(r.database), User: literal(r.user), Password: literal(r.password),
		ChunkConnections: 4, TimeLimitMinutes: 30,
	}
	if r.instance != "" {
		declared.Instance = literal(r.instance)
	} else {
		declared.Port = literal(r.port)
	}
	if err := asks(declared, r.responseEncoding); err != nil {
		return res, err
	}
	src := &project.Source{Name: "cube", Type: project.SourceSSAS, SSAS: declared}
	lookup := func(string) (string, bool) { return "", false }
	var retried atomic.Pointer[extract.Retry] // told from any goroutine of the read
	progress := extract.Progress{Retried: func(again extract.Retry) { retried.Store(&again) }}

	started := time.Now()
	measured.begins(spanConnect)
	conn, err := extract.Connect(ctx, db, src, lookup, extract.ConnectOptions{Retry: true, Progress: progress})
	if err != nil {
		return res, err
	}
	defer conn.Close()
	measured.begins(spanOpen)
	query, err := conn.Open(ctx, extract.Query{Statement: r.statement, Language: r.language}, extract.Options{Progress: progress})
	if err != nil {
		return res, err
	}
	res.Columns = len(query.Columns())
	measured.begins(spanExtract)
	res.Rows, err = query.Extract(ctx, "extract")
	res.Seconds = time.Since(started).Seconds()
	measured.begins(spanDone)
	if err != nil {
		return res, err
	}
	if err := measured.result(&res); err != nil {
		return res, err
	}
	if again := retried.Load(); again != nil {
		return res, fmt.Errorf("an attempt was tried again, so the time is not of one read: %w", again.Err)
	}
	if res.PeakMemory, err = peakMemory(); err != nil {
		return res, err
	}
	if r.digest {
		res.Digest, err = digest(ctx, db)
	}
	return res, err
}

// digest sums up the extract table: its columns and their types, its rows,
// and each row's MD5 as text, added up, so that the order the rows landed in
// does not count. MD5 and not DuckDB's own hash, which another version of
// DuckDB may compute otherwise.
func digest(ctx context.Context, db *duck.DB) (string, error) {
	var d string
	err := db.QueryRowContext(ctx, `SELECT md5(string_agg(column_name || ' ' || data_type, ', ' ORDER BY column_index)) || ' ' ||
			(SELECT count(*)::VARCHAR || ' ' || coalesce(sum(md5_number_lower(e::VARCHAR)), 0)::VARCHAR FROM "extract" AS e)
		FROM duckdb_columns() WHERE table_name = 'extract'`).Scan(&d)
	return d, err
}

func literal[T string | int](v T) project.Value[T] {
	return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}}
}
