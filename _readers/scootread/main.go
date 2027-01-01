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
// The account is SCOOT_TEST_SSAS_USER and SCOOT_TEST_SSAS_PASSWORD.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla"
)

const timeLimit = 2 * time.Hour

type result struct {
	Reader   string  `json:"reader"`
	Variant  string  `json:"variant"`
	Rows     int64   `json:"rows"`
	Columns  int     `json:"columns"`
	OutBytes int64   `json:"out_bytes"`
	Connect  float64 `json:"connect_s"`
	FirstRow float64 `json:"first_row_s"` // until the statement's schema block is read
	Total    float64 `json:"total_s"`
	Wire     int64   `json:"wire_bytes"` // received on the sockets, sealed
	DuckDB   string  `json:"duckdb"`
	Procs    int     `json:"gomaxprocs"`
	procStat
}

type target struct {
	host, instance, database, user, password string
	port                                     int
}

// counted is a socket that counts what it receives.
type counted struct {
	net.Conn
	n *atomic.Int64
}

func (c counted) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n.Add(int64(n))
	return n, err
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
	flag.Parse()
	t.user, t.password = os.Getenv("SCOOT_TEST_SSAS_USER"), os.Getenv("SCOOT_TEST_SSAS_PASSWORD")

	statement, err := os.ReadFile(*statementFile)
	fail(err)
	if *profile != "" {
		f, err := os.Create(*profile)
		fail(err)
		fail(pprof.StartCPUProfile(f))
		defer f.Close()
	}
	var received atomic.Int64
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return counted{conn, &received}, nil
	}
	var res result
	switch *mode {
	case "extract":
		res, err = extractStage(dial, t, string(statement), *language, *tmp)
	case "client":
		res, err = clientAlone(dial, t, string(statement), *out)
	default:
		err = errors.New("-mode is extract or client")
	}
	pprof.StopCPUProfile()
	fail(err)
	res.Reader, res.Variant, res.Wire, res.Procs = "scoot", *variant, received.Load(), runtime.GOMAXPROCS(0)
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

func literal[T string | int](v T) project.Value[T] { return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}} }

// extractStage is what a run's extract stage does with an SSAS statement.
func extractStage(dial ssas.Dial, t target, statement, language, tmp string) (res result, err error) {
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
	return res, err
}

// clientAlone reads the statement's rows with the XMLA client and nothing
// else of scoot.
func clientAlone(dial ssas.Dial, t target, statement, out string) (res result, err error) {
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
	var line []byte
	for rows.Next() {
		res.Rows++
		if w == nil {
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
