// Scoot's extract stage over one SSAS statement, as a pipeline run has it
// (ticket #578, from the harness of #548 and #550): connect, open the
// statement, and stage its rows in the extract table of a DuckDB opened as a
// run opens one. A process does one of two things:
//
//	-statement F   times the one statement and writes a line of JSON
//	-dir D -dump O lands every dax-*.statement and mdx-*.statement of D, one
//	               after another, and writes each cell of each extract table
//	               to O, a line of JSON a cell: DuckDB's column type and the
//	               value as the driver hands it back
//
// With -reply the replies are asked as compressed text ("xpress") or as
// compressed binary XML ("sx-xpress"), which the throwaway binary reader
// then reads under the whole of scoot; with -rulings both readers land what
// #551 ruled. The account is SCOOT_TEST_SSAS_USER and SCOOT_TEST_SSAS_PASSWORD.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
)

var commit = "not recorded"

type result struct {
	Reader   string  `json:"reader"`
	Variant  string  `json:"variant"`
	Rows     int64   `json:"rows"`
	Columns  int     `json:"columns"`
	Connect  float64 `json:"connect_s"`
	FirstRow float64 `json:"first_row_s"` // until the statement's columns are known
	Total    float64 `json:"total_s"`     // until the last row is in the extract table
	Reply    string  `json:"reply,omitempty"`
	Seen     string  `json:"messages_seen,omitempty"`
	Commit   string  `json:"commit"`
	Build    string  `json:"build"`
	Digest   string  `json:"digest,omitempty"`
	OS       string  `json:"os"`
	DuckDB   string  `json:"duckdb"`
	procStat
}

type target struct {
	host, database, user, password string
	port                           int
}

func literal[T string | int](v T) project.Value[T] {
	return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}}
}

// land is what a run's extract stage does with an SSAS statement. With dump
// it then writes the extract table's cells.
func land(t target, statement, language, tmp string, digest bool, dump func(db *duck.DB) error) (res result, err error) {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{TempDir: tmp})
	if err != nil {
		return res, err
	}
	defer db.Close()
	res.DuckDB = db.Version
	declared := &project.SSASSource{
		Host: literal(t.host), Database: literal(t.database), User: literal(t.user), Password: literal(t.password),
		Port: literal(t.port), ChunkConnections: 4, TimeLimitMinutes: 120,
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
	if err == nil && dump != nil {
		err = dump(db)
	}
	return res, err
}

type cell struct {
	Reading   string `json:"reading"`
	Statement string `json:"statement"`
	Row       *int   `json:"row,omitempty"`
	Col       *int   `json:"col,omitempty"`
	Name      string `json:"name,omitempty"`
	Declared  string `json:"declared,omitempty"` // DuckDB's column type
	Type      string `json:"type,omitempty"`     // the Go type the driver hands back
	Value     string `json:"value,omitempty"`
	Raw       string `json:"raw,omitempty"`
	Key       string `json:"key,omitempty"`
	Rows      *int   `json:"rows,omitempty"`
	Columns   *int   `json:"columns,omitempty"`
	Error     string `json:"error,omitempty"`
}

// keyed fills a cell from a value DuckDB's driver handed back, with the key
// the other readings of #573 and #578 use for the same value.
func keyed(c *cell, v any) {
	c.Type = fmt.Sprintf("%T", v)
	switch x := v.(type) {
	case nil:
		c.Type, c.Key = "null", "null"
	case int8, int16, int32, int64, int, uint8, uint16, uint32, uint64:
		c.Value = fmt.Sprint(x)
		c.Key = "i:" + c.Value
	case float32:
		bits := math.Float64bits(float64(x))
		c.Value, c.Raw, c.Key = strconv.FormatFloat(float64(x), 'g', -1, 32), fmt.Sprintf("%08x", math.Float32bits(x)), fmt.Sprintf("f:%016x", bits)
	case float64:
		c.Value, c.Raw, c.Key = strconv.FormatFloat(x, 'g', -1, 64), fmt.Sprintf("%016x", math.Float64bits(x)), fmt.Sprintf("f:%016x", math.Float64bits(x))
	case bool:
		c.Value = strconv.FormatBool(x)
		c.Key = "b:" + c.Value
	case time.Time:
		ticks := (x.Unix()+62135596800)*10_000_000 + int64(x.Nanosecond()/100)
		c.Value, c.Raw, c.Key = x.UTC().Format("2006-01-02T15:04:05.0000000"), fmt.Sprintf("ticks %d", ticks), "t:"+strconv.FormatInt(ticks, 10)
	case string:
		units := utf16.Encode([]rune(x))
		b := make([]byte, 2*len(units))
		for i, u := range units {
			binary.LittleEndian.PutUint16(b[2*i:], u)
		}
		sum := sha256.Sum256(b)
		c.Value = x
		if r := []rune(x); len(r) > 200 {
			c.Value = string(r[:200]) + "…"
		}
		c.Raw, c.Key = fmt.Sprintf("%d UTF-16 units", len(units)), fmt.Sprintf("s:%d:%s", len(units), hex.EncodeToString(sum[:8]))
	case []byte:
		c.Value, c.Key = hex.EncodeToString(x), "x:"+hex.EncodeToString(x)
	default:
		// A decimal, a UUID, an interval: as the driver prints it.
		s := fmt.Sprint(x)
		if st, ok := v.(fmt.Stringer); ok {
			s = st.String()
		}
		c.Value = s
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			n := s
			if strings.Contains(n, ".") {
				n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
			}
			if n == "-0" || n == "" {
				n = "0"
			}
			c.Key = "d:" + n
		} else {
			c.Key = "o:" + s
		}
	}
}

func dumper(enc *json.Encoder, reading, name string, most int) func(db *duck.DB) error {
	return func(db *duck.DB) error {
		rows, err := db.Query(`SELECT * FROM "extract" ORDER BY rowid`)
		if err != nil {
			return err
		}
		defer rows.Close()
		types, err := rows.ColumnTypes()
		if err != nil {
			return err
		}
		values, into := make([]any, len(types)), make([]any, len(types))
		for i := range values {
			into[i] = &values[i]
		}
		n := 0
		for rows.Next() {
			if err := rows.Scan(into...); err != nil {
				return err
			}
			if n < most {
				for i, v := range values {
					r, col := n, i
					c := cell{Reading: reading, Statement: name, Row: &r, Col: &col, Name: types[i].Name(), Declared: types[i].DatabaseTypeName()}
					keyed(&c, v)
					_ = enc.Encode(c)
				}
			}
			n++
		}
		cols := len(types)
		_ = enc.Encode(cell{Reading: reading, Statement: name, Rows: &n, Columns: &cols})
		return rows.Err()
	}
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "scootland:", err)
		os.Exit(1)
	}
}

func main() {
	var t target
	flag.StringVar(&t.host, "host", "localhost", "the server")
	flag.IntVar(&t.port, "port", 2383, "its port")
	flag.StringVar(&t.database, "database", "", "the database")
	statementFile := flag.String("statement", "", "the file of one statement, to time")
	dir := flag.String("dir", "", "a directory of statements, to land and dump")
	dump := flag.String("dump", "", "with -dir: the file of cells")
	reading := flag.String("reading", "scoot-landed", "with -dir: what the cells are called")
	tmp := flag.String("tmp", "", "DuckDB's temp directory")
	variant := flag.String("variant", "", "what this read is called in the result")
	jsonOut := flag.String("json", "", "the file the result is written to")
	reply := flag.String("reply", "", "xpress or sx-xpress: what the replies are asked as")
	ruled := flag.Bool("rulings", false, "land what #551 ruled")
	digest := flag.Bool("digest", false, "sum up the rows landed, after the clock has stopped")
	flag.Parse()
	fail(askFor(*reply, *ruled))
	t.user, t.password = os.Getenv("SCOOT_TEST_SSAS_USER"), os.Getenv("SCOOT_TEST_SSAS_PASSWORD")

	if *dir != "" {
		out, err := os.Create(*dump)
		fail(err)
		w := bufio.NewWriter(out)
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		files, _ := filepath.Glob(filepath.Join(*dir, "*.statement"))
		sort.Strings(files)
		for _, file := range files {
			name := strings.TrimSuffix(filepath.Base(file), ".statement")
			language, _, _ := strings.Cut(name, "-")
			if language != "dax" && language != "mdx" {
				continue
			}
			statement, err := os.ReadFile(file)
			fail(err)
			at := t
			if other, err := os.ReadFile(strings.TrimSuffix(file, ".statement") + ".database"); err == nil {
				at.database = strings.TrimSpace(string(other))
			}
			if _, err := land(at, string(statement), language, *tmp, false, dumper(enc, *reading, name, 200)); err != nil {
				_ = enc.Encode(cell{Reading: *reading, Statement: name, Error: err.Error()})
				fmt.Println(name+":", err)
			}
		}
		fail(w.Flush())
		fail(out.Close())
		return
	}

	statement, err := os.ReadFile(*statementFile)
	fail(err)
	language := "dax"
	if strings.HasSuffix(*statementFile, ".mdx") {
		language = "mdx"
	}
	res, err := land(t, string(statement), language, *tmp, *digest, nil)
	fail(err)
	res.Seen, err = typesOrFail()
	fail(err)
	res.Reader, res.Variant, res.Reply, res.OS, res.Build, res.Commit = "scoot", *variant, *reply, runtime.GOOS, build, commit
	res.procStat = readProcStat()
	b, _ := json.Marshal(res)
	if *jsonOut != "" {
		fail(os.WriteFile(*jsonOut, b, 0o644))
	}
	fmt.Println(string(b))
}
