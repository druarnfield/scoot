package xmla_test

// Ticket #578: the values of #572's type statements, widened, by scoot's two
// readers; a first cut of #551's gate; and a trial of each thing a binary
// reader for production needs. All live, against the server the runner
// installed, and all written as reports under SCOOT_NATIVE_DIR.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

type nativeStatement struct {
	sxStatement
	survey bool // a server rowset read for its types alone, as the administrator
}

var nativeDAX = []typeCase{
	{"c_zero", `CURRENCY(0)`, "0"}, {"c_two", `CURRENCY(2)`, "2"}, {"c_half", `CURRENCY(1.5)`, "1.5"},
	{"c_1234_50", `CURRENCY(1234.5)`, "1234.5"}, {"c_quarter", `CURRENCY(0.25)`, "0.25"}, {"c_eighth", `CURRENCY(0.125)`, "0.125"},
	{"t_tick1", `DATE(2024, 1, 1) + 1 / 300 / 86400`, "one tick"}, {"t_tick2", `DATE(2024, 1, 1) + 2 / 300 / 86400`, "two ticks"},
	{"t_tick299", `DATE(2024, 1, 1) + 299 / 300 / 86400`, "299 ticks"},
	{"d_1e15", `1e15`, "1e15"}, {"d_1e16", `1e16`, "1e16"}, {"d_1e21", `1e21`, "1e21"}, {"d_small", `1e-7`, "1e-7"},
	{"d_neg", `-123.456`, "-123.456"}, {"d_whole", `100 * 1.0`, "100"}, {"d_pi", `PI()`, "pi"},
}

var nativeMDXAlone = []typeCase{
	{"p_negzero", `-0.0`, "-0"}, {"p_nan", `0 / 0`, "NaN or an error"}, {"p_neginf", `-1 / 0`, "-infinity"},
	{"p_real_max", `CSng(3.4028235E38)`, "the largest 4-byte real"}, {"p_real_min", `CSng(1.4E-45)`, "the smallest 4-byte real"},
	{"p_real_third", `CSng(1 / 3)`, "1/3 as a 4-byte real"},
	{"p_cur_zero", `CCur(0)`, "0"}, {"p_cur_two", `CCur(2)`, "2"}, {"p_cur_half", `CCur(1.5)`, "1.5"}, {"p_cur_neg", `CCur(-0.5)`, "-0.5"},
	{"p_tick", `CDate("2024-01-01") + 1 / 300 / 86400`, "one tick"},
	{"p_cdec_long", `CDec("123456789012345.123456789")`, "a decimal past four places, if the server makes one"},
	{"p_cbool", `CBool(1)`, "true"}, {"p_1e21", `1e21`, "1e21"}, {"p_small", `1e-7`, "1e-7"},
}

// The server's own rowsets, for the types #572 never saw in binary.
var nativeViews = []string{
	"DISCOVER_SCHEMA_ROWSETS", "DISCOVER_KEYWORDS", "DISCOVER_LITERALS", "DISCOVER_ENUMERATORS", "DISCOVER_PROPERTIES", "MDSCHEMA_FUNCTIONS",
	"DBSCHEMA_CATALOGS", "DBSCHEMA_TABLES", "DBSCHEMA_PROVIDER_TYPES", "MDSCHEMA_MEASURES", "MDSCHEMA_DIMENSIONS", "MDSCHEMA_HIERARCHIES",
	"MDSCHEMA_LEVELS", "MDSCHEMA_PROPERTIES", "MDSCHEMA_MEASUREGROUPS", "MDSCHEMA_KPIS", "MDSCHEMA_SETS", "MDSCHEMA_INPUT_DATASOURCES",
	"TMSCHEMA_TABLES", "TMSCHEMA_COLUMNS", "TMSCHEMA_PARTITIONS", "TMSCHEMA_MEASURES", "TMSCHEMA_MODEL", "TMSCHEMA_DATA_SOURCES",
	"TMSCHEMA_RELATIONSHIPS", "TMSCHEMA_ROLES", "TMSCHEMA_HIERARCHIES", "TMSCHEMA_COLUMN_STORAGES", "TMSCHEMA_SEGMENT_MAP_STORAGES",
	"DISCOVER_SESSIONS", "DISCOVER_CONNECTIONS", "DISCOVER_COMMANDS", "DISCOVER_OBJECT_MEMORY_USAGE", "DISCOVER_OBJECT_ACTIVITY",
	"DISCOVER_MEMORYUSAGE", "DISCOVER_MEMORYGRANT", "DISCOVER_LOCKS", "DISCOVER_TRANSACTIONS", "DISCOVER_JOBS", "DISCOVER_TRACES",
	"DISCOVER_TRACE_COLUMNS", "DISCOVER_TRACE_EVENT_CATEGORIES", "DISCOVER_XEVENT_PACKAGES", "DISCOVER_XEVENT_OBJECTS",
	"DISCOVER_XEVENT_OBJECT_COLUMNS", "DISCOVER_XEVENT_SESSIONS", "DISCOVER_XEVENT_SESSION_TARGETS", "DISCOVER_STORAGE_TABLES",
	"DISCOVER_STORAGE_TABLE_COLUMNS", "DISCOVER_STORAGE_TABLE_COLUMN_SEGMENTS", "DISCOVER_PERFORMANCE_COUNTERS", "DISCOVER_DB_CONNECTIONS",
	"DISCOVER_MASTER_KEY", "DISCOVER_CALC_DEPENDENCY", "DISCOVER_DATASOURCES", "DISCOVER_DB_MEM_STATS", "DISCOVER_MEM_STATS",
	"DISCOVER_RING_BUFFERS", "DISCOVER_LOCK_WAITS", "DISCOVER_CSDL_METADATA", "DISCOVER_XML_METADATA", "DMSCHEMA_MINING_SERVICES",
}

var productProperties = []string{"List Price", "Dealer Price", "Standard Cost", "Weight", "Days to Manufacture", "Start Date", "Color", "Reorder Point", "Safety Stock Level", "Class"}
var customerProperties = []string{"Birth Date", "Date of First Purchase", "Yearly Income", "Total Children", "Number of Cars Owned", "Phone", "Commute Distance"}

func nativeStatements(mode xmlatest.ServerKind, cube string, have map[string]bool) []nativeStatement {
	var all []nativeStatement
	add := func(st sxStatement) { all = append(all, nativeStatement{sxStatement: st}) }
	for _, st := range sxStatements(mode, cube, nil) {
		if !st.large {
			add(st)
		}
	}
	add(sxStatement{name: "dax-more", text: daxRow(nativeDAX), cells: true, mayFail: true})
	for _, c := range nativeMDXAlone {
		add(sxStatement{name: "mdx-alone-" + c.name, text: mdxRow([]typeCase{c}, cube), cells: true, mayFail: true})
	}
	if mode == xmlatest.Multidimensional {
		property := func(dimension, p string) {
			name := "mdx-property-" + strings.ToLower(dimension) + "-" + strings.ReplaceAll(strings.ToLower(p), " ", "-")
			add(sxStatement{name: name, mayFail: true, text: fmt.Sprintf(`SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD([%[1]s].[%[1]s].[%[1]s].MEMBERS, 40) DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, [%[1]s].[%[1]s].[%[2]s] ON ROWS
FROM [Adventure Works]`, dimension, p)})
		}
		for _, p := range productProperties {
			property("Product", p)
		}
		for _, p := range customerProperties {
			property("Customer", p)
		}
		for _, attribute := range []string{"[Date].[Date]", "[Date].[Calendar Year]", "[Product].[List Price]", "[Product].[Weight]", "[Customer].[Yearly Income]", "[Customer].[Total Children]", "[Promotion].[Discount Percent]", "[Product].[Days to Manufacture]"} {
			name := "mdx-key-" + strings.NewReplacer("[", "", "]", "", ".", "-", " ", "-").Replace(strings.ToLower(attribute))
			level := attribute[strings.LastIndex(attribute, "."):]
			add(sxStatement{name: name, mayFail: true, text: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD(` + attribute + level + `.MEMBERS, 40) DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_CAPTION ON ROWS
FROM [Adventure Works]`})
		}
	} else if have["bench"] {
		for _, column := range []string{"day", "customer", "channel"} {
			add(sxStatement{name: "mdx-key-bench-" + column, database: "bench", mayFail: true, text: `SELECT {[Measures].[Orders]} ON COLUMNS,
  HEAD([bench_fact].[` + column + `].[` + column + `].MEMBERS, 40) DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_CAPTION ON ROWS
FROM [Model]`})
		}
	}
	for _, view := range nativeViews {
		all = append(all, nativeStatement{survey: true, sxStatement: sxStatement{name: "view-" + strings.ToLower(view), text: "SELECT * FROM $SYSTEM." + view, mayFail: true}})
	}
	return all
}

// adminConfig is the connection of the administrator the runner made.
func adminConfig(srv xmlatest.LiveServer, database string) (xmla.Config, bool) {
	user, password := os.Getenv("SCOOT_TEST_SSAS_ADMIN_USER"), os.Getenv("SCOOT_TEST_SSAS_ADMIN_PASSWORD")
	if user == "" {
		return xmla.Config{}, false
	}
	cfg := liveConfig(srv, database)
	cfg.Domain, cfg.User, cfg.Password = "", user, password
	if domain, name, ok := strings.Cut(user, `\`); ok {
		cfg.Domain, cfg.User = domain, name
	}
	return cfg, true
}

// nativeRead is one statement read to its end.
type nativeRead struct {
	cols    []xmla.Column
	rows    [][]xmla.Value // the first of them
	n       int
	tokens  []map[string]int
	typ     string
	options byte
	err     error
	took    time.Duration
}

// readAs reads a statement on a connection of its own, asking for the RESP
// bits, and keeps the first `most` rows. Binary replies are read by the
// binary reader under Query.
func readAs(cfg xmla.Config, statement string, bits byte, most int) (out nativeRead) {
	xmla.AskFor(bits, true)
	xmla.QueryAsBinary(true)
	start := time.Now()
	defer func() { out.took = time.Since(start) }()
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		out.err = fmt.Errorf("open: %w", err)
		return out
	}
	defer conn.Close()
	rows, err := conn.Query(context.Background(), statement)
	out.typ, out.options = xmla.LastType(), xmla.LastOptions()
	if err != nil {
		out.err = err
		return out
	}
	out.cols = rows.Columns()
	for rows.Next() {
		if out.n < most {
			out.rows = append(out.rows, append([]xmla.Value(nil), rows.Row()...))
		}
		out.n++
	}
	out.tokens = rows.ColumnTokens()
	out.err = rows.Err()
	return out
}

func nativeDir(t *testing.T) string {
	dir := os.Getenv("SCOOT_NATIVE_DIR")
	if dir == "" {
		t.Skip("SCOOT_NATIVE_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// nativeLive gives the one server mode the runner installed.
func nativeLive(t *testing.T) (xmlatest.ServerKind, xmlatest.LiveServer, string, map[string]bool) {
	for _, mode := range xmlatest.ServerKinds {
		srv, found, err := xmlatest.Live(mode)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			continue
		}
		cube := multidimensionalCube
		if mode == xmlatest.Tabular {
			cube = tabularCubeOf(t, liveConfig(srv, srv.Database))
		}
		return mode, srv, cube, databasesHad(t, srv, "bench", "benchmd")
	}
	t.Skip("no live server")
	return "", xmlatest.LiveServer{}, "", nil
}

func databaseOf(srv xmlatest.LiveServer, st sxStatement) string {
	if st.database != "" {
		return st.database
	}
	return srv.Database
}

// TestNativeWitness writes the statements as files, scoot's two readings of
// each as cells, and the survey of the server's own rowsets.
func TestNativeWitness(t *testing.T) {
	dir := nativeDir(t)
	mode, srv, cube, have := nativeLive(t)
	for _, sub := range []string{"statements", "survey"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out, err := os.Create(filepath.Join(dir, "scoot.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	xmla.SetRulings(false)
	xmla.KeepPrinted(false)

	type seen struct {
		n       int
		example string
	}
	pairs := map[string]*seen{} // declared type, binary token
	var surveyed, surveyExamples []string
	surveyCells, surveyDiffer := 0, 0
	for _, st := range nativeStatements(mode, cube, have) {
		sub, cfg := "statements", liveConfig(srv, databaseOf(srv, st.sxStatement))
		if st.survey {
			sub = "survey"
			if admin, ok := adminConfig(srv, srv.Database); ok {
				cfg = admin
			}
		}
		if err := os.WriteFile(filepath.Join(dir, sub, st.name+".statement"), []byte(st.text), 0o644); err != nil {
			t.Fatal(err)
		}
		if st.database != "" {
			_ = os.WriteFile(filepath.Join(dir, sub, st.name+".database"), []byte(st.database), 0o644)
		}
		most := 200
		if st.survey {
			most = 3
		}
		text, bin := readAs(cfg, st.text, 0, most), readAs(cfg, st.text, xmla.RespSX, most)
		if st.survey {
			line := fmt.Sprintf("| %s | %d | %d | %s | %s |", strings.TrimPrefix(st.name, "view-"), text.n, bin.n, errText(text.err), errText(bin.err))
			surveyed = append(surveyed, line)
			// The first rows of the two readings, where both read the same
			// number of rows: a view of the server's state may have moved
			// between the two, so a difference is shown and proves little.
			if text.err == nil && bin.err == nil && text.n == bin.n {
				for n := range text.rows {
					for i := range text.rows[n] {
						surveyCells++
						if !sameBits(text.rows[n][i], bin.rows[n][i]) {
							surveyDiffer++
							if len(surveyExamples) < 40 {
								surveyExamples = append(surveyExamples, fmt.Sprintf("| %s | `%s` | `%s` | %s | %s |", strings.TrimPrefix(st.name, "view-"), bin.cols[i].Name, bin.cols[i].XSDType, shown(text.rows[n][i]), shown(bin.rows[n][i])))
							}
						}
					}
				}
			}
			for i, tokens := range bin.tokens {
				declared := bin.cols[i].XSDType
				if declared == "" {
					declared = "(none)"
				}
				if len(tokens) == 0 {
					tokens = map[string]int{"(no value)": 0}
				}
				for token, n := range tokens {
					key := "`" + declared + "` | " + token
					if pairs[key] == nil {
						pairs[key] = &seen{example: strings.TrimPrefix(st.name, "view-") + "." + bin.cols[i].Name}
					}
					pairs[key].n += n
				}
			}
			continue
		}
		for reading, r := range map[string]nativeRead{"scoot-text": text, "scoot-binary": bin} {
			if r.err != nil {
				_ = enc.Encode(witnessCell{Reading: reading, Statement: st.name, Error: r.err.Error()})
			}
			for n, row := range r.rows {
				for i, v := range row {
					rowAt, col := n, i
					c := witnessCell{Reading: reading, Statement: st.name, Row: &rowAt, Col: &col, Name: r.cols[i].Name, Declared: r.cols[i].XSDType}
					witnessValue(&c, v)
					if reading == "scoot-binary" && i < len(r.tokens) {
						var names []string
						for token := range r.tokens[i] {
							names = append(names, token)
						}
						sort.Strings(names)
						c.Raw = strings.TrimSpace(c.Raw + " sent as " + strings.Join(names, ", "))
					}
					_ = enc.Encode(c)
				}
			}
			if r.err == nil {
				n, cols := r.n, len(r.cols)
				_ = enc.Encode(witnessCell{Reading: reading, Statement: st.name, Rows: &n, Columns: &cols})
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# The server's own rowsets, read for their types (%s)\n\n", mode)
	b.WriteString("Each `$SYSTEM` view read whole as text and as binary XML, as the administrator where the runner made one.\n\n")
	b.WriteString("## The declared type of a column against the binary type its cells were sent as\n\n| declared | sent as | cells | first seen in |\n|---|---|---|---|\n")
	var keys []string
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "| %s | %d | %s |\n", k, pairs[k].n, pairs[k].example)
	}
	b.WriteString("\n## Each view\n\n| view | rows, text | rows, binary | the text reader | the binary reader |\n|---|---|---|---|---|\n")
	b.WriteString(strings.Join(surveyed, "\n") + "\n")
	fmt.Fprintf(&b, "\n## The first three rows of each view, text against binary\n\n%d cells in views both readers read to the same number of rows; %d differ by bits. A view of the server's state may have moved between the two reads.\n\n", surveyCells, surveyDiffer)
	if len(surveyExamples) > 0 {
		b.WriteString("| view | column | declared | text | binary |\n|---|---|---|---|---|\n" + strings.Join(surveyExamples, "\n") + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "survey.md"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func errText(err error) string {
	if err == nil {
		return "read"
	}
	s := strings.NewReplacer("|", "\\|", "\n", " ").Replace(err.Error())
	if len(s) > 220 {
		s = s[:220] + "…"
	}
	return s
}

// sameBits says whether two values are the same by bits: a double's 64 bits,
// a NaN's payload and a zero's sign included.
func sameBits(a, b xmla.Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case xmla.Int:
		return a.Int == b.Int
	case xmla.Float:
		return math.Float64bits(a.Float) == math.Float64bits(b.Float)
	case xmla.Time:
		return a.Time.Equal(b.Time)
	case xmla.Bool:
		return a.Bool == b.Bool
	case xmla.Decimal:
		return decimalDigits(a.Str) == decimalDigits(b.Str)
	}
	return a.Str == b.Str
}

func decimalDigits(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func shown(v xmla.Value) string {
	c := witnessCell{}
	witnessValue(&c, v)
	return strings.TrimSpace(c.Type + " `" + c.Value + "` " + c.Raw)
}

// TestNativeGate is a first cut of #551's gate: every type statement read as
// text and as binary with the rulings switched on, failing on any cell that
// differs outside them. Then the same with the rulings off, which must fail.
func TestNativeGate(t *testing.T) {
	dir := nativeDir(t)
	mode, srv, cube, have := nativeLive(t)
	var b strings.Builder
	fmt.Fprintf(&b, "# A first cut of the gate (%s)\n", mode)
	unexpected := 0
	for _, ruled := range []bool{true, false} {
		xmla.SetRulings(ruled)
		xmla.KeepPrinted(false)
		_ = xmla.RulingCells()
		fmt.Fprintf(&b, "\n## With the rulings switched %s\n\n", map[bool]string{true: "on", false: "off"}[ruled])
		var statements, cells, differ, nan, allowed, both, oneAlone int
		var lines []string
		for _, st := range nativeStatements(mode, cube, have) {
			if st.survey {
				continue
			}
			cfg := liveConfig(srv, databaseOf(srv, st.sxStatement))
			text, bin := readAs(cfg, st.text, 0, 100000), readAs(cfg, st.text, xmla.RespSX|xmla.RespXpress, 100000)
			statements++
			switch {
			case text.err != nil && bin.err != nil:
				both++
				var te, be *xmla.Error
				if errors.As(text.err, &te) && errors.As(bin.err, &be) && (te.Code != be.Code || te.Kind != be.Kind) {
					differ++
					lines = append(lines, fmt.Sprintf("| %s | | | the two readers fail differently | text: %s | binary: %s |", st.name, errText(text.err), errText(bin.err)))
				}
				continue
			case text.err != nil && bin.err == nil && strings.Contains(text.err.Error(), "XML does not allow"):
				allowed++
				lines = append(lines, fmt.Sprintf("| %s | | | allowed: a string XML cannot carry | text: refused | binary: read, %d rows |", st.name, bin.n))
				continue
			case text.err != nil || bin.err != nil:
				oneAlone++
				differ++
				lines = append(lines, fmt.Sprintf("| %s | | | one reader fails alone | text: %s | binary: %s |", st.name, errText(text.err), errText(bin.err)))
				continue
			}
			if text.n != bin.n || len(text.cols) != len(bin.cols) {
				differ++
				lines = append(lines, fmt.Sprintf("| %s | | | the shape differs | text: %d rows of %d | binary: %d rows of %d |", st.name, text.n, len(text.cols), bin.n, len(bin.cols)))
				continue
			}
			for n := range text.rows {
				for i := range text.rows[n] {
					cells++
					a, c := text.rows[n][i], bin.rows[n][i]
					if sameBits(a, c) {
						continue
					}
					if a.Kind == xmla.Float && c.Kind == xmla.Float && math.IsNaN(a.Float) && math.IsNaN(c.Float) {
						nan++
						lines = append(lines, fmt.Sprintf("| %s | %d | `%s` | no ruling: NaN of different bits | %s | %s |", st.name, n, text.cols[i].Name, shown(a), shown(c)))
						continue
					}
					differ++
					if differ <= 60 {
						lines = append(lines, fmt.Sprintf("| %s | %d | `%s` | differs | %s | %s |", st.name, n, text.cols[i].Name, shown(a), shown(c)))
					}
				}
			}
		}
		fmt.Fprintf(&b, "%d statements; %d read by both, %d cells compared by bits; %d refused by both readers; %d differences outside the rulings; %d NaN cells of different bits (no ruling; not counted as differences); %d statements under the one allowed difference.\n\n",
			statements, statements-both-oneAlone-allowed, cells, both, differ, nan, allowed)
		b.WriteString("Cells met that a ruling is about (the text reader's and the binary reader's, over both reads of every statement):\n\n")
		met := xmla.RulingCells()
		var names []string
		for k := range met {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			fmt.Fprintf(&b, "- %s: %d\n", k, met[k])
		}
		if len(names) == 0 {
			b.WriteString("- none\n")
		}
		if len(lines) > 0 {
			b.WriteString("\n| statement | row | column | what | text | binary |\n|---|---|---|---|---|---|\n" + strings.Join(lines, "\n") + "\n")
		}
		if ruled {
			unexpected = differ
		} else if differ == 0 {
			b.WriteString("\n**With the rulings off nothing differed: the gate does not show that it can go red.**\n")
		}
	}
	xmla.SetRulings(false)
	if err := os.WriteFile(filepath.Join(dir, "gate.md"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if unexpected > 0 {
		t.Errorf("the gate: %d differences outside the rulings of #551; see gate.md", unexpected)
	}
}

// longStatement is a statement of a million rows or more, with a marker the
// server's list of commands can be searched for.
func longStatement(mode xmlatest.ServerKind, have map[string]bool, marker string) (database, text string, ok bool) {
	switch {
	case mode == xmlatest.Tabular && have["bench"]:
		return "bench", "/* " + marker + " */ SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,\n  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS\nFROM [Model]", true
	case mode == xmlatest.Multidimensional && have["benchmd"]:
		return "benchmd", "/* " + marker + " */ SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,\n  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS\nFROM [Bench]", true
	}
	return "", "", false
}

const smallStatement = `EVALUATE ROW("a", 1, "b", "x", "c", 0.5)`

func describe(err error) string {
	if err == nil {
		return "no error"
	}
	var e *xmla.Error
	if errors.As(err, &e) {
		return fmt.Sprintf("kind %v, code `%s`, transient %v: %s", e.Kind, e.Code, e.Transient, errText(err))
	}
	return "not an xmla.Error: " + errText(err)
}

// TestNativeNeeds tries what a production binary reader needs, one by one.
func TestNativeNeeds(t *testing.T) {
	dir := nativeDir(t)
	mode, srv, cube, have := nativeLive(t)
	var b strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	defer func() {
		xmla.SetBinaryLimit(1 << 28)
		xmla.AskFor(0, false)
		if err := os.WriteFile(filepath.Join(dir, "needs.md"), []byte(b.String()), 0o644); err != nil {
			t.Error(err)
		}
	}()
	say("# What the production reader needs, each tried (%s)", mode)
	xmla.SetRulings(false)
	xmla.KeepPrinted(false)
	names := map[byte]string{0: "nothing (`0x00`)", xmla.RespSX: "binary (`0x08`)", xmla.RespXpress: "compression (`0x10`)", xmla.RespSX | xmla.RespXpress: "both (`0x18`)"}
	statements := map[string]sxStatement{}
	for _, st := range nativeStatements(mode, cube, have) {
		statements[st.name] = st.sxStatement
	}

	// --- The reply's format chosen for one statement within a session.
	say("\n## One statement as text and the next as binary, in one session\n")
	say("One connection, the OPTIONS byte changed before each statement. Every statement is `%s`.\n", smallStatement)
	say("| statement | asked | the reply's TYPE | the server's OPTIONS byte | rows | the cells |")
	say("|---|---|---|---|---|---|")
	xmla.AskFor(0, true)
	xmla.QueryAsBinary(true)
	conn, err := xmla.Open(context.Background(), liveConfig(srv, srv.Database))
	if err != nil {
		t.Fatal(err)
	}
	first := ""
	for n, bits := range []byte{0, 0x18, 0x10, 0x08, 0, 0x18, 0x08, 0x10, 0, 0x18} {
		xmla.OptionsNow(bits)
		rows, err := conn.Query(context.Background(), smallStatement)
		if err != nil {
			say("| %d | %s | `%s` | | | FAILED: %s |", n+1, names[bits], xmla.LastType(), errText(err))
			break
		}
		typ, options := xmla.LastType(), xmla.LastOptions()
		count, got := 0, ""
		for rows.Next() {
			count++
			for _, v := range rows.Row() {
				got += shown(v) + "; "
			}
		}
		if err := rows.Err(); err != nil {
			say("| %d | %s | `%s` | `0x%02x` | %d | FAILED: %s |", n+1, names[bits], typ, options, count, errText(err))
			break
		}
		verdict := "the same as the first"
		if first == "" {
			first, verdict = got, got
		} else if got != first {
			verdict = "DIFFER: " + got
		}
		say("| %d | %s | `%s` | `0x%02x` | %d | %s |", n+1, names[bits], typ, options, count, verdict)
	}
	conn.Close()

	// --- Opening as the native provider does: binary asked for from the first record.
	say("\n## Asking from the first record, as the native provider does\n")
	say("The provider sets its bits on its first record and reads its second login reply, and the session's, as binary XML. scoot here does the same: those replies are turned to the text they stand for and read by the login as it is.\n")
	say("| asked from the first record | opened | every message received, by what it answered and its TYPE | the statement's cells |")
	say("|---|---|---|---|")
	for _, bits := range []byte{xmla.RespSX | xmla.RespXpress, xmla.RespSX, xmla.RespXpress} {
		xmla.AskFromTheFirstRecord(bits, true)
		xmla.QueryAsBinary(true)
		before := xmla.TypesSeen()
		conn, err := xmla.Open(context.Background(), liveConfig(srv, srv.Database))
		if err != nil {
			say("| %s | no: %s | %s | |", names[bits], errText(err), xmla.TypesSeen())
			continue
		}
		got := ""
		rows, err := conn.Query(context.Background(), smallStatement)
		if err == nil {
			for rows.Next() {
				for _, v := range rows.Row() {
					got += shown(v) + "; "
				}
			}
			err = rows.Err()
		}
		conn.Close()
		verdict := "the same as the first"
		if err != nil {
			verdict = "FAILED: " + errText(err)
		} else if got != first {
			verdict = "DIFFER: " + got
		}
		say("| %s | yes | before: %s. after: %s | %s |", names[bits], before, xmla.TypesSeen(), verdict)
	}
	xmla.AskFor(0, true)

	// --- Faults, before the first row and after rows have begun.
	say("\n## Faults, as each reader names them\n")
	say("| statement | asked | rows read before it | the error | the next statement on the same connection |")
	say("|---|---|---|---|---|")
	for _, name := range []string{"dax-fault", "mdx-fault", "dax-late-fault", "mdx-alone-p_err"} {
		st, ok := statements[name]
		if !ok {
			continue
		}
		for _, bits := range []byte{0, xmla.RespXpress, xmla.RespSX | xmla.RespXpress} {
			xmla.AskFor(bits, true)
			xmla.QueryAsBinary(true)
			conn, err := xmla.Open(context.Background(), liveConfig(srv, databaseOf(srv, st)))
			if err != nil {
				say("| %s | %s | | open: %s | |", name, names[bits], errText(err))
				continue
			}
			count := 0
			rows, err := conn.Query(context.Background(), st.text)
			if err == nil {
				for rows.Next() {
					count++
				}
				err = rows.Err()
			}
			after := "read"
			if next, nextErr := conn.Query(context.Background(), smallStatement); nextErr != nil {
				after = "FAILED: " + errText(nextErr)
			} else {
				for next.Next() {
				}
				if next.Err() != nil {
					after = "FAILED: " + errText(next.Err())
				}
			}
			say("| %s | %s | %d | %s | %s |", name, names[bits], count, describe(err), after)
			conn.Close()
		}
	}

	// --- Cancelling a read part-way, scoot's way: the context ends and the socket is closed.
	say("\n## A read cancelled part-way by closing the socket\n")
	if database, _, ok := longStatement(mode, have, "x"); ok {
		admin, haveAdmin := adminConfig(srv, database)
		commands := func(marker string) string {
			if !haveAdmin {
				return "no administrator to ask"
			}
			r := readAs(admin, "SELECT * FROM $SYSTEM.DISCOVER_COMMANDS", 0, 1000)
			if r.err != nil {
				return "the list of commands could not be read: " + errText(r.err)
			}
			found := 0
			var lines []string
			for _, row := range r.rows {
				hit := false
				for _, v := range row {
					if strings.Contains(v.Str, marker) {
						hit = true
					}
				}
				if !hit {
					continue
				}
				found++
				var parts []string
				for i, v := range row {
					if name := r.cols[i].Name; strings.Contains(name, "ELAPSED") || strings.Contains(name, "CPU_TIME") || strings.Contains(name, "END_TIME") || strings.Contains(name, "START_TIME") {
						c := witnessCell{}
						witnessValue(&c, v)
						parts = append(parts, name+" "+c.Value)
					}
				}
				lines = append(lines, strings.Join(parts, ", "))
			}
			return fmt.Sprintf("%d of %d commands carry the marker. %s", found, len(r.rows), strings.Join(lines, " / "))
		}
		idle := serverCPU()
		time.Sleep(10 * time.Second)
		say("The server's CPU over 10 idle seconds before: %.2f s.\n", serverCPU()-idle)
		say("| asked | rows read | the error | errors.Is(context.Canceled) | the server's CPU in the 10 s after | the server's commands while it ran (at row 50,000) | right after the cancel | and 10 s after |")
		say("|---|---|---|---|---|---|---|---|")
		for n, bits := range []byte{0, xmla.RespXpress, xmla.RespSX | xmla.RespXpress} {
			marker := fmt.Sprintf("cancel578-%d", n)
			_, text, _ := longStatement(mode, have, marker)
			xmla.AskFor(bits, true)
			xmla.QueryAsBinary(true)
			conn, err := xmla.Open(context.Background(), liveConfig(srv, database))
			if err != nil {
				say("| %s | | open: %s | | | | |", names[bits], errText(err))
				continue
			}
			ctx, cancel := context.WithCancel(context.Background())
			count := 0
			running := ""
			rows, err := conn.Query(ctx, text)
			if err == nil {
				for rows.Next() {
					count++
					if count == 50000 {
						// The control: while the statement runs, is it in the list?
						running = commands(marker)
						xmla.AskFor(bits, true)
						xmla.QueryAsBinary(true)
					}
					if count == 100000 {
						cancel()
					}
				}
				err = rows.Err()
			}
			cancel()
			before := serverCPU()
			right := commands(marker)
			time.Sleep(10 * time.Second)
			say("| %s | %d | %s | %v | %.2f s | %s | %s | %s |", names[bits], count, errText(err), errors.Is(err, context.Canceled), serverCPU()-before, running, right, commands(marker))
			conn.Close()
		}
		// The control: the same statement read whole costs the server this much.
		_, text, _ := longStatement(mode, have, "whole578")
		before := serverCPU()
		whole := readAs(liveConfig(srv, database), text, xmla.RespSX|xmla.RespXpress, 0)
		say("\nRead whole as compressed binary, for comparison: %d rows in %.1f s, the server's CPU %.2f s, %s.", whole.n, whole.took.Seconds(), serverCPU()-before, errText(whole.err))
	} else {
		say("No long statement: the larger database is not here.")
	}

	// --- Size limits.
	say("\n## A bound on one value\n")
	say("The text reader bounds a tag at 1 MiB and a value not at all. The binary reader is given a bound on a string's length, checked before the string is read.\n")
	if st, ok := statements["dax-alone-s_16384"]; ok {
		cfg := liveConfig(srv, databaseOf(srv, st))
		for _, limit := range []int{1000, 16383, 16384, 1 << 28} {
			xmla.SetBinaryLimit(limit)
			r := readAs(cfg, st.text, xmla.RespSX|xmla.RespXpress, 1)
			say("- a cell of 16,384 characters with the bound at %d UTF-16 units: %d rows, %s", limit, r.n, describe(r.err))
		}
		xmla.SetBinaryLimit(1 << 28)
		r := readAs(cfg, st.text, 0, 1)
		say("- the same cell read as text: %d rows, %s", r.n, describe(r.err))
	}
}

type spellClass struct {
	cells, same, sameValue int
	examples               []string
}

// TestNativeSpelling prints every cell from its binary value as the server
// is thought to spell it, and sets that beside the text reply's own text.
func TestNativeSpelling(t *testing.T) {
	dir := nativeDir(t)
	mode, srv, cube, have := nativeLive(t)
	xmla.SetRulings(false)
	xmla.KeepPrinted(true)
	defer xmla.KeepPrinted(false)
	type job struct{ name, database, text string }
	var jobs []job
	for _, st := range nativeStatements(mode, cube, have) {
		if !st.survey {
			jobs = append(jobs, job{st.name, databaseOf(srv, st.sxStatement), st.text})
		}
	}
	jobs = append(jobs, job{"dax-many", srv.Database, `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 300000),
  "sevenths", [Value] / 7, "powers", POWER(10, MOD([Value], 600) - 300) * (1 + [Value] / 1000003), "roots", SQRT([Value]),
  "tenths", [Value] * 0.1, "whole", [Value] * 1.0, "currency", CURRENCY([Value] / 8), "negative", -[Value] / 3,
  "dates", DATE(2000, 1, 1) + [Value] / 1440 + [Value] / 86400 / 300, "flags", MOD([Value], 3) = 0, "integers", [Value] * 1000003)`})
	switch {
	case mode == xmlatest.Tabular && have["bench"]:
		jobs = append(jobs, job{"mdx-many", "bench", `WITH MEMBER [Measures].[thirds] AS [Measures].[Total Amount] / 3
  MEMBER [Measures].[sevenths] AS [Measures].[Total Amount] / 7 MEMBER [Measures].[thousandths] AS [Measures].[Total Quantity] / 1000
  MEMBER [Measures].[ratio] AS [Measures].[Total Amount] / [Measures].[Total Quantity]
SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders], [Measures].[thirds], [Measures].[sevenths], [Measures].[thousandths], [Measures].[ratio]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]`})
	case mode == xmlatest.Multidimensional && have["benchmd"]:
		jobs = append(jobs, job{"mdx-many", "benchmd", `WITH MEMBER [Measures].[thirds] AS [Measures].[Amount] / 3
  MEMBER [Measures].[sevenths] AS [Measures].[Amount] / 7 MEMBER [Measures].[thousandths] AS [Measures].[Quantity] / 1000
  MEMBER [Measures].[ratio] AS [Measures].[Amount] / [Measures].[Quantity]
SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders], [Measures].[thirds], [Measures].[sevenths], [Measures].[thousandths], [Measures].[ratio]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]`})
	}
	if mode == xmlatest.Multidimensional {
		jobs = append(jobs, job{"mdx-sample", srv.Database, `WITH MEMBER [Measures].[thirds] AS [Measures].[Internet Sales Amount] / 3
SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity], [Measures].[Internet Gross Profit Margin], [Measures].[Internet Average Unit Price], [Measures].[thirds]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS
FROM [Adventure Works]`})
	}
	classes := map[string]*spellClass{}
	var notes []string
	for _, j := range jobs {
		cfg := liveConfig(srv, j.database)
		// The two replies are read in step, a row of each at a time.
		open := func(bits byte) (*xmla.Conn, *xmla.Rows, error) {
			xmla.AskFor(bits, true)
			xmla.QueryAsBinary(true)
			conn, err := xmla.Open(context.Background(), cfg)
			if err != nil {
				return nil, nil, err
			}
			rows, err := conn.Query(context.Background(), j.text)
			if err != nil {
				conn.Close()
				return nil, nil, err
			}
			return conn, rows, nil
		}
		textConn, text, err := open(0)
		if err != nil {
			continue // a statement the server refuses has no cells
		}
		binConn, bin, err := open(xmla.RespSX | xmla.RespXpress)
		if err != nil {
			textConn.Close()
			notes = append(notes, fmt.Sprintf("- %s: read as text and not as binary: %s", j.name, errText(err)))
			continue
		}
		rows := 0
		for text.Next() {
			if !bin.Next() {
				notes = append(notes, fmt.Sprintf("- %s: the binary reply ended at row %d: %s", j.name, rows, errText(bin.Err())))
				break
			}
			rows++
			tr, br := text.Row(), bin.Row()
			for i := range tr {
				a, c := tr[i], br[i]
				if a.Kind == xmla.Null && c.Kind == xmla.Null {
					continue
				}
				kind := kindNames[c.Kind]
				if c.Kind == xmla.Float && a.Kind == xmla.Float && math.Float64bits(float64(float32(c.Float))) == math.Float64bits(c.Float) && strings.Count(a.Text, "")-1 > 0 && len(digitsOf(a.Text)) == 9 {
					kind = "float, a 4-byte real by its nine digits"
				}
				declared := text.Columns()[i].XSDType
				if declared == "" {
					declared = "no declared type"
				}
				key := kind + " in a column of " + declared
				cl := classes[key]
				if cl == nil {
					cl = &spellClass{}
					classes[key] = cl
				}
				cl.cells++
				if a.Text == c.Text {
					cl.same++
					continue
				}
				back := ""
				if c.Kind == xmla.Float && a.Kind == xmla.Float {
					if math.Float64bits(a.Float) == math.Float64bits(c.Float) {
						cl.sameValue++
						back = "; the server's text reads back to the same bits"
					} else {
						back = fmt.Sprintf("; the server's text reads back to other bits (%016x against %016x)", math.Float64bits(a.Float), math.Float64bits(c.Float))
					}
				}
				if len(cl.examples) < 12 {
					cl.examples = append(cl.examples, fmt.Sprintf("the server `%s`, scoot `%s`%s (%s)", clip(a.Text), clip(c.Text), back, j.name))
				}
			}
		}
		if err := text.Err(); err != nil {
			notes = append(notes, fmt.Sprintf("- %s: the text reply failed at row %d: %s", j.name, rows, errText(err)))
		}
		textConn.Close()
		binConn.Close()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# A cell printed from its binary value, beside the server's own text (%s)\n\n", mode)
	b.WriteString("Every cell of the type statements, of a DAX statement of 300,000 rows made to hold many different doubles, currencies and dates, and of large MDX results with derived measures. The server's text is what the text reply holds; scoot's is printed from the value the binary reply holds.\n\n")
	b.WriteString("| kind of cell | cells | spelled the same | spelled otherwise | of those, doubles whose server text reads back to the same bits |\n|---|---|---|---|---|\n")
	var keys []string
	for k := range classes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := classes[k]
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d |\n", k, c.cells, c.same, c.cells-c.same, c.sameValue)
	}
	b.WriteString("\n## Examples of each kind spelled otherwise\n")
	for _, k := range keys {
		if c := classes[k]; len(c.examples) > 0 {
			fmt.Fprintf(&b, "\n**%s**\n\n", k)
			for _, e := range c.examples {
				b.WriteString("- " + e + "\n")
			}
		}
	}
	if len(notes) > 0 {
		b.WriteString("\n## Statements not compared to their end\n\n" + strings.Join(notes, "\n") + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "spelling.md"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func digitsOf(s string) string {
	mantissa, _, _ := strings.Cut(s, "E")
	return strings.TrimLeft(strings.NewReplacer(".", "", "-", "").Replace(mantissa), "0")
}

// TestNativeSwitchedOff asks the server for each reply format and records
// what came back. The script that runs it has set the server's Network
// settings and says which in SCOOT_NATIVE_STATE.
func TestNativeSwitchedOff(t *testing.T) {
	dir := nativeDir(t)
	state := os.Getenv("SCOOT_NATIVE_STATE")
	if state == "" {
		t.Skip("SCOOT_NATIVE_STATE is not set")
	}
	mode, srv, _, _ := nativeLive(t)
	f, err := os.OpenFile(filepath.Join(dir, "switched-off.md"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fmt.Fprintf(f, "\n## %s: %s\n\n| scoot asks for | opened | the reply's TYPE | the server's OPTIONS byte | rows | read |\n|---|---|---|---|---|---|\n", mode, state)
	for _, bits := range []byte{0, xmla.RespSX, xmla.RespXpress, xmla.RespSX | xmla.RespXpress} {
		r := readAs(liveConfig(srv, srv.Database), smallStatement, bits, 1)
		opened := "yes"
		if r.err != nil && strings.HasPrefix(r.err.Error(), "open: ") {
			opened = "no"
		}
		fmt.Fprintf(f, "| `0x%02x` | %s | `%s` | `0x%02x` | %d | %s |\n", bits, opened, r.typ, r.options, r.n, describe(r.err))
	}
	xmla.AskFor(0, false)
}
