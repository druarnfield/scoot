// Command go-ora-round-trip reads probe tables on an Oracle database twice,
// through oracle_query as scoot reads them today and through go-ora, stages
// both in DuckDB and writes every difference to a Markdown file. It is a
// throwaway prototype for ticket #162: nothing here is meant to be kept.
//
// Its own output goes to the report file and to stderr, so that anything on
// stdout is go-ora's.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/duckdb/duckdb-go/v2"
	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

const prefix = "GORT_"

type runner struct {
	ctx  context.Context
	cfg  oracle.Config
	db   *duck.DB
	ext  *oracle.Database
	gos  map[string]*sql.DB // go-ora connections by option set
	out  *strings.Builder
	ver  int
	utf8 bool // the database character set is UTF-8
	seq  int
	made []string

	stats sinkStats
	notes []string
}

func main() {
	name := flag.String("name", "xe21", "the report's name: out/<name>.md")
	only := flag.String("only", "", "run only the sections named, comma separated")
	flag.Parse()
	r := &runner{ctx: context.Background(), gos: map[string]*sql.DB{}, out: &strings.Builder{}}
	err := r.run(*only)
	if werr := os.WriteFile("out/"+*name+".md", []byte(r.out.String()), 0o644); werr != nil {
		fmt.Fprintln(os.Stderr, werr)
	}
	r.dropAll()
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAILED:", err)
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func (r *runner) p(format string, args ...any) { fmt.Fprintf(r.out, format+"\n", args...) }

func cell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", "⏎")
	s = strings.ReplaceAll(s, "\r", "␍")
	return s
}

func (r *runner) table(head []string, rows [][]string) {
	if len(rows) == 0 {
		r.p("(none)\n")
		return
	}
	r.p("| %s |", strings.Join(head, " | "))
	r.p("|%s", strings.Repeat("---|", len(head)))
	for _, row := range rows {
		for i := range row {
			row[i] = cell(row[i])
		}
		r.p("| %s |", strings.Join(row, " | "))
	}
	r.p("")
}

// short shows a value: whole when small, else its start, length and hash.
func short(s string) string {
	if !utf8.ValidString(s) {
		return fmt.Sprintf("(not UTF-8) hex %x", s)
	}
	if len(s) <= 70 {
		return "`" + s + "`"
	}
	cut := 30
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return fmt.Sprintf("`%s…` (%d bytes, sha %.8x)", s[:cut], len(s), sha256.Sum256([]byte(s)))
}

func (r *runner) goDB(opts map[string]string) *sql.DB {
	keys := make([]string, 0, len(opts))
	real := map[string]string{}
	for k, v := range opts {
		keys = append(keys, k+"="+v)
		if k != clientZone {
			real[k] = v
		}
	}
	if *sinkMode {
		// The fetch size the Oracle read floor was set at (ticket #188).
		real["PREFETCH_ROWS"] = "1000"
	}
	sort.Strings(keys)
	key := strings.Join(keys, "&")
	if db, ok := r.gos[key]; ok {
		return db
	}
	db, err := sql.Open("oracle", r.goURL(real))
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(1)
	if _, keep := opts[clientZone]; !keep {
		// go-ora sets the session time zone to this machine's offset; the
		// extension's session is at UTC. One connection, so it holds.
		if _, err := db.ExecContext(r.ctx, "ALTER SESSION SET TIME_ZONE = '+00:00'"); err != nil {
			fmt.Fprintln(os.Stderr, "set session time zone:", err)
		}
	}
	r.gos[key] = db
	return db
}

func (r *runner) goURL(opts map[string]string) string {
	real := map[string]string{}
	for k, v := range opts {
		real[k] = v
	}
	if *fastLoginOff {
		real["FAST LOGIN"] = "FALSE"
	}
	return go_ora.BuildUrl(r.cfg.Host, r.cfg.Port, r.cfg.ServiceName, r.cfg.User, r.cfg.Password, real)
}

// clientZone, as an option, leaves the session time zone as go-ora set it.
const clientZone = "_session zone as go-ora sets it"

var (
	optClient = map[string]string{"SERVER LOCATION": "UTC", clientZone: "1"}
	optUTC    = map[string]string{"SERVER LOCATION": "UTC"}
	optNone   = map[string]string{}
	optSydney = map[string]string{"SERVER LOCATION": "Australia/Sydney"}
)

func (r *runner) goExec(sqlText string) error {
	_, err := r.goDB(optUTC).ExecContext(r.ctx, sqlText)
	return err
}

func (r *runner) goOne(sqlText string) string {
	var s sql.NullString
	if err := r.goDB(optUTC).QueryRowContext(r.ctx, sqlText).Scan(&s); err != nil {
		return "ERROR: " + firstLine(err)
	}
	return s.String
}

func firstLine(err error) string {
	s := strings.TrimSpace(err.Error())
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func (r *runner) run(only string) error {
	port, _ := strconv.Atoi(env("SCOOT_TEST_ORACLE_PORT", "11521"))
	r.cfg = oracle.Config{Host: env("SCOOT_TEST_ORACLE_HOST", "127.0.0.1"), Port: port,
		ServiceName: env("SCOOT_TEST_ORACLE_SERVICE", "XEPDB1"), User: env("SCOOT_TEST_ORACLE_USER", "system"),
		Password: os.Getenv("SCOOT_TEST_ORACLE_PASSWORD")}
	extn, ok := engine.LockedExtension("oracle_scanner")
	if !ok {
		return errors.New("oracle_scanner is not in the lock")
	}
	db, err := duck.Open(r.ctx, duck.Options{ExtensionDir: os.Getenv(engine.EnvExtensionDir), Extensions: []engine.Extension{extn}})
	if err != nil {
		return err
	}
	r.db = db
	if _, err := db.ExecContext(r.ctx, "SET TimeZone = 'UTC'"); err != nil {
		return err
	}
	if err := registerRows(r.ctx, db); err != nil {
		return err
	}
	r.ext, err = oracle.Connect(r.ctx, db, "ora", r.cfg)
	if err != nil {
		return fmt.Errorf("extension connect: %w", err)
	}
	if *noJSON {
		var keep []probe
		for _, p := range mainProbes {
			if p.typ != "JSON" {
				keep = append(keep, p)
			}
		}
		mainProbes = keep
	}
	if *rawDates {
		if err := registerRawDates(r.goDB(optUTC)); err != nil {
			return err
		}
		mainVariants = []variant{{label: "go-ora, option C (dates printed from their raw bytes)", opts: optUTC, dates: "C"}}
	}
	if *sinkMode {
		mainVariants = []variant{{label: "sink (scoot's decoders on the raw bytes, no SERVER LOCATION)", opts: optNone, dates: "S"}}
	}
	if err := r.goDB(optUTC).PingContext(r.ctx); err != nil {
		return fmt.Errorf("go-ora connect: %w", err)
	}

	goOraVersion := "?"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, m := range info.Deps {
			if m.Path == "github.com/sijms/go-ora/v3" {
				goOraVersion = m.Path + " " + m.Version
			}
		}
	}
	banner := r.goOne("SELECT VERSION_FULL FROM PRODUCT_COMPONENT_VERSION WHERE ROWNUM = 1")
	r.ver, _ = strconv.Atoi(strings.SplitN(banner, ".", 2)[0])
	charset := r.goOne("SELECT VALUE FROM NLS_DATABASE_PARAMETERS WHERE PARAMETER = 'NLS_CHARACTERSET'")
	r.utf8 = strings.Contains(charset, "UTF8")
	r.p("# go-ora against oracle_scanner: %s\n", flag.Lookup("name").Value)
	r.p("Written by `spikes/go-ora-round-trip`. Connected with host, port, service name, user and password only, through `go_ora.BuildUrl`.\n")
	r.table([]string{"what", "value"}, [][]string{
		{"go-ora", goOraVersion},
		{"go-ora URL options on every connection", map[bool]string{true: "`FAST LOGIN=FALSE`, without which v3 does not connect to this server", false: "none but the path's own"}[*fastLoginOff]},
		{"oracle_scanner", extn.Version},
		{"Oracle release", banner},
		{"database character set", charset},
		{"national character set", r.goOne("SELECT VALUE FROM NLS_DATABASE_PARAMETERS WHERE PARAMETER = 'NLS_NCHAR_CHARACTERSET'")},
		{"DBTIMEZONE", r.goOne("SELECT DBTIMEZONE FROM DUAL")},
		{"SESSIONTIMEZONE (go-ora session)", r.goOne("SELECT SESSIONTIMEZONE FROM DUAL")},
		{"SYSTIMESTAMP offset (the server's clock)", r.goOne("SELECT TO_CHAR(SYSTIMESTAMP, 'TZH:TZM') FROM DUAL")},
	})

	sections := []struct {
		name string
		run  func() error
	}{
		{"session", r.sectionSession},
		{"main", r.sectionMain},
		{"closers", r.sectionClosers},
		{"dates", r.sectionDates},
		{"sweep", func() error {
			if *sinkMode {
				return r.sectionSinkSweep()
			}
			return r.sectionSweep()
		}},
		{"bytes", func() error { return r.sectionBytes(charset) }},
		{"query", r.sectionQuery},
		{"v3", func() error {
			if *sinkMode {
				return nil // within the sink's own section
			}
			return r.sectionV3()
		}},
		{"sinkextra", func() error {
			if !*sinkMode {
				return nil
			}
			return r.sectionSinkExtra()
		}},
		{"cancel", func() error {
			if !*sinkMode {
				return nil
			}
			return r.sectionSinkCancel()
		}},
	}
	defer func() {
		if *sinkMode {
			r.p("## What the sink reads of this run did\n")
			r.p("%s.\n", r.stats)
			for _, n := range r.notes {
				r.p("- %s", n)
			}
		}
	}()
	for _, s := range sections {
		if only != "" && !strings.Contains(","+only+",", ","+s.name+",") {
			continue
		}
		fmt.Fprintln(os.Stderr, "section", s.name)
		if err := s.run(); err != nil {
			r.p("\n**SECTION %s FAILED: %s**\n", s.name, firstLine(err))
			return err
		}
	}
	return nil
}

// sectionSession compares the session each path gets.
func (r *runner) sectionSession() error {
	r.p("## The session each path gets\n")
	const q = `SELECT 'SESSIONTIMEZONE' AS P, SESSIONTIMEZONE AS V FROM DUAL UNION ALL SELECT PARAMETER, VALUE FROM NLS_SESSION_PARAMETERS ORDER BY 1`
	e, err := r.ext.Query(r.ctx, q)
	if err != nil {
		return err
	}
	g, err := r.goQuery(optClient, q)
	if err != nil {
		return err
	}
	gm := map[string]string{}
	for _, row := range g.rows {
		gm[fmt.Sprint(row[0])] = fmt.Sprint(row[1])
	}
	var rows [][]string
	for _, row := range e {
		k, v := fmt.Sprint(row[0]), fmt.Sprint(row[1])
		mark := ""
		if gm[k] != v {
			mark = "differs"
		}
		rows = append(rows, []string{k, v, gm[k], mark})
	}
	r.table([]string{"parameter", "extension", "go-ora, untouched", ""}, rows)
	_, zone := time.Now().Zone()
	r.p("This machine's offset is %+d seconds; go-ora sets the session time zone to it at login.\n", zone)
	r.p("")
	return nil
}

// ---- building probe tables ----

func (r *runner) build(t tableSpec) (source.OracleObject, []probe, error) {
	name := prefix + t.name
	_ = r.goExec("DROP TABLE " + name + " PURGE")
	var probes []probe
	rows := 0
	defs := []string{"ID NUMBER(4) NOT NULL"}
	for _, p := range t.probes {
		if p.since > r.ver {
			continue
		}
		probes = append(probes, p)
		defs = append(defs, p.name+" "+p.typ)
		rows = max(rows, len(p.values))
	}
	if err := r.goExec("CREATE TABLE " + name + " (" + strings.Join(defs, ", ") + ") TABLESPACE USERS"); err != nil {
		return source.OracleObject{}, nil, fmt.Errorf("create %s: %w", name, err)
	}
	r.made = append(r.made, name)
	for i := 0; i <= rows; i++ { // the last row is all NULL
		vals := []string{strconv.Itoa(i + 1)}
		for _, p := range probes {
			if i < len(p.values) {
				vals = append(vals, p.values[i])
			} else {
				vals = append(vals, "NULL")
			}
		}
		if err := r.goExec("INSERT INTO " + name + " VALUES (" + strings.Join(vals, ", ") + ")"); err != nil {
			return source.OracleObject{}, nil, fmt.Errorf("insert row %d of %s: %w", i+1, name, err)
		}
	}
	for _, p := range probes {
		if p.typ == "ROWID" || p.typ == "UROWID" {
			if err := r.goExec("UPDATE " + name + " SET " + p.name + " = ROWID WHERE ID < " + strconv.Itoa(rows+1)); err != nil {
				return source.OracleObject{}, nil, err
			}
		}
	}
	return source.OracleObject{Name: name}, probes, nil
}

func (r *runner) dropAll() {
	for _, name := range r.made {
		if db, ok := r.gos["SERVER LOCATION=UTC"]; ok {
			_, _ = db.ExecContext(context.Background(), "DROP TABLE "+name+" PURGE")
		}
	}
}

// ---- the go-ora rows as a DuckDB table function ----

type rowsSource struct {
	names []string
	types []duckdb.Type
	rows  [][]any
	pos   int
}

var sources sync.Map

func (s *rowsSource) ColumnInfos() []duckdb.ColumnInfo {
	out := make([]duckdb.ColumnInfo, len(s.names))
	for i, n := range s.names {
		info, _ := duckdb.NewTypeInfo(s.types[i])
		out[i] = duckdb.ColumnInfo{Name: n, T: info}
	}
	return out
}
func (s *rowsSource) Cardinality() *duckdb.CardinalityInfo { return nil }
func (s *rowsSource) Init()                                {}
func (s *rowsSource) FillChunk(chunk duckdb.DataChunk) error {
	n := 0
	for n < duckdb.GetDataChunkCapacity() && s.pos < len(s.rows) {
		for c, v := range s.rows[s.pos] {
			if err := chunk.SetValue(c, n, v); err != nil {
				return fmt.Errorf("column %s row %d (%T): %w", s.names[c], s.pos+1, v, err)
			}
		}
		n++
		s.pos++
	}
	return chunk.SetSize(n)
}

func registerRows(ctx context.Context, db *duck.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	key, _ := duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
	return duckdb.RegisterTableUDF(conn, "gora_rows", duckdb.ChunkTableFunction{
		Config: duckdb.TableFunctionConfig{Arguments: []duckdb.TypeInfo{key}},
		BindArguments: func(_ map[string]any, args ...any) (duckdb.ChunkTableSource, error) {
			s, ok := sources.Load(args[0])
			if !ok {
				return nil, errors.New("no such rows")
			}
			return s.(*rowsSource), nil
		},
	})
}

// goRows is a statement read through go-ora: each value as the driver gave
// it, with no Scan into a typed destination.
type goRows struct {
	names   []string
	types   []*sql.ColumnType
	rows    [][]any
	goTypes []string // the Go types met in each column, joined
	// Set by a read through the sink.
	meta     []string // each column as the go-ora copy describes it
	dateCols []bool   // the columns scoot's date decoder read
}

func (r *runner) goQuery(opts map[string]string, query string) (*goRows, error) {
	if *sinkMode {
		return r.sinkQuery(opts, query)
	}
	rows, err := r.goDB(opts).QueryContext(r.ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	g := &goRows{}
	if g.names, err = rows.Columns(); err != nil {
		return nil, err
	}
	if g.types, err = rows.ColumnTypes(); err != nil {
		return nil, err
	}
	seen := make([]map[string]bool, len(g.names))
	for i := range seen {
		seen[i] = map[string]bool{}
	}
	for rows.Next() {
		vals := make([]any, len(g.names))
		ptrs := make([]any, len(g.names))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		for i, v := range vals {
			if b, ok := v.([]byte); ok && b == nil && *nilBytesNull {
				vals[i], v = nil, nil
			}
			if v != nil {
				seen[i][fmt.Sprintf("%T", v)] = true
			}
		}
		g.rows = append(g.rows, vals)
	}
	for _, m := range seen {
		var ts []string
		for t := range m {
			ts = append(ts, t)
		}
		sort.Strings(ts)
		g.goTypes = append(g.goTypes, strings.Join(ts, "+"))
	}
	return g, rows.Err()
}

// stageRaw puts the rows in a DuckDB table, each column as the DuckDB type
// of the Go type the driver gave: a time.Time goes in as duckdb-go writes
// one, which is its instant.
func (r *runner) stageRaw(g *goRows, table string) error {
	g = expandDates(g)
	s := &rowsSource{names: g.names, rows: g.rows}
	for i := range g.names {
		t := duckdb.TYPE_VARCHAR
		switch g.goTypes[i] {
		case "[]uint8":
			t = duckdb.TYPE_BLOB
		case "time.Time":
			t = duckdb.TYPE_TIMESTAMP
		case "float32":
			t = duckdb.TYPE_FLOAT
		case "float64":
			t = duckdb.TYPE_DOUBLE
		case "bool":
			t = duckdb.TYPE_BOOLEAN
		case "int64":
			t = duckdb.TYPE_BIGINT
		case "string", "":
		default:
			for _, row := range g.rows {
				if row[i] != nil {
					row[i] = fmt.Sprint(row[i])
				}
			}
		}
		s.types = append(s.types, t)
	}
	r.seq++
	key := strconv.Itoa(r.seq)
	sources.Store(key, s)
	defer sources.Delete(key)
	_, err := r.db.ExecContext(r.ctx, fmt.Sprintf("CREATE OR REPLACE TABLE %s AS SELECT * FROM gora_rows('%s')", sqltext.DuckName(table), key))
	return err
}

func (r *runner) describe(table string) (names []string, types map[string]string, err error) {
	rows, err := r.db.QueryContext(r.ctx, "SELECT column_name, column_type FROM (DESCRIBE "+sqltext.DuckName(table)+")")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	types = map[string]string{}
	for rows.Next() {
		var n, t string
		if err := rows.Scan(&n, &t); err != nil {
			return nil, nil, err
		}
		names = append(names, n)
		types[n] = t
	}
	return names, types, rows.Err()
}

// ---- the two paths over a table ----

// staged is a table as one path left it after the check before writing.
type staged struct {
	label      string
	table      string
	err        error
	violations []definition.Violation
	caught     map[string]int // option B: rows its hidden column caught, by column
	notes      []string
}

func violationText(vs []definition.Violation, caught map[string]int) string {
	var parts []string
	for _, v := range vs {
		parts = append(parts, fmt.Sprintf("%s: %s, %d rows (%s)", v.Check.Column, v.Check.Kind, v.Rows, strings.Join(v.Values, "; ")))
	}
	var cols []string
	for c := range caught {
		cols = append(cols, c)
	}
	sort.Strings(cols)
	for _, c := range cols {
		if caught[c] > 0 {
			parts = append(parts, fmt.Sprintf("%s: hidden text column caught %d rows", c, caught[c]))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "<br>")
}

// extPath is today's path: ALL_TAB_COLUMNS, the generated SELECT through
// oracle_query, then the check before writing, which relabels the dates.
func (r *runner) extPath(obj source.OracleObject) (staged, []source.Column, definition.Definition, map[string]string) {
	st := staged{label: "extension (today)", table: "e_" + obj.Name}
	cols, err := r.ext.TableColumns(r.ctx, obj)
	if err != nil {
		st.err = err
		return st, nil, definition.Definition{}, nil
	}
	def, err := definition.FromOracleTable(cols)
	if err != nil {
		st.err = err
		return st, cols, def, nil
	}
	_, _ = r.db.ExecContext(r.ctx, "DROP TABLE IF EXISTS "+sqltext.DuckName(st.table))
	if _, err := r.ext.Stage(r.ctx, st.table, obj, cols); err != nil {
		st.err = err
		return st, cols, def, nil
	}
	_, types, err := r.describe(st.table)
	if err != nil {
		st.err = err
		return st, cols, def, nil
	}
	st.violations, st.err = pipelinerun.Check(r.ctx, r.db, st.table, def, nil)
	return st, cols, def, types
}

// variant is one way of reading a table through go-ora.
type variant struct {
	label string
	opts  map[string]string
	// dates: "asis" (binary, no relabel), "relabel" (binary, ADR 0003's
	// relabel run on it), "A" (every date as text), "B" (binary and a
	// hidden text column before 1582), "fields" (binary, rebuilt from its
	// fields in UTC before staging), "ltzraw" (as "asis", and a local time
	// zone column read without SYS_EXTRACT_UTC).
	dates string
	// rawJSON reads a JSON column as it is, not through JSON_SERIALIZE.
	rawJSON bool
}

const printedFormat = "'SYYYY-MM-DD HH24:MI:SS.FF9'"

func isDate(c source.Column) (digits int, local, ok bool) {
	if c.Type == "DATE" {
		return 0, false, true
	}
	return source.OracleTimestamp(c.Type)
}

func (r *runner) goPath(obj source.OracleObject, cols []source.Column, def definition.Definition, extTypes map[string]string, v variant) staged {
	st := staged{label: v.label, table: fmt.Sprintf("g%d_%s", r.seq+1, obj.Name), caught: map[string]int{}}
	var items, hidden []string
	twins := map[string]bool{}
	sink := v.dates == "S"
	isLOB := func(c source.Column) bool {
		return sink && (c.Type == "CLOB" || c.Type == "NCLOB" || c.Type == "BLOB")
	}
	for _, c := range cols {
		q := `"` + c.Name + `"`
		item := q
		if isLOB(c) {
			// The hidden column that tells an empty LOB from a NULL one.
			hidden = append(hidden, fmt.Sprintf(`NVL2(%s, 0, 1) AS "%s__N"`, q, c.Name))
		}
		switch {
		case sink && (c.Type == "ROWID" || strings.HasPrefix(c.Type, "UROWID")):
			item = "ROWIDTOCHAR(" + q + ")"
		case c.Type == "XMLTYPE":
			item = "XMLSERIALIZE(CONTENT " + q + " AS CLOB NO INDENT)"
		case c.Type == "JSON" && !v.rawJSON:
			item = "JSON_SERIALIZE(" + q + " RETURNING CLOB)"
		}
		if digits, local, ok := isDate(c); ok {
			inner := q
			if local && v.dates != "ltzraw" {
				inner = "SYS_EXTRACT_UTC(" + q + ")"
			}
			text := "TO_CHAR(" + inner + ", " + printedFormat + ")"
			if c.Type == "DATE" {
				text = "TO_CHAR(" + q + ", 'SYYYY-MM-DD HH24:MI:SS')"
			}
			switch {
			case v.dates == "C" && !strings.Contains(c.Type, "TIME ZONE"):
				// Binary, printed by scoot's own coder: every digit count.
				item = inner
			case digits > 6 || v.dates == "A":
				item = text
			case sink:
				// Binary; scoot's decoder gives the value or the companion text.
				item = inner
				twins[c.Name] = true
			case v.dates == "B":
				item = inner
				bound := "TIMESTAMP '1582-10-15 00:00:00'"
				if c.Type == "DATE" {
					bound = "DATE '1582-10-15'"
				}
				items = append(items, item+" AS "+q, fmt.Sprintf(`CASE WHEN %s < %s THEN %s END AS "%s__P"`, inner, bound, text, c.Name))
				twins[c.Name] = true
				continue
			default:
				item = inner
			}
		}
		items = append(items, item+" AS "+q)
	}
	items = append(items, hidden...)
	query := "SELECT " + strings.Join(items, ", ") + " FROM " + obj.Quoted()
	g, err := r.goQuery(v.opts, query)
	if err != nil {
		st.err = fmt.Errorf("go-ora read: %w (%s)", err, r.whichItems(v.opts, items, obj.Quoted()))
		return st
	}
	if v.dates == "fields" {
		for _, row := range g.rows {
			for i, val := range row {
				if t, ok := val.(time.Time); ok {
					row[i] = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
				}
			}
		}
	}
	raw := st.table + "_raw"
	if err := r.stageRaw(g, raw); err != nil {
		st.err = fmt.Errorf("staging go-ora's rows: %w", err)
		return st
	}
	_, rawTypes, _ := r.describe(raw)

	// The extract table: each column cast to the type the extension staged
	// it as, the dates as the variant says.
	godef := definition.Definition{Columns: append([]definition.Column(nil), def.Columns...)}
	var exprs []string
	for i, c := range cols {
		q := sqltext.DuckName(c.Name)
		expr := q
		if want := extTypes[c.Name]; want != "" && rawTypes[c.Name] != want {
			expr = "CAST(" + q + " AS " + want + ")"
		}
		if t := def.Columns[i].Type; sink && extTypes == nil && strings.HasPrefix(t, "decimal(") {
			// The extension's read failed, so there is no staged type to
			// copy: the cast is to the target's own decimal.
			expr = "CAST(" + q + " AS " + strings.ToUpper(t) + ")"
		}
		if isLOB(c) {
			empty := "''"
			if c.Type == "BLOB" {
				empty = "''::BLOB"
			}
			expr = fmt.Sprintf("CASE WHEN %s = '1' THEN NULL ELSE coalesce(%s, %s) END", sqltext.DuckName(c.Name+"__N"), expr, empty)
		}
		if digits, local, ok := isDate(c); ok {
			expr = q
			switch {
			case digits > 6:
				// As today: the printed text, parsed by the check.
			case v.dates == "A" || v.dates == "C":
				godef.Columns[i].OracleDate = definition.OraclePrinted
				if local {
					godef.Columns[i].OracleDate = definition.OraclePrintedUTC
				}
			case sink:
				twin := sqltext.DuckName(c.Name + "__P")
				var n int
				if err := r.db.QueryRowContext(r.ctx, fmt.Sprintf("SELECT count(%s) FROM %s", twin, sqltext.DuckName(raw))).Scan(&n); err != nil {
					st.err = err
					return st
				}
				st.caught[c.Name] = n
				if n > 0 {
					var texts sql.NullString
					_ = r.db.QueryRowContext(r.ctx, fmt.Sprintf("SELECT string_agg(%s, '; ') FROM %s", twin, sqltext.DuckName(raw))).Scan(&texts)
					st.notes = append(st.notes, fmt.Sprintf("%s: the companion column holds %s", c.Name, texts.String))
				}
				expr = fmt.Sprintf("CASE WHEN %s IS NULL THEN %s END", twin, q)
				if local {
					expr = "timezone('UTC', " + expr + ")"
				}
				godef.Columns[i].OracleDate = ""
			case v.dates == "B":
				twin := sqltext.DuckName(c.Name + "__P")
				parsed := "TRY_CAST(substr(ltrim(" + twin + "), 1, 26) AS TIMESTAMP)"
				var n int
				if err := r.db.QueryRowContext(r.ctx, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s IS NOT NULL AND (ltrim(%s) LIKE '-%%' OR %s IS NULL)",
					sqltext.DuckName(raw), twin, twin, parsed)).Scan(&n); err != nil {
					st.err = err
					return st
				}
				st.caught[c.Name] = n
				expr = fmt.Sprintf("CASE WHEN %s IS NULL THEN %s WHEN ltrim(%s) LIKE '-%%' THEN NULL ELSE %s END", twin, q, twin, parsed)
				if local {
					expr = "timezone('UTC', " + expr + ")"
				}
				godef.Columns[i].OracleDate = ""
			default:
				if local {
					expr = "timezone('UTC', " + q + ")"
				}
				if v.dates != "relabel" {
					godef.Columns[i].OracleDate = ""
				}
			}
		}
		exprs = append(exprs, expr+" AS "+q)
	}
	if sink {
		// The companion columns stay beside the extract's, for the report.
		for _, c := range cols {
			if twins[c.Name] {
				exprs = append(exprs, sqltext.DuckName(c.Name+"__P"))
			}
		}
	}
	_, _ = r.db.ExecContext(r.ctx, "DROP TABLE IF EXISTS "+sqltext.DuckName(st.table))
	create := func(exprs []string) error {
		_, err := r.db.ExecContext(r.ctx, fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM %s", sqltext.DuckName(st.table), strings.Join(exprs, ", "), sqltext.DuckName(raw)))
		return err
	}
	if err := create(exprs); err != nil {
		// Find the columns whose cast fails and leave them as they came.
		for i, c := range cols {
			if _, cerr := r.db.ExecContext(r.ctx, fmt.Sprintf("SELECT count(%s) FROM (SELECT %s FROM %s)", sqltext.DuckName(c.Name), exprs[i], sqltext.DuckName(raw))); cerr != nil {
				st.notes = append(st.notes, fmt.Sprintf("%s: the cast to %s fails: %s", c.Name, extTypes[c.Name], firstLine(cerr)))
				exprs[i] = sqltext.DuckName(c.Name)
			}
		}
		if err := create(exprs); err != nil {
			st.err = err
			return st
		}
	}
	if v.dates == "relabel" {
		// The relabel itself, whatever the check would say of the column,
		// to show where it puts each value.
		for _, d := range godef.OracleDates() {
			if strings.Contains(d.Using, "TRY_CAST(substr") {
				continue
			}
			if _, err := r.db.ExecContext(r.ctx, fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s SET DATA TYPE %s USING %s`,
				sqltext.DuckName(st.table), sqltext.DuckName(d.Check.Column), d.Type, d.Using)); err != nil {
				st.err = err
				return st
			}
			for i := range godef.Columns {
				if godef.Columns[i].Name == d.Check.Column {
					godef.Columns[i].OracleDate = ""
				}
			}
		}
	}
	st.violations, st.err = pipelinerun.Check(r.ctx, r.db, st.table, godef, nil)
	return st
}

// render is a DuckDB expression that prints a column so that two values
// print alike only when they are the same value.
func render(alias, col, typ string) string {
	q := alias + "." + sqltext.DuckName(col)
	switch {
	case typ == "BLOB":
		return "hex(" + q + ")"
	case typ == "VARCHAR":
		return q
	}
	return "CAST(" + q + " AS VARCHAR)"
}

// compare lists the cells of two staged tables that differ.
func (r *runner) compare(a, b staged) (rows [][]string, compared int, err error) {
	names, at, err := r.describe(a.table)
	if err != nil {
		return nil, 0, err
	}
	_, bt, err := r.describe(b.table)
	if err != nil {
		return nil, 0, err
	}
	for _, n := range names {
		if n == "ID" {
			continue
		}
		if _, ok := bt[n]; !ok {
			rows = append(rows, []string{n, "", "column missing", ""})
			continue
		}
		typeNote := ""
		if at[n] != bt[n] {
			typeNote = fmt.Sprintf(" (staged types differ: %s, %s)", at[n], bt[n])
		}
		ra, rb := render("a", n, at[n]), render("b", n, bt[n])
		q := fmt.Sprintf(`SELECT coalesce(CAST(a."ID" AS BIGINT), CAST(b."ID" AS BIGINT)), %[1]s, %[2]s, (%[1]s) IS DISTINCT FROM (%[2]s) FROM %[3]s a FULL JOIN %[4]s b ON CAST(a."ID" AS BIGINT) = CAST(b."ID" AS BIGINT) ORDER BY 1`,
			ra, rb, sqltext.DuckName(a.table), sqltext.DuckName(b.table))
		res, qerr := r.db.QueryContext(r.ctx, q)
		if qerr != nil {
			return nil, 0, qerr
		}
		for res.Next() {
			var id int64
			var va, vb sql.NullString
			var differs bool
			if err := res.Scan(&id, &va, &vb, &differs); err != nil {
				res.Close()
				return nil, 0, err
			}
			compared++
			if differs {
				rows = append(rows, []string{n + typeNote, strconv.FormatInt(id, 10), showNull(va), showNull(vb)})
			}
		}
		res.Close()
	}
	return rows, compared, nil
}

func showNull(s sql.NullString) string {
	if !s.Valid {
		return "NULL"
	}
	if s.String == "" {
		return "(empty)"
	}
	return short(s.String)
}

// roundTrip runs a table through the extension and through each variant,
// and writes the differences.
func (r *runner) roundTrip(t tableSpec, variants []variant) error {
	obj, probes, err := r.build(t)
	if err != nil {
		return err
	}
	var typs []string
	for _, p := range probes {
		typs = append(typs, p.typ)
	}
	r.p("### Table %s\n", t.name)
	r.p("Columns: %s.\n", strings.Join(typs, ", "))
	ext, cols, def, extTypes := r.extPath(obj)
	if ext.err != nil {
		r.p("- **extension (today)**: fails: %s", firstLine(ext.err))
		if cols == nil || len(def.Columns) == 0 {
			r.p("")
			return nil
		}
	} else {
		r.p("- **extension (today)**: check before writing: %s", violationText(ext.violations, nil))
	}
	for _, v := range variants {
		g := r.goPath(obj, cols, def, extTypes, v)
		if g.err != nil {
			r.p("- **%s**: fails: %s", v.label, firstLine(g.err))
			continue
		}
		for _, n := range g.notes {
			r.p("- **%s**: %s", v.label, n)
		}
		r.p("- **%s**: check before writing: %s", v.label, violationText(g.violations, g.caught))
		if ext.err != nil {
			continue
		}
		diffs, compared, err := r.compare(ext, g)
		if err != nil {
			r.p("  - comparing fails: %s", firstLine(err))
			continue
		}
		if v.dates == "S" {
			// A date the extension's check stops the run on and the sink gave
			// to its companion column is the same outcome, not a difference.
			stopped := map[string]bool{}
			for _, vi := range ext.violations {
				stopped[vi.Check.Column] = true
			}
			var kept [][]string
			both := 0
			for _, d := range diffs {
				if stopped[d[0]] && g.caught[d[0]] > 0 && d[3] == "NULL" {
					both++
					continue
				}
				kept = append(kept, d)
			}
			diffs = kept
			if both > 0 {
				r.p("  - %d cells stop the run on both paths: the extension's check before writing refuses the date, and the sink gave it to the companion column.", both)
			}
		}
		r.p("  - %d cells compared with the extension's, %d differ.\n", compared, len(diffs))
		if len(diffs) > 0 {
			if len(diffs) > 60 {
				r.p("  (first 60 shown)\n")
				diffs = diffs[:60]
			}
			r.table([]string{"column", "ID", "extension (today)", v.label}, diffs)
		}
	}
	r.p("")
	return nil
}

var mainVariants = []variant{
	{label: "go-ora, dates as they come, no relabel", opts: optUTC, dates: "asis"},
	{label: "go-ora, option A (every date as text)", opts: optUTC, dates: "A"},
}

func (r *runner) sectionMain() error {
	r.p("## Tables, read as a `table` pipeline reads them\n")
	r.p("Each table is read with the generated SELECT through `oracle_query`, staged and put through the check before writing (which relabels the dates), and read through go-ora with `SERVER LOCATION=UTC`, each column cast in DuckDB to the type the extension staged it as, and put through the same check. `XMLTYPE` is read through `XMLSERIALIZE` on both; `JSON` is read as it is by the extension and through `JSON_SERIALIZE(col RETURNING CLOB)` by go-ora.\n")
	tables := []tableSpec{{name: "MAIN", probes: mainProbes}, {name: "FLT", probes: floatProbes}, {name: "EMPTY", probes: emptyProbes}}
	if !r.utf8 {
		// The extension reads no CLOB here, so MAIN has nothing to compare:
		// the same cells without the CLOB and XMLTYPE columns.
		var nc []probe
		for _, p := range mainProbes {
			if p.typ != "CLOB" && p.typ != "XMLTYPE" {
				nc = append(nc, p)
			}
		}
		tables = append(tables, tableSpec{name: "MAINNC", probes: nc})
	}
	tables = append(tables, longTables...)
	tables = append(tables, emojiTables...)
	tables = append(tables, numberEdges...)
	for _, t := range tables {
		if err := r.roundTrip(t, mainVariants); err != nil {
			return err
		}
	}
	// What the empty LOBs and the ROWID are, said by Oracle itself.
	r.p("### Checks against Oracle's own answer\n")
	g, err := r.goQuery(optUTC, `SELECT ID, DBMS_LOB.GETLENGTH(BL) AS BL_LEN, BL, DBMS_LOB.GETLENGTH(CL) AS CL_LEN, CL, DBMS_LOB.GETLENGTH(NCL) AS NCL_LEN, NCL FROM `+prefix+`EMPTY ORDER BY ID`)
	if err != nil {
		r.p("empty LOBs through go-ora: fails: %s\n", firstLine(err))
	} else {
		var rows [][]string
		for _, row := range g.rows {
			rows = append(rows, []string{fmt.Sprint(row[0]), fmt.Sprint(row[1]), fmt.Sprintf("%#v", row[2]), fmt.Sprint(row[3]), fmt.Sprintf("%#v", row[4]), fmt.Sprint(row[5]), fmt.Sprintf("%#v", row[6])})
		}
		r.p("Empty LOBs through go-ora, beside the length Oracle gives (NULL length means a NULL LOB):\n")
		r.table([]string{"ID", "BLOB length", "go value", "CLOB length", "go value", "NCLOB length", "go value"}, rows)
	}
	r.lobCheck()
	g, err = r.goQuery(optUTC, `SELECT COUNT(*), SUM(CASE WHEN RID = ROWIDTOCHAR(RID) THEN 1 ELSE 0 END) FROM `+prefix+`MAIN WHERE RID IS NOT NULL`)
	if err == nil {
		g2, err2 := r.goQuery(optUTC, `SELECT RID, ROWIDTOCHAR(RID) FROM `+prefix+`MAIN WHERE RID IS NOT NULL`)
		same := 0
		if err2 == nil {
			for _, row := range g2.rows {
				if fmt.Sprint(row[0]) == fmt.Sprint(row[1]) {
					same++
				}
			}
			r.p("`ROWID` through go-ora against `ROWIDTOCHAR` read as text: %d of %d the same (go type %s).\n", same, len(g2.rows), g2.goTypes[0])
		} else {
			r.p("ROWID against ROWIDTOCHAR: fails: %s\n", firstLine(err2))
		}
	}
	return nil
}

// ---- dates ----

func (r *runner) sectionDates() error {
	r.p("## Dates\n")
	r.p("Every date is in five columns: `DATE`, `TIMESTAMP(6)`, `TIMESTAMP(9)`, and `TIMESTAMP(6)` and `(9) WITH LOCAL TIME ZONE` stored at +00:00. \"Oracle prints\" is `TO_CHAR` of the column (of `SYS_EXTRACT_UTC` of it for a local time zone), read as text. A path is right when what it would load is what Oracle prints. `SERVER LOCATION=Australia/Sydney` stands in for a server whose clock is at Sydney time: go-ora uses that option in place of the offset of `SYSTIMESTAMP`.\n")
	variants := []variant{
		{label: "asis/UTC", opts: optUTC, dates: "asis"},
		{label: "asis+relabel/UTC", opts: optUTC, dates: "relabel"},
		{label: "A/UTC", opts: optUTC, dates: "A"},
		{label: "B/UTC", opts: optUTC, dates: "B"},
		{label: "ltzraw/UTC", opts: optUTC, dates: "ltzraw"},
		{label: "asis/no option", opts: optNone, dates: "asis"},
		{label: "ltzraw/no option", opts: optNone, dates: "ltzraw"},
		{label: "asis/Sydney", opts: optSydney, dates: "asis"},
		{label: "fields/Sydney", opts: optSydney, dates: "fields"},
		{label: "A/Sydney", opts: optSydney, dates: "A"},
		{label: "asis/UTC, session zone left", opts: optClient, dates: "asis"},
		{label: "B/Sydney", opts: optSydney, dates: "B"},
	}
	if *sinkMode {
		variants = []variant{
			{label: "sink/no option", opts: optNone, dates: "S"},
			{label: "sink/Sydney", opts: optSydney, dates: "S"},
			{label: "sink/UTC", opts: optUTC, dates: "S"},
		}
		r.p("**This run is the raw sink**: `DATE` and `TIMESTAMP(0-6)` columns are read as binary (a local time zone column through `SYS_EXTRACT_UTC`) and decoded by scoot from the bytes the go-ora copy's sink hands over; a value the target cannot hold goes to a companion text column as Oracle prints it, shown as `[caught]`. `TIMESTAMP(7-9)` is read as text, as today.\n")
	}
	if *rawDates {
		variants = []variant{
			{label: "C/UTC", opts: optUTC, dates: "C"},
			{label: "C/no option", opts: optNone, dates: "C"},
			{label: "C/Sydney", opts: optSydney, dates: "C"},
			{label: "C/UTC, session zone left", opts: optClient, dates: "C"},
		}
		r.p("**This run is option C**: scoot's own coder is registered with `AddParameterCoder` for `DATE` and `TIMESTAMP` result columns and prints each value from Oracle's bytes; a local time zone column is read through `SYS_EXTRACT_UTC`, which makes it a `TIMESTAMP`. The text is parsed as today's `TIMESTAMP(7-9)` is.\n")
	}
	r.p("Paths: **ext** is today's. The go-ora paths are named `<dates>/<SERVER LOCATION>`: `asis` binary values with no relabel; `asis+relabel` the same with ADR 0003's relabel run on them; `A` every date read as `TO_CHAR` text and parsed as today's `TIMESTAMP(7-9)` is; `B` binary values and a hidden `CASE WHEN col < 1582-10-15 THEN TO_CHAR(col) END` column; `ltzraw` as `asis` with a local time zone column read without `SYS_EXTRACT_UTC`; `fields` as `asis` with each `time.Time` rebuilt from its fields in UTC before staging. `TIMESTAMP(9)` columns are read as text on every path, as today.\n")
	for _, t := range []tableSpec{{name: "DATES", probes: dateProbes(earlyDates)}, {name: "UNLOADABLE", probes: dateProbes(unloadableDates)}} {
		if err := r.datesTable(t, variants); err != nil {
			return err
		}
	}
	return nil
}

// loaded reads a staged table's column as text: a timestamp as its UTC wall
// clock with six digits, anything else as DuckDB prints it.
func (r *runner) loaded(st staged, col string) (map[int64]string, error) {
	_, types, err := r.describe(st.table)
	if err != nil {
		return nil, err
	}
	q := sqltext.DuckName(col)
	expr := "CAST(" + q + " AS VARCHAR)"
	switch types[col] {
	case "TIMESTAMP":
		expr = "strftime(" + q + ", '%Y-%m-%d %H:%M:%S.%f')"
	case "TIMESTAMP WITH TIME ZONE":
		expr = "strftime(timezone('UTC', " + q + "), '%Y-%m-%d %H:%M:%S.%f')"
	default:
		expr = "'[text] ' || " + expr
	}
	for _, v := range st.violations {
		if v.Check.Column == col {
			expr = "'[check stops the run] ' || " + expr
			break
		}
	}
	if _, companion := types[col+"__P"]; companion {
		p := sqltext.DuckName(col + "__P")
		expr = "CASE WHEN " + p + " IS NOT NULL THEN '[caught] ' || " + p + " ELSE " + expr + " END"
	} else if st.caught[col] > 0 {
		expr = "CASE WHEN " + q + " IS NULL THEN '[caught]' ELSE " + expr + " END"
	}
	rows, err := r.db.QueryContext(r.ctx, fmt.Sprintf(`SELECT CAST("ID" AS BIGINT), %s FROM %s`, expr, sqltext.DuckName(st.table)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var v sql.NullString
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		if v.Valid {
			out[id] = v.String
		} else {
			out[id] = "NULL"
		}
	}
	return out, rows.Err()
}

func (r *runner) datesTable(t tableSpec, variants []variant) error {
	obj, probes, err := r.build(t)
	if err != nil {
		return err
	}
	r.p("### Table %s\n", t.name)
	ext, cols, def, extTypes := r.extPath(obj)
	if ext.err != nil {
		return fmt.Errorf("extension path on %s: %w", t.name, ext.err)
	}
	paths := []staged{ext}
	ext.label = "ext"
	paths[0] = ext
	for _, v := range variants {
		paths = append(paths, r.goPath(obj, cols, def, extTypes, v))
	}
	if t.name == "DATES" {
		var failing []string
		for i := range earlyDates {
			if _, err := r.goQuery(optClient, fmt.Sprintf("SELECT SYS_EXTRACT_UTC(TL) FROM %s WHERE ID = %d", obj.Quoted(), i+1)); err != nil {
				failing = append(failing, fmt.Sprintf("%s (%s)", earlyDates[i], firstLine(err)))
			}
		}
		r.p("With the session time zone left as go-ora sets it (this machine's offset), `SYS_EXTRACT_UTC(TL)` fails on these rows, read one at a time: %s.\n", strings.Join(failing, "; "))
	}
	r.p("The check before writing, per path:\n")
	var vrows [][]string
	for _, p := range paths {
		if p.err != nil {
			vrows = append(vrows, []string{p.label, "FAILS: " + firstLine(p.err)})
		} else {
			vrows = append(vrows, []string{p.label, violationText(p.violations, p.caught)})
		}
	}
	r.table([]string{"path", "violations"}, vrows)

	for _, p := range probes {
		inner := p.name
		if strings.Contains(p.typ, "LOCAL") {
			inner = "SYS_EXTRACT_UTC(" + p.name + ")"
		}
		text := "TO_CHAR(" + inner + ", 'SYYYY-MM-DD HH24:MI:SS.FF6')"
		if p.typ == "DATE" {
			text = "NVL2(" + p.name + ", TO_CHAR(" + p.name + ", 'SYYYY-MM-DD HH24:MI:SS') || '.000000', NULL)"
		}
		truth, err := r.goQuery(optUTC, "SELECT ID, "+text+" FROM "+obj.Quoted()+" ORDER BY ID")
		if err != nil {
			return err
		}
		head := []string{"ID", "Oracle prints"}
		got := make([]map[int64]string, len(paths))
		wrong := make([]int, len(paths))
		for i, path := range paths {
			head = append(head, path.label)
			if path.err == nil {
				if got[i], err = r.loaded(path, p.name); err != nil {
					return err
				}
			}
		}
		var rows [][]string
		for _, tr := range truth.rows {
			id, _ := strconv.ParseInt(fmt.Sprint(tr[0]), 10, 64)
			want := "NULL"
			if tr[1] != nil {
				want = strings.TrimSpace(fmt.Sprint(tr[1]))
			}
			row := []string{fmt.Sprint(id), want}
			any := false
			for i := range paths {
				switch {
				case got[i] == nil:
					row = append(row, "-")
				case got[i][id] == want:
					row = append(row, "=")
				default:
					row = append(row, got[i][id])
					wrong[i]++
					any = true
				}
			}
			if any {
				rows = append(rows, row)
			}
		}
		// Leave out the paths that are right on every row.
		var right []string
		keep := []int{0, 1}
		for i, path := range paths {
			if got[i] != nil && wrong[i] == 0 {
				right = append(right, path.label)
			} else {
				keep = append(keep, i+2)
			}
		}
		pick := func(row []string) []string {
			out := make([]string, len(keep))
			for i, k := range keep {
				out[i] = row[k]
			}
			return out
		}
		head = pick(head)
		for i := range rows {
			rows[i] = pick(rows[i])
		}
		r.p("**%s `%s`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). %d rows in all. Right on every row: %s.\n", p.name, p.typ, len(truth.rows), strings.Join(right, ", "))
		r.table(head, rows)
	}
	return nil
}

// sectionSweep reads every day from Oracle 0001-01-01 to 1600-01-01 as a
// binary DATE through go-ora and compares its fields with the date Oracle
// prints. Nothing is created on the server.
func (r *runner) sectionSweep() error {
	r.p("## Every day from 0001-01-01 to 1600-01-01, binary through go-ora\n")
	for _, o := range []struct {
		label string
		opts  map[string]string
	}{{"SERVER LOCATION=UTC", optUTC}, {"SERVER LOCATION=Australia/Sydney", optSydney}} {
		rows, err := r.goDB(o.opts).QueryContext(r.ctx, `SELECT D, TO_CHAR(D, 'YYYY-MM-DD') FROM (SELECT DATE '0001-01-01' + (LEVEL - 1) AS D FROM DUAL CONNECT BY DATE '0001-01-01' + (LEVEL - 1) <= DATE '1600-01-01')`)
		if err != nil {
			return err
		}
		n, bad, badInstant := 0, []string{}, 0
		for rows.Next() {
			var d time.Time
			var text string
			if *rawDates {
				var raw any
				if err := rows.Scan(&raw, &text); err != nil {
					rows.Close()
					return err
				}
				n++
				if got := strings.TrimSpace(fmt.Sprint(raw)); len(got) < 10 || got[:10] != text {
					bad = append(bad, text+"→"+got)
				}
				continue
			}
			if err := rows.Scan(&d, &text); err != nil {
				rows.Close()
				return err
			}
			n++
			if got := fmt.Sprintf("%04d-%02d-%02d", d.Year(), int(d.Month()), d.Day()); got != text {
				bad = append(bad, text+"→"+got)
			}
			if u := d.UTC(); fmt.Sprintf("%04d-%02d-%02d", u.Year(), int(u.Month()), u.Day()) != text {
				badInstant++
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		r.p("- %s: %d days read. The `time.Time`'s own year, month and day differ from Oracle's printed date on %d: %s. The instant, which is what duckdb-go writes, is on another date than Oracle prints on %d days.", o.label, n, len(bad), strings.Join(bad, ", "), badInstant)
	}
	r.p("")
	return nil
}

// ---- bytes with no character ----

func (r *runner) sectionBytes(charset string) error {
	r.p("## Bytes the character set has no character for\n")
	tables := badUTF8()
	if !strings.Contains(charset, "UTF8") {
		tables = codePageBytes()
		r.p("Every byte from 0x80 to 0xFF, stored with `UTL_RAW.CAST_TO_VARCHAR2` in a `%s` database: row ID is byte − 0x7F, so 0x81 is ID 2, 0x8D ID 14, 0x8F ID 16, 0x90 ID 17, 0x9D ID 30.\n", charset)
	} else {
		r.p("Byte strings that are not UTF-8 (C3, FF, C328, EDA080, F0, 41C341, 80), stored with `UTL_RAW.CAST_TO_VARCHAR2` in a `%s` database.\n", charset)
	}
	for _, t := range tables {
		if err := r.roundTrip(t, mainVariants[:1]); err != nil {
			r.p("The probe table could not be built: %s\n", firstLine(err))
			continue
		}
		// What each path holds, in hex, for the first rows.
		for _, tbl := range []string{"e_" + prefix + t.name} {
			if t.name == "BYTESCL" {
				break
			}
			rows, err := r.db.QueryContext(r.ctx, fmt.Sprintf(`SELECT CAST("ID" AS BIGINT), hex(encode("VC")) FROM %s WHERE "VC" IS NOT NULL ORDER BY 1 LIMIT 40`, sqltext.DuckName(tbl)))
			if err != nil {
				r.p("reading %s: %s\n", tbl, firstLine(err))
				continue
			}
			var parts []string
			for rows.Next() {
				var id int64
				var h string
				_ = rows.Scan(&id, &h)
				parts = append(parts, fmt.Sprintf("%d:%s", id, h))
			}
			rows.Close()
			r.p("The extension's `VC` as UTF-8 bytes in hex, by ID (first 40): %s\n", strings.Join(parts, " "))
		}
		if t.name == "BYTESCL" {
			g, err := r.goQuery(optUTC, `SELECT b.ID, b.VC, c.CL FROM `+prefix+`BYTES b JOIN `+prefix+`BYTESCL c ON c.ID = b.ID WHERE b.VC IS NOT NULL ORDER BY 1`)
			if err != nil {
				r.p("go-ora: %s\n", firstLine(err))
				continue
			}
			differ := 0
			for _, row := range g.rows {
				if fmt.Sprint(row[1]) != fmt.Sprint(row[2]) {
					differ++
				}
			}
			r.p("Through go-ora, the CLOB of a byte against the VARCHAR2 of the same byte: %d of %d differ.\n", differ, len(g.rows))
			continue
		}
		g, err := r.goQuery(optUTC, `SELECT ID, VC FROM `+prefix+t.name+` WHERE VC IS NOT NULL ORDER BY ID`)
		if err != nil {
			r.p("go-ora: %s\n", firstLine(err))
			continue
		}
		var parts []string
		for i, row := range g.rows {
			if i >= 40 {
				break
			}
			parts = append(parts, fmt.Sprintf("%v:%X", row[0], fmt.Sprint(row[1])))
		}
		r.p("go-ora's `VC` as bytes in hex, by ID (first 40): %s\n", strings.Join(parts, " "))
	}
	return nil
}

// ---- a query pipeline, column by column ----

func (r *runner) sectionQuery() error {
	r.p("## A `query` pipeline, column by column\n")
	r.p("Each column is selected on its own, `SELECT ID, col FROM t`, with no read expression. The extension's side is `QueryColumns` and `StageQuery`; go-ora's is `ColumnTypes` and the values as the driver gives them. \"Same values\" casts go-ora's value to the extension's DuckDB type and compares, before any relabel.\n")
	obj, probes, err := r.build(tableSpec{name: "QRY", probes: queryProbes})
	if err != nil {
		return err
	}
	type col struct {
		table string
		p     probe
	}
	var all []col
	for _, p := range mainProbes {
		if p.since <= r.ver {
			all = append(all, col{prefix + "MAIN", p})
		}
	}
	for _, p := range floatProbes {
		if p.name == "F" || p.name == "F10" || p.name == "F126" {
			all = append(all, col{prefix + "FLT", p})
		}
	}
	for _, p := range probes {
		all = append(all, col{obj.Name, p})
	}
	all = append(all, col{prefix + "LONG", longTables[0].probes[0]}, col{prefix + "LRAW", longTables[1].probes[0]})
	exprs := []col{
		{"<= 4", probe{name: "COUNT(*)", typ: "expression"}},
		{"<= 4", probe{name: "SUM(I10)", typ: "expression"}},
		{"<= 4", probe{name: "AVG(N9_2)", typ: "expression"}},
		{"= 1", probe{name: "1/3", typ: "expression"}},
		{"= 1", probe{name: "2/3", typ: "expression"}},
		{"= 1", probe{name: "CAST(D AS TIMESTAMP WITH TIME ZONE)", typ: "expression"}},
		{"= 1", probe{name: "SYSDATE", typ: "expression"}},
		{"= 1", probe{name: "TO_CHAR(D, 'YYYY')", typ: "expression"}},
		{"= 1", probe{name: "D - 1", typ: "expression"}},
		{"= 1", probe{name: "I10 + 0.5", typ: "expression"}},
		{"= 1", probe{name: "CAST(I10 AS NUMBER(12,2))", typ: "expression"}},
		{"= 1", probe{name: "TO_BINARY_DOUBLE(I10)", typ: "expression"}},
		{"= 1", probe{name: "SYSTIMESTAMP", typ: "expression"}},
	}
	var rows [][]string
	var examples [][]string
	one := func(typ, label, query string) {
		row := []string{label, typ}
		// The extension.
		extType, extTarget, extErr := "", "", ""
		var extVals map[int64]string
		qc, err := r.ext.QueryColumns(r.ctx, query)
		if err != nil {
			extErr = firstLine(err)
		} else {
			extType = qc[1].Type
			if d, derr := definition.FromOracleQuery(qc[1:]); derr != nil {
				extTarget = "refused"
			} else {
				extTarget = d.Columns[0].Type
			}
			_, _ = r.db.ExecContext(r.ctx, "DROP TABLE IF EXISTS eq")
			if _, err := r.ext.StageQuery(r.ctx, "eq", query, qc); err != nil {
				extErr = firstLine(err)
			}
		}
		if extErr != "" {
			row = append(row, "fails: "+extErr, "")
		} else {
			row = append(row, extType, extTarget)
		}
		// go-ora.
		g, gerr := r.goQuery(optUTC, query)
		if gerr != nil {
			row = append(row, "fails: "+firstLine(gerr), "", "")
			rows = append(rows, row)
			return
		}
		meta := ""
		if g.types == nil {
			meta = g.meta[1]
		} else {
			ct := g.types[1]
			meta = ct.DatabaseTypeName()
			if l, ok := ct.Length(); ok {
				meta += fmt.Sprintf(" length %d", l)
			}
			if p, s, ok := ct.DecimalSize(); ok {
				meta += fmt.Sprintf(" precision %d scale %d", p, s)
			}
		}
		row = append(row, meta, g.goTypes[1])
		same := ""
		if extErr == "" {
			if err := r.stageRaw(g, "gq_raw"); err != nil {
				same = "staging fails: " + firstLine(err)
			} else {
				_, et, _ := r.describe("eq")
				names, _, _ := r.describe("eq")
				cn := names[1]
				stagedType := et[cn]
				_, gt, _ := r.describe("gq_raw")
				gnames, _, _ := r.describe("gq_raw")
				gexpr := sqltext.DuckName(gnames[1])
				if gt[gnames[1]] != stagedType {
					gexpr = "CAST(" + gexpr + " AS " + stagedType + ")"
				}
				_, _ = r.db.ExecContext(r.ctx, "DROP TABLE IF EXISTS gq")
				if _, err := r.db.ExecContext(r.ctx, fmt.Sprintf(`CREATE TABLE gq AS SELECT CAST(%s AS BIGINT) AS "ID", %s AS %s FROM gq_raw`, sqltext.DuckName(gnames[0]), gexpr, sqltext.DuckName(cn))); err != nil {
					same = "cast to " + stagedType + " fails: " + firstLine(err)
				} else {
					diffs, n, err := r.compare(staged{table: "eq"}, staged{table: "gq"})
					switch {
					case err != nil:
						same = "compare fails: " + firstLine(err)
					case len(diffs) == 0:
						same = fmt.Sprintf("yes (%d)", n)
					default:
						same = fmt.Sprintf("NO: %d of %d differ", len(diffs), n)
						for _, d := range diffs {
							examples = append(examples, []string{label, d[1], d[2], d[3]})
						}
					}
				}
				// The first value each side gives, as text.
				extVals = map[int64]string{}
				if res, err := r.db.QueryContext(r.ctx, fmt.Sprintf(`SELECT CAST("ID" AS BIGINT), %s FROM eq a WHERE %s IS NOT NULL ORDER BY 1`, render("a", cn, stagedType), sqltext.DuckName(cn))); err == nil {
					for res.Next() {
						var id int64
						var v sql.NullString
						_ = res.Scan(&id, &v)
						extVals[id] = v.String
					}
					res.Close()
				}
			}
		}
		row = append(row, same)
		rows = append(rows, row)
		// Show text forms for the types whose text is what lands.
		shown := 0
		for _, grow := range g.rows {
			if grow[1] == nil || shown >= 2 {
				continue
			}
			id, _ := strconv.ParseInt(fmt.Sprint(grow[0]), 10, 64)
			gv := fmt.Sprint(grow[1])
			if t, ok := grow[1].(time.Time); ok {
				gv = t.Format("2006-01-02 15:04:05.999999999 -07:00 MST") + " (location " + t.Location().String() + ")"
			}
			if b, ok := grow[1].([]byte); ok {
				gv = fmt.Sprintf("%X", b)
			}
			ev, ok := extVals[id]
			if !ok {
				ev = "-"
			}
			if strings.Contains(typ, "TIME ZONE") || strings.Contains(typ, "INTERVAL") || strings.HasPrefix(typ, "FLOAT") || typ == "expression" ||
				typ == "JSON" || typ == "XMLTYPE" || typ == "UROWID" || typ == "ROWID" || typ == "DATE" || typ == "BOOLEAN" || typ == "NUMBER" {
				examples = append(examples, []string{label + " (value)", fmt.Sprint(id), short(ev), short(gv)})
			}
			shown++
		}
	}
	for _, c := range all {
		one(c.p.typ, c.p.name, fmt.Sprintf(`SELECT ID, "%s" FROM %s ORDER BY ID`, c.p.name, c.table))
	}
	for _, c := range exprs {
		one(c.p.typ, c.p.name, fmt.Sprintf(`SELECT 1 AS ID, %s AS X FROM %sMAIN WHERE ID %s`, c.p.name, prefix, c.table))
	}
	r.table([]string{"column", "Oracle type", "extension: DuckDB type", "target today", "go-ora: type name and sizes", "go-ora: Go type", "same values"}, rows)
	r.p("Values, as text, for the differing cells and for the types whose text matters:\n")
	r.table([]string{"column", "ID", "extension", "go-ora"}, examples)
	return nil
}

// lobCheck compares each CLOB go-ora read with what Oracle says of it: its
// length in UTF-16 code units and the hash of its first and last thousand.
func (r *runner) lobCheck() {
	var rows [][]string
	for _, tc := range [][2]string{{"MAIN", "CL"}, {"MAIN", "NCL"}, {"EMOJI1", "CL"}, {"EMOJI1", "NCL"}, {"EMOJI2", "CL"}, {"EMOJI3", "NCL"}, {"EMOJI4", "CL"}, {"EMOJI5", "NCL"}} {
		c := tc[1]
		tailFrom := fmt.Sprintf("GREATEST(DBMS_LOB.GETLENGTH(%s) - 999, 1)", c)
		if tc[0] == "EMOJI2" || tc[0] == "EMOJI3" {
			// Oracle refuses a window that starts inside a pair.
			tailFrom = "NULL"
		}
		q := fmt.Sprintf(`SELECT ID, %[1]s, DBMS_LOB.GETLENGTH(%[1]s),
			RAWTOHEX(STANDARD_HASH(TO_CHAR(DBMS_LOB.SUBSTR(%[1]s, 1000, 1)), 'SHA256')),
			RAWTOHEX(STANDARD_HASH(TO_CHAR(DBMS_LOB.SUBSTR(%[1]s, 1000, %[3]s)), 'SHA256'))
			FROM %[2]s WHERE %[1]s IS NOT NULL ORDER BY ID`, c, prefix+tc[0], tailFrom)
		g, err := r.goQuery(optUTC, q)
		if err != nil {
			rows = append(rows, []string{tc[0], c, "", "fails: " + firstLine(err), "", ""})
			continue
		}
		for _, row := range g.rows {
			text, _ := row[1].(string)
			units := utf16.Encode([]rune(text))
			head := units[:min(1000, len(units))]
			tail := units[max(len(units)-1000, 0):]
			sum := func(u []uint16) string {
				return strings.ToUpper(fmt.Sprintf("%x", sha256.Sum256([]byte(string(utf16.Decode(u))))))
			}
			verdict := func(ok bool) string {
				if ok {
					return "same"
				}
				return "DIFFERENT"
			}
			headVerdict := "not compared: the window ends inside a pair"
			if last := head[len(head)-1]; !(last >= 0xD800 && last <= 0xDBFF) {
				headVerdict = verdict(sum(head) == fmt.Sprint(row[3]))
			}
			tailVerdict := "not compared: the window starts inside a pair"
			if tailFrom != "NULL" && len(tail) > 0 && !(tail[0] >= 0xDC00 && tail[0] <= 0xDFFF) {
				tailVerdict = verdict(sum(tail) == fmt.Sprint(row[4]))
			}
			if !r.utf8 {
				headVerdict, tailVerdict = "n/a", "n/a"
			}
			rows = append(rows, []string{tc[0], c, fmt.Sprint(row[0]), fmt.Sprintf("%v, go-ora %d: %s", row[2], len(units), verdict(fmt.Sprint(row[2]) == strconv.Itoa(len(units)))),
				headVerdict, tailVerdict,
				fmt.Sprintf("%d U+FFFD, %d of U+1F600", strings.Count(text, "\uFFFD"), strings.Count(text, "\U0001F600"))})
		}
	}
	r.p("CLOBs through go-ora against Oracle's own length and hashes (the hashes are of the database character set's bytes, so they mean little in a database that is not UTF-8):\n")
	r.table([]string{"table", "column", "ID", "length in UTF-16 units: Oracle", "first 1000", "last 1000", "in go-ora's value"}, rows)
}

// sectionClosers tries what might close two of the differences: the empty
// LOB that arrives NULL, and the NUMBER that does not fit decimal(38,10).
func (r *runner) sectionClosers() error {
	r.p("## Closing the empty LOB, and the NUMBER that does not fit\n")
	obj, _, err := r.build(tableSpec{name: "EMPTY2", probes: emptyProbes})
	if err != nil {
		return err
	}
	show := func(label string, opts map[string]string, query string) {
		g, err := r.goQuery(opts, query)
		if err != nil {
			r.p("- %s: fails: %s", label, firstLine(err))
			return
		}
		var parts []string
		for _, row := range g.rows {
			var vals []string
			for _, v := range row[1:] {
				vals = append(vals, fmt.Sprintf("%#v", v))
			}
			parts = append(parts, fmt.Sprintf("ID %v: %s", row[0], strings.Join(vals, ", ")))
		}
		r.p("- %s: %s", label, strings.Join(parts, "; "))
	}
	r.p("Row 1 holds empty LOBs, row 2 one byte or character, row 3 NULLs.\n")
	show("as they come (`LOB FETCH=INLINE`, the default)", optUTC, "SELECT ID, BL, CL, NCL FROM "+obj.Quoted()+" ORDER BY ID")
	show("`LOB FETCH=STREAM`", map[string]string{"SERVER LOCATION": "UTC", "LOB FETCH": "STREAM"}, "SELECT ID, BL, CL, NCL FROM "+obj.Quoted()+" ORDER BY ID")
	show("with a hidden column `NVL2(col, 0, 1)` beside each (1 says NULL)", optUTC,
		"SELECT ID, BL, NVL2(BL, 0, 1) AS BL_N, CL, NVL2(CL, 0, 1) AS CL_N, NCL, NVL2(NCL, 0, 1) AS NCL_N FROM "+obj.Quoted()+" ORDER BY ID")
	r.p("")
	for _, t := range numberEdges {
		o, _, err := r.build(tableSpec{name: t.name + "B", probes: t.probes})
		if err != nil {
			return err
		}
		g, err := r.goQuery(optUTC, "SELECT ID, N FROM "+o.Quoted()+" WHERE N IS NOT NULL ORDER BY ID")
		if err != nil {
			r.p("- %s: go-ora read fails: %s", t.probes[0].values[0], firstLine(err))
			continue
		}
		if err := r.stageRaw(g, "numx"); err != nil {
			return err
		}
		var out sql.NullString
		err = r.db.QueryRowContext(r.ctx, `SELECT string_agg(CAST(CAST("N" AS DECIMAL(38,10)) AS VARCHAR), ', ') FROM numx`).Scan(&out)
		res := "casts to " + out.String
		if err != nil {
			res = "the cast fails: " + firstLine(err)
		}
		r.p("- `NUMBER` %s: go-ora gives the text %s; cast to `DECIMAL(38,10)` in DuckDB: %s", strings.Join(t.probes[0].values, ", "), short(fmt.Sprint(g.rows[0][1])), res)
	}
	r.p("")
	return nil
}
