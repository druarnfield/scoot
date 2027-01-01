// Scoot's side of the measurement of the two SSAS readers (#548): one
// statement read in a process of its own.
//
//	-mode extract  the extract stage as a pipeline run has it: connect, open
//	               the statement, and stage its rows in the extract table of
//	               a DuckDB opened as a run opens one
//	-mode client   the XMLA client alone: each row read and, with -out,
//	               written as text to a tab-separated file through a 4 MiB
//	               buffer, as the reference writes one; with no -out, dropped
//
//	-mode link     no statement: the TCP connect round trip to the server's
//	               port, -connects times
//
// With -compress the client asks for compressed responses (#550): "xpress"
// reads them with the research's decoder, "xpress-copies" with the decoder
// that copies in runs. With -digest the rows read are summed up after the
// clock has stopped: the SHA-256 of the client's text, or DuckDB's hash of
// the extract table, which does not depend on the rows' order.
//
// The account is SCOOT_TEST_SSAS_USER and SCOOT_TEST_SSAS_PASSWORD.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla"
)

const timeLimit = 2 * time.Hour

// commit is the commit of scoot this program was built from, set by the
// build with -X main.commit.
var commit = "not recorded"

type result struct {
	Reader     string  `json:"reader"`
	Variant    string  `json:"variant"`
	Rows       int64   `json:"rows"`
	Columns    int     `json:"columns"`
	OutBytes   int64   `json:"out_bytes"`
	Connect    float64 `json:"connect_s"`
	FirstRow   float64 `json:"first_row_s"` // until the statement's schema block is read
	Total      float64 `json:"total_s"`
	Wire       int64   `json:"wire_bytes"` // received on the sockets, sealed
	Sent       int64   `json:"sent_bytes"`
	PeakRate   int64   `json:"peak_bytes_a_second"` // the most received in one second of the clock
	Compress   string  `json:"compress,omitempty"`
	Compressed string  `json:"compressed_messages,omitempty"`
	Rate       float64 `json:"rate_mbit,omitempty"`
	Commit     string  `json:"commit"`
	Build      string  `json:"build"` // "0.3.2" as released, or "decode": 0.3.2 with the decode stage
	Digest     string  `json:"digest,omitempty"`
	OS         string  `json:"os"`
	RTT        float64 `json:"connect_rtt_ms,omitempty"` // -mode link: the middle
	RTTMin     float64 `json:"connect_rtt_min_ms,omitempty"`
	DuckDB     string  `json:"duckdb"`
	Procs      int     `json:"gomaxprocs"`
	procStat
}

type target struct {
	host, instance, database, user, password string
	port                                     int
}

// counted is a socket that counts what it receives and sends.
type counted struct {
	net.Conn
	n, sent *atomic.Int64
	bucket  *bucket
}

// bucket holds what all the sockets receive to a rate: a read that takes the
// count past what the rate allows so far sleeps until it is allowed. The
// server is held back by TCP, as a slower link would hold it.
type bucket struct {
	mu      sync.Mutex
	rate    float64 // bytes a second
	started time.Time
	taken   float64
}

func (b *bucket) take(n int) {
	if b == nil || n == 0 {
		return
	}
	b.mu.Lock()
	if b.started.IsZero() {
		b.started = time.Now()
	}
	b.taken += float64(n)
	// Never more than a tenth of a second of credit from an idle stretch.
	earliest := time.Since(b.started).Seconds() - 0.1
	if at := b.taken / b.rate; at < earliest {
		b.taken = earliest * b.rate
	}
	wait := time.Duration((b.taken/b.rate - time.Since(b.started).Seconds()) * float64(time.Second))
	b.mu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}

func (c counted) Read(p []byte) (int, error) {
	// Small reads under a rate, so that the bucket and not the buffer sets
	// the pace.
	if c.bucket != nil && len(p) > 64<<10 {
		p = p[:64<<10]
	}
	n, err := c.Conn.Read(p)
	c.bucket.take(n)
	c.n.Add(int64(n))
	return n, err
}

func (c counted) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.sent.Add(int64(n))
	return n, err
}

// peakRate watches the count of bytes received and gives, when stopped, the
// most it grew by in one second.
func peakRate(n *atomic.Int64) (stop func() int64) {
	done, out := make(chan struct{}), make(chan int64)
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var peak, last int64
		for {
			select {
			case <-tick.C:
				now := n.Load()
				peak, last = max(peak, now-last), now
			case <-done:
				out <- peak
				return
			}
		}
	}()
	return func() int64 { close(done); return <-out }
}

// link times TCP connects to the server's port, one after another.
func link(t target, connects int) (res result, err error) {
	var ms []float64
	for range connects {
		at := time.Now()
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(t.host, strconv.Itoa(t.port)), 10*time.Second)
		if err != nil {
			return res, err
		}
		ms = append(ms, float64(time.Since(at).Microseconds())/1000)
		conn.Close()
		time.Sleep(50 * time.Millisecond)
	}
	slices.Sort(ms)
	res.RTT, res.RTTMin = ms[len(ms)/2], ms[0]
	return res, nil
}

func main() {
	var t target
	flag.StringVar(&t.host, "host", "localhost", "the server")
	flag.IntVar(&t.port, "port", 0, "its port, or")
	flag.StringVar(&t.instance, "instance", "", "its instance")
	flag.StringVar(&t.database, "database", "", "the database")
	statementFile := flag.String("statement", "", "the file of the statement")
	language := flag.String("language", "dax", "dax or mdx")
	mode := flag.String("mode", "extract", "extract or client")
	out := flag.String("out", "", "client: the tab-separated file")
	tmp := flag.String("tmp", "", "extract: DuckDB's temp directory")
	variant := flag.String("variant", "", "what this read is called in the result")
	jsonOut := flag.String("json", "", "the file the result is written to")
	profile := flag.String("cpuprofile", "", "a CPU profile of the read")
	compress := flag.String("compress", "", "xpress or xpress-copies: ask for compressed responses")
	digest := flag.Bool("digest", false, "sum up the rows read, after the clock has stopped")
	connects := flag.Int("connects", 20, "link: how many connects")
	rate := flag.Float64("rate", 0, "hold what is received to this many Mbit/s")
	flag.Parse()
	fail(askFor(*compress))
	t.user, t.password = os.Getenv("SCOOT_TEST_SSAS_USER"), os.Getenv("SCOOT_TEST_SSAS_PASSWORD")

	var statement []byte
	var err error
	if *mode != "link" {
		statement, err = os.ReadFile(*statementFile)
		fail(err)
	}
	if *profile != "" {
		f, err := os.Create(*profile)
		fail(err)
		fail(pprof.StartCPUProfile(f))
		defer f.Close()
	}
	var received, sent atomic.Int64
	var shaped *bucket
	if *rate > 0 {
		shaped = &bucket{rate: *rate * 1e6 / 8}
	}
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return counted{conn, &received, &sent, shaped}, nil
	}
	var res result
	peak := peakRate(&received)
	switch *mode {
	case "extract":
		res, err = extractStage(dial, t, string(statement), *language, *tmp, *digest)
	case "client":
		res, err = clientAlone(dial, t, string(statement), *out, *digest)
	case "link":
		res, err = link(t, *connects)
	default:
		err = errors.New("-mode is extract, client or link")
	}
	res.PeakRate = peak()
	pprof.StopCPUProfile()
	fail(err)
	res.Compressed, err = compressedOrFail(*compress)
	fail(err)
	res.Rate = *rate
	res.Reader, res.Variant, res.Wire, res.Sent, res.Procs = "scoot", *variant, received.Load(), sent.Load(), runtime.GOMAXPROCS(0)
	res.Compress, res.OS, res.Build, res.Commit = *compress, runtime.GOOS, build, commit
	if res.Variant == "" {
		res.Variant = *mode
	}
	res.procStat = readProcStat()
	b, _ := json.Marshal(res)
	if *jsonOut != "" {
		fail(os.WriteFile(*jsonOut, b, 0o644))
	}
	fmt.Println(string(b))
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "scootread:", err)
		os.Exit(1)
	}
}

func literal[T string | int](v T) project.Value[T] {
	return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}}
}

// extractStage is what a run's extract stage does with an SSAS statement.
func extractStage(dial ssas.Dial, t target, statement, language, tmp string, digest bool) (res result, err error) {
	ctx := ssas.WithDial(context.Background(), dial)
	db, err := duck.Open(ctx, duck.Options{TempDir: tmp})
	if err != nil {
		return res, err
	}
	defer db.Close()
	res.DuckDB = db.Version
	declared := &project.SSASSource{
		Host: literal(t.host), Database: literal(t.database), User: literal(t.user), Password: literal(t.password),
		ChunkConnections: 4, TimeLimitMinutes: int(timeLimit / time.Minute),
	}
	if t.instance != "" {
		declared.Instance = literal(t.instance)
	} else {
		declared.Port = literal(t.port)
	}
	src := &project.Source{Name: "cube", Type: project.SourceSSAS, SSAS: declared}
	lookup := func(string) (string, bool) { return "", false }

	started := time.Now()
	conn, err := extract.Connect(ctx, db, src, lookup, extract.ConnectOptions{Retry: true})
	if err != nil {
		return res, err
	}
	defer conn.Close()
	res.Connect = time.Since(started).Seconds()
	query, err := conn.Open(ctx, extract.Query{Statement: statement, Language: language}, extract.Options{})
	if err != nil {
		return res, err
	}
	res.FirstRow, res.Columns = time.Since(started).Seconds(), len(query.Columns())
	res.Rows, err = query.Extract(ctx, "extract")
	res.Total = time.Since(started).Seconds()
	if err == nil && digest {
		// Each row's hash, summed: the same for the same rows in any order.
		err = db.QueryRowContext(ctx, `SELECT count(*)::VARCHAR || ' rows, ' || coalesce(sum(hash(e)::HUGEINT), 0)::VARCHAR FROM "extract" AS e`).Scan(&res.Digest)
	}
	return res, err
}

// clientAlone reads the statement's rows with the XMLA client and nothing
// else of scoot.
func clientAlone(dial ssas.Dial, t target, statement, out string, digest bool) (res result, err error) {
	ctx := context.Background()
	cfg := xmla.Config{Host: t.host, Port: t.port, Instance: t.instance, Database: t.database, User: t.user, Password: t.password, Dial: dial}
	if domain, user, ok := strings.Cut(t.user, `\`); ok {
		cfg.Domain, cfg.User = domain, user
	}
	started := time.Now()
	conn, err := xmla.Open(ctx, cfg)
	if err != nil {
		return res, err
	}
	defer conn.Close()
	res.Connect = time.Since(started).Seconds()
	rows, err := conn.Query(ctx, statement)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	res.FirstRow, res.Columns = time.Since(started).Seconds(), len(rows.Columns())

	var file *os.File
	var w *bufio.Writer
	if out != "" {
		if file, err = os.Create(out); err != nil {
			return res, err
		}
		defer file.Close()
		w = bufio.NewWriterSize(file, 4<<20)
	}
	sum := sha256.New()
	var line []byte
	for rows.Next() {
		res.Rows++
		if w == nil && !digest {
			continue
		}
		line = line[:0]
		for i, v := range rows.Row() {
			if i > 0 {
				line = append(line, '\t')
			}
			line = appendText(line, v)
		}
		line = append(line, '\n')
		res.OutBytes += int64(len(line))
		if digest {
			sum.Write(line)
		}
		if w == nil {
			continue
		}
		if _, err := w.Write(line); err != nil {
			return res, err
		}
	}
	if err := rows.Err(); err != nil {
		return res, err
	}
	if w != nil {
		if err := w.Flush(); err != nil {
			return res, err
		}
		if err := file.Sync(); err != nil {
			return res, err
		}
	}
	res.Total = time.Since(started).Seconds()
	if digest {
		res.Digest = hex.EncodeToString(sum.Sum(nil))
	}
	return res, nil
}

// appendText writes a cell as text; a null is empty.
func appendText(b []byte, v xmla.Value) []byte {
	if v.Text != "" {
		return append(b, v.Text...)
	}
	switch v.Kind {
	case xmla.Int:
		return strconv.AppendInt(b, v.Int, 10)
	case xmla.Float:
		return strconv.AppendFloat(b, v.Float, 'g', -1, 64)
	case xmla.Time:
		return v.Time.AppendFormat(b, "2006-01-02 15:04:05")
	case xmla.Bool:
		return strconv.AppendBool(b, v.Bool)
	}
	return append(b, v.Str...)
}
