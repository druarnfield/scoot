package xmla_test

// The capture of ticket #572: a rowset of every type scoot lands, and the
// replies around it, as text XML and as binary XML from real SSAS; each pair
// compared as it is taken. It runs only where SCOOT_BINXML_DIR names a
// directory, and writes a report and the unsealed bytes there.

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// typeCase is one cell of a type statement: a name, the expression that
// makes it, and the value it defines, written here and not read from a
// server.
type typeCase struct{ name, expr, expect string }

var daxCases = []typeCase{
	{"i_zero", `0`, "0"},
	{"i_one", `1`, "1"},
	{"i_minus", `-1`, "-1"},
	{"i_max", `9223372036854775807`, "9223372036854775807"},
	{"i_min", `-9223372036854775807 - 1`, "-9223372036854775808"},
	{"i_2p53", `9007199254740993`, "9007199254740993"},
	{"i_2p31", `2147483648`, "2147483648"},
	{"d_tenth", `0.1`, "0.1 (bits 3fb999999999999a)"},
	{"d_sum", `0.1 + 0.2`, "0.30000000000000004 (bits 3fd3333333333334)"},
	{"d_third", `DIVIDE(1, 3)`, "1/3 (bits 3fd5555555555555)"},
	{"d_huge", `1.5e300`, "1.5e300"},
	{"d_max", `1.7976931348623157e308`, "bits 7fefffffffffffff"},
	{"d_16m", `16777217 * 1.0`, "16777217, which a 4-byte real cannot hold (bits 4170000010000000)"},
	{"d_eps", `1 + 1 / 4503599627370496`, "1 + 2^-52 (bits 3ff0000000000001)"},
	{"c_four", `CURRENCY(1234.5678)`, "1234.5678"},
	{"c_small", `CURRENCY(0.0001)`, "0.0001"},
	{"c_neg", `CURRENCY(-1234.5678)`, "-1234.5678"},
	{"c_big", `CURRENCY(900000000000000) + CURRENCY(0.5807)`, "900000000000000.5807"},
	{"c_eight", `CURRENCY(1.23456789)`, "1.23456789 made a currency: 1.2346 if rounded"},
	{"c_third", `CURRENCY(1) / 3`, "1/3 of a currency: its type is the server's choice"},
	{"t_date", `DATE(2024, 2, 29)`, "2024-02-29T00:00:00"},
	{"t_time", `DATE(2024, 2, 29) + TIME(13, 14, 15)`, "2024-02-29T13:14:15"},
	{"t_ms1", `DATE(2024, 1, 1) + 1 / 86400000`, "2024-01-01T00:00:00.001"},
	{"t_ms2", `DATE(2024, 1, 1) + 2 / 86400000`, "2024-01-01T00:00:00.002"},
	{"t_ms5", `DATE(2024, 1, 1) + 5 / 86400000`, "2024-01-01T00:00:00.005"},
	{"t_ms789", `DATE(2024, 1, 1) + 45296789 / 86400000`, "2024-01-01T12:34:56.789"},
	{"t_ms999", `DATE(2024, 1, 1) + 86399999 / 86400000`, "2024-01-01T23:59:59.999"},
	{"t_1899", `DATE(1899, 12, 31)`, "1899-12-31T00:00:00"},
	{"t_1900", `DATE(1900, 3, 1)`, "1900-03-01T00:00:00"},
	{"t_9999", `DATE(9999, 12, 31)`, "9999-12-31T00:00:00"},
	{"b_true", `TRUE()`, "true"},
	{"b_false", `FALSE()`, "false"},
	{"s_empty", `""`, "the empty string"},
	{"s_space", `" "`, "one space"},
	{"s_pad", `"  a  "`, "two spaces, a, two spaces"},
	{"s_xml", `"<&>""'"`, `<&>"'`},
	{"s_white", `"a" & UNICHAR(9) & "b" & UNICHAR(10) & "c" & UNICHAR(13) & "d"`, `a, tab, b, line feed, c, carriage return, d`},
	{"s_latin", `"héllo wörld"`, "héllo wörld"},
	{"s_cjk", `"日本語"`, "日本語"},
	{"s_astral", `"😀"`, "U+1F600, beyond the BMP"},
	{"s_comb", `"e" & UNICHAR(769)`, "e and U+0301, not composed"},
	// The lengths at which a multi-byte length grows a byte.
	{"s_127", `REPT("a", 127)`, "127 a"},
	{"s_128", `REPT("a", 128)`, "128 a"},
	{"blank", `BLANK()`, "null"},
}

// Each of these is a statement of its own: the server may refuse it.
var daxAlone = []typeCase{
	{"s_16384", `REPT("a", 16384)`, "16,384 a"},
	{"s_16383", `REPT("a", 16383)`, "16,383 a"},
	{"s_long", `REPT("x", 70000) & "é"`, "70,000 x and an é"},
	{"d_min", `4.9e-324`, "the smallest double (bits 0000000000000001)"},
	{"d_negzero", `-0.0`, "-0 (bits 8000000000000000), or 0"},
	{"d_inf", `1 / 0`, "infinity"},
	{"d_neginf", `-1 / 0`, "-infinity"},
	{"d_nan", `0 / 0`, "NaN"},
	{"c_max", `CURRENCY("922337203685477.5807")`, "922337203685477.5807"},
	{"c_min", `CURRENCY("-922337203685477.5808")`, "-922337203685477.5808"},
	{"t_old", `DATE(1899, 12, 30) - 73000`, "about 1700-02-18: a date before 1753"},
	{"t_9999_end", `DATE(9999, 12, 31) + TIME(23, 59, 59)`, "9999-12-31T23:59:59"},
	{"t_third_ms", `DATE(2024, 1, 1) + 1 / 300 / 86400`, "2024-01-01T00:00:00.00333…: one tick of 1/300 s"},
	{"s_ctl", `"a" & UNICHAR(1) & "b"`, "a, U+0001, b: a character XML 1.0 cannot carry"},
	{"s_fffe", `"a" & UNICHAR(65534) & "b"`, "a, U+FFFE, b: a noncharacter XML 1.0 excludes"},
}

var mdxCases = []typeCase{
	{"p_int", `42`, "42"},
	{"p_big", `9007199254740993`, "9007199254740993 if an integer; 9007199254740992 through a double"},
	{"p_dbl", `0.1`, "0.1 (bits 3fb999999999999a)"},
	{"p_third", `1 / 3`, "1/3 (bits 3fd5555555555555)"},
	{"p_huge", `1.5e300`, "1.5e300"},
	{"p_16m", `16777217.5`, "16777217.5, which a 4-byte real cannot hold"},
	{"p_str", `"héllo <&> 日本 😀"`, "héllo <&> 日本 😀"},
	{"p_empty", `""`, "the empty string"},
	{"p_date", `CDate("2024-02-29 13:14:15")`, "2024-02-29T13:14:15"},
	{"p_bool", `(1 = 1)`, "true"},
	{"p_false", `(1 = 2)`, "false"},
	{"p_null", `NULL`, "null"},
}

var mdxAlone = []typeCase{
	{"p_cur", `CCur(1234.5678)`, "1234.5678"},
	{"p_cur_third", `CCur(1) / 3`, "1/3 of a currency"},
	{"p_cur_eight", `CCur(1.23456789)`, "1.2346 if rounded to a currency"},
	{"p_cur_max", `CCur("922337203685477.5807")`, "922337203685477.5807"},
	{"p_cdec", `CDec("1.23456789")`, "1.23456789: a decimal of more than four places, if the server makes one"},
	{"p_cint", `CInt(7)`, "7, a 16-bit integer"},
	{"p_clng", `CLng(70000)`, "70000, a 32-bit integer"},
	{"p_cbyte", `CByte(200)`, "200, an unsigned byte"},
	{"p_csng", `CSng(0.1)`, "0.1 as a 4-byte real: 0.100000001490116 (bits 3fb99999a0000000)"},
	{"p_cdbl", `CDbl(16777217)`, "16777217"},
	{"p_old", `CDate("1700-01-01")`, "1700-01-01T00:00:00"},
	{"p_ms", `CDate("2024-01-01") + 45296789 / 86400000`, "2024-01-01T12:34:56.789"},
	{"p_ms1", `CDate("2024-01-01") + 1 / 86400000`, "2024-01-01T00:00:00.001"},
	{"p_inf", `1 / 0`, "infinity, or an error cell"},
	{"p_err", `"a" / 2`, "an error cell"},
	{"p_ctl", `"a" + Chr(1) + "b"`, "a, U+0001, b"},
}

func daxRow(cases []typeCase) string {
	var parts []string
	for _, c := range cases {
		parts = append(parts, fmt.Sprintf("%q, %s", c.name, c.expr))
	}
	return "EVALUATE ROW(" + strings.Join(parts, ",\n  ") + ")"
}

func mdxRow(cases []typeCase, cube string) string {
	var members, names []string
	for _, c := range cases {
		members = append(members, fmt.Sprintf("MEMBER [Measures].[%s] AS %s", c.name, c.expr))
		names = append(names, "[Measures].["+c.name+"]")
	}
	return "WITH " + strings.Join(members, "\n  ") + "\nSELECT {" + strings.Join(names, ", ") + "} ON COLUMNS FROM [" + cube + "]"
}

type sxStatement struct {
	name     string
	text     string
	database string // another database than the mode's, when set
	expect   map[string]string
	cells    bool // print every cell
	large    bool // keep only the compressed replies
	mayFail  bool // the server may refuse it: that is a finding, not a failure
}

func sxStatements(mode xmlatest.ServerKind, cube string, have map[string]bool) []sxStatement {
	expect := func(cases []typeCase, field string) map[string]string {
		m := map[string]string{}
		for _, c := range cases {
			m[fmt.Sprintf(field, c.name)] = c.expect
		}
		return m
	}
	all := []sxStatement{
		{name: "dax-types", text: daxRow(daxCases), expect: expect(daxCases, "[%s]"), cells: true},
		{name: "dax-nulls", text: `EVALUATE UNION(
  ROW("i", 1, "d", 0.5, "c", CURRENCY(1.5), "s", "a", "t", DATE(2020, 1, 2), "b", TRUE()),
  ROW("i", BLANK(), "d", BLANK(), "c", BLANK(), "s", BLANK(), "t", BLANK(), "b", BLANK()),
  ROW("i", 2, "d", BLANK(), "c", CURRENCY(2), "s", "", "t", BLANK(), "b", FALSE()))`, cells: true, mayFail: true},
		{name: "dax-names", text: `EVALUATE ROW("a b", 1, "é col", 2, "x.y", 3, "1st", 4, "a<b", 5)`, cells: true, mayFail: true},
		{name: "dax-empty", text: `EVALUATE FILTER(ROW("n", 1, "s", "x", "c", CURRENCY(1)), FALSE())`, cells: true},
		{name: "dax-fault", text: `EVALUATE ROW("x", 1 +)`, mayFail: true},
		{name: "dax-late-fault", text: `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 300000), "v", IF([Value] = 299999, ERROR("late"), [Value]))`, mayFail: true},
		{name: "mdx-types", text: mdxRow(mdxCases, cube), expect: expect(mdxCases, "[Measures].[%s]"), cells: true},
		{name: "mdx-empty", text: `WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS, {} ON ROWS FROM [` + cube + `]`, cells: true},
		{name: "mdx-fault", text: `SELECT {[Measures].[nothing]} ON COLUMNS FROM`, mayFail: true},
		{name: "discover-cubes", text: `SELECT * FROM $SYSTEM.MDSCHEMA_CUBES`, cells: true, mayFail: true},
		{name: "discover-columns", text: `SELECT * FROM $SYSTEM.DBSCHEMA_COLUMNS`, mayFail: true},
	}
	for _, c := range daxAlone {
		all = append(all, sxStatement{name: "dax-alone-" + c.name, text: daxRow([]typeCase{c}), expect: expect([]typeCase{c}, "[%s]"), cells: true, mayFail: true})
	}
	for _, c := range mdxAlone {
		all = append(all, sxStatement{name: "mdx-alone-" + c.name, text: mdxRow([]typeCase{c}, cube), expect: expect([]typeCase{c}, "[Measures].[%s]"), cells: true, mayFail: true})
	}
	if mode == xmlatest.Tabular {
		all = append(all,
			// The model's own table: stored columns of each type, and a row
			// of nulls.
			sxStatement{name: "dax-stored", text: `EVALUATE t ORDER BY t[id]`, cells: true},
			sxStatement{name: "mdx-stored", text: `SELECT {[Measures].[one]} ON COLUMNS, [t].[name].[name].ALLMEMBERS DIMENSION PROPERTIES MEMBER_CAPTION, MEMBER_UNIQUE_NAME ON ROWS FROM [` + cube + `]`, cells: true, mayFail: true},
			sxStatement{name: "dax-wide", text: wideDAX, large: true},
		)
		all[len(all)-2].text = "WITH MEMBER [Measures].[one] AS 1 " + all[len(all)-2].text
		if have["bench"] {
			all = append(all,
				sxStatement{name: "mdx-grid", database: "bench", large: true, text: `SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]`},
				sxStatement{name: "mdx-sparse", database: "bench", large: true, text: `SELECT {[Measures].[Web Amount], [Measures].[Web Quantity], [Measures].[Web Orders]} ON COLUMNS,
  [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]`},
				sxStatement{name: "dax-fact", database: "bench", large: true, text: `EVALUATE TOPN(400000, bench_fact, bench_fact[id], ASC) ORDER BY bench_fact[id]`},
				sxStatement{name: "dax-bench-wide", database: "bench", large: true, text: `EVALUATE TOPN(100000, bench_wide, bench_wide[id], ASC) ORDER BY bench_wide[id]`},
			)
		}
		return all
	}
	return append(all,
		sxStatement{name: "mdx-measures", cells: true, text: `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity], [Measures].[Internet Order Count],
  [Measures].[Internet Gross Profit Margin], [Measures].[Internet Average Unit Price], [Measures].[Customer Count]} ON COLUMNS,
  [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS
FROM [Adventure Works]`},
		// One column whose cells are of several types down the rows, and
		// whose first is empty.
		sxStatement{name: "mdx-mixed", cells: true, mayFail: true, text: `WITH MEMBER [Measures].[mix] AS
  CASE WHEN IsEmpty([Measures].[Internet Order Quantity]) THEN NULL
       WHEN [Measures].[Internet Order Quantity] > 20000 THEN "many"
       WHEN [Measures].[Internet Order Quantity] > 3000 THEN [Measures].[Internet Sales Amount]
       ELSE [Measures].[Internet Order Quantity] / 7 END
SELECT {[Measures].[mix], [Measures].[Internet Order Quantity]} ON COLUMNS,
  [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS
FROM [Adventure Works]`},
		sxStatement{name: "mdx-properties", text: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  [Date].[Date].[Date].MEMBERS
    DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_UNIQUE_NAME, [Date].[Date].[Day Name] ON ROWS
FROM [Adventure Works]`},
		sxStatement{name: "mdx-wide", text: wideMDX, large: true},
		sxStatement{name: "mdx-sparse", large: true, text: `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity], [Measures].[Internet Tax Amount]} ON COLUMNS,
  [Customer].[Customer].[Customer].MEMBERS * [Product].[Subcategory].[Subcategory].MEMBERS ON ROWS
FROM [Adventure Works]`},
	)
}

// databasesHad says which of the extra databases the account can open.
func databasesHad(t *testing.T, srv xmlatest.LiveServer, names ...string) map[string]bool {
	have := map[string]bool{}
	for _, name := range names {
		conn, err := xmla.Open(context.Background(), liveConfig(srv, name))
		if err != nil {
			t.Logf("the database %s is not there: %v", name, err)
			continue
		}
		rows, err := conn.Query(context.Background(), "SELECT [CUBE_NAME] FROM $SYSTEM.MDSCHEMA_CUBES")
		if err == nil {
			for rows.Next() {
				have[name] = true
			}
			err = rows.Err()
		}
		if err != nil {
			t.Logf("the database %s does not answer: %v", name, err)
		}
		_ = conn.Close()
	}
	return have
}

type sxCapture struct {
	t      *testing.T
	mode   xmlatest.ServerKind
	srv    xmlatest.LiveServer
	dir    string
	report *os.File
}

func (c *sxCapture) say(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	c.t.Log(line)
	fmt.Fprintln(c.report, line)
}

// reply sends the statement on a connection of its own that asks for bits
// from the point given, and returns the unsealed reply.
func (c *sxCapture) reply(st sxStatement, bits byte, from int) (xmla.RawReply, error) {
	database := c.srv.Database
	if st.database != "" {
		database = st.database
	}
	xmla.SetCaptureOptions(c.t, bits, from)
	conn, err := xmla.Open(context.Background(), liveConfig(c.srv, database))
	if err != nil {
		return xmla.RawReply{}, err
	}
	defer conn.Close()
	return xmla.Raw(conn, st.text, 20*time.Minute)
}

func (c *sxCapture) keep(st sxStatement, arm string, raw []byte) {
	name := fmt.Sprintf("%s-%s-%s.bin", c.mode, st.name, arm)
	if err := os.WriteFile(filepath.Join(c.dir, name), raw, 0o644); err != nil {
		c.t.Error(err)
	}
}

func (c *sxCapture) one(st sxStatement) {
	c.say("")
	c.say("### %s", st.name)
	c.say("")
	c.say("```")
	c.say("%s", clipStatement(st.text))
	c.say("```")
	c.say("")
	text, err := c.reply(st, 0, xmla.FromTheFirstRecord)
	if err != nil {
		c.say("- text/xml FAILED: %v", err)
		if !st.mayFail {
			c.t.Errorf("%s: %v", st.name, err)
		}
		return
	}
	pressed, err := c.reply(st, xmla.RespXpress, xmla.FromTheFirstRecord)
	if err != nil {
		c.say("- 0x10 FAILED: %v", err)
		c.t.Errorf("%s: %v", st.name, err)
		return
	}
	sx, err := c.reply(st, xmla.RespSX, xmla.AfterTheSession)
	if err != nil {
		c.say("- 0x08 FAILED: %v", err)
		c.t.Errorf("%s: %v", st.name, err)
		return
	}
	both, err := c.reply(st, xmla.RespSX|xmla.RespXpress, xmla.AfterTheSession)
	if err != nil {
		c.say("- 0x18 FAILED: %v", err)
		c.t.Errorf("%s: %v", st.name, err)
		return
	}
	c.say("- unsealed bytes: `%s` %d, `%s` %d, `%s` %d, `%s` %d", text.Type, len(text.Unsealed), pressed.Type, len(pressed.Unsealed), sx.Type, len(sx.Unsealed), both.Type, len(both.Unsealed))
	if sx.Type != "application/sx" || both.Type != "application/sx+xpress" || text.Type != "text/xml" || pressed.Type != "application/xml+xpress" {
		c.t.Errorf("%s: the server did not answer each arm with its content type", st.name)
	}
	c.keep(st, "0x10", pressed.Unsealed)
	c.keep(st, "0x18-once-the-session-has-begun", both.Unsealed)
	if !st.large {
		c.keep(st, "0x00", text.Unsealed)
		c.keep(st, "0x08-once-the-session-has-begun", sx.Unsealed)
	}
	if plain, err := xmla.Unxpress(pressed.Unsealed); err != nil || string(plain) != string(text.Unsealed) {
		c.say("- **the 0x10 reply decompressed is not the text reply** (%v)", err)
		c.t.Errorf("%s: the 0x10 reply decompressed is not the text reply", st.name)
	}
	if plain, err := xmla.Unxpress(both.Unsealed); err != nil || string(plain) != string(sx.Unsealed) {
		c.say("- **the 0x18 reply decompressed is not the 0x08 reply** (%v)", err)
		c.t.Errorf("%s: the 0x18 reply decompressed is not the 0x08 reply", st.name)
	} else {
		c.say("- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply")
	}
	found := xmla.CompareSX(text.Unsealed, sx.Unsealed, st.cells)
	c.say("%s", found)
	rows := xmla.CompareRows(text.Unsealed, sx.Unsealed)
	c.say("%s", rows)
	if (found.Err != nil || len(found.Structure) > 0) && !st.mayFail {
		c.t.Errorf("%s: the binary reply and the text reply are not in step", st.name)
	}
	if len(found.Cells) > 0 {
		c.say("")
		c.say("| row | column | type in text | text | binary | same | expected |")
		c.say("|---|---|---|---|---|---|---|")
		for _, cell := range found.Cells {
			same := "yes"
			if !cell.Same {
				same = "**NO** " + cell.Note
			}
			c.say("| %d | `%s` | %s | `%s` | `%s` | %s | %s |", cell.Row, cell.Column, cell.Type, visible(cell.Text), visible(cell.Binary), same, st.expect[cell.Column])
		}
	}
}

// visible prints a value in one table cell: quoted, clipped, with no pipe.
func visible(s string) string {
	if len(s) > 90 {
		s = fmt.Sprintf("%s… (%d bytes)", s[:60], len(s))
	}
	q := strconv.QuoteToASCII(s)
	q = q[1 : len(q)-1]
	return strings.NewReplacer("|", `\x7c`, "`", `\x60`, `\"`, `"`).Replace(q)
}

func clipStatement(s string) string {
	if len(s) > 1500 {
		return s[:1500] + " …"
	}
	return s
}

func TestBinaryXMLCapture(t *testing.T) {
	dir := os.Getenv("SCOOT_BINXML_DIR")
	if dir == "" {
		t.Skip("SCOOT_BINXML_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range xmlatest.ServerKinds {
		srv, found, err := xmlatest.Live(mode)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			continue
		}
		t.Run(string(mode), func(t *testing.T) {
			report, err := os.Create(filepath.Join(dir, string(mode)+"-report.md"))
			if err != nil {
				t.Fatal(err)
			}
			defer report.Close()
			cube := multidimensionalCube
			if mode == xmlatest.Tabular {
				cube = tabularCubeOf(t, liveConfig(srv, srv.Database))
			}
			c := &sxCapture{t: t, mode: mode, srv: srv, dir: dir, report: report}
			c.say("## %s: binary XML against text XML", mode)
			only := os.Getenv("SCOOT_BINXML_ONLY")
			for _, st := range sxStatements(mode, cube, databasesHad(t, srv, "bench")) {
				if only != "" && !strings.Contains(st.name, only) {
					continue
				}
				c.one(st)
			}
		})
	}
}

// serverCPU is the CPU time, in seconds, every msmdsrv process has used.
func serverCPU() float64 {
	out, err := exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-Process msmdsrv | ForEach-Object { $_.TotalProcessorTime.TotalSeconds } | Measure-Object -Sum).Sum").Output()
	if err != nil {
		return math.NaN()
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(string(out), ",", ".")), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

type armRead struct {
	wall, server float64
	rows         int
	typ          string
}

// The read end to end, live, the client alone: from the statement sent to
// the last row read and dropped, for the four content types, with the
// server's CPU over each read. A connection a read, opened before the clock
// starts.
func TestBinaryXMLArms(t *testing.T) {
	dir := os.Getenv("SCOOT_BINXML_DIR")
	if dir == "" || os.Getenv("SCOOT_BINXML_ARMS") == "" {
		t.Skip("SCOOT_BINXML_DIR and SCOOT_BINXML_ARMS are not both set")
	}
	rounds := 5
	if n, err := strconv.Atoi(os.Getenv("SCOOT_BINXML_ROUNDS")); err == nil {
		rounds = n
	}
	type arm struct {
		name string
		bits byte
		from int
	}
	arms := []arm{
		{"text", 0, xmla.FromTheFirstRecord},
		{"compressed text", xmla.RespXpress, xmla.FromTheFirstRecord},
		{"binary", xmla.RespSX, xmla.AfterTheSession},
		{"compressed binary", xmla.RespSX | xmla.RespXpress, xmla.AfterTheSession},
	}
	for _, mode := range xmlatest.ServerKinds {
		srv, found, err := xmlatest.Live(mode)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			continue
		}
		report, err := os.Create(filepath.Join(dir, string(mode)+"-arms.md"))
		if err != nil {
			t.Fatal(err)
		}
		defer report.Close()
		say := func(format string, args ...any) {
			line := fmt.Sprintf(format, args...)
			t.Log(line)
			fmt.Fprintln(report, line)
		}
		have := databasesHad(t, srv, "bench", "benchmd")
		type timed struct{ name, database, text string }
		var statements []timed
		for _, st := range sxStatements(mode, "Model", have) {
			if st.large && st.name != "mdx-wide" && st.name != "dax-bench-wide" {
				statements = append(statements, timed{st.name, st.database, st.text})
			}
		}
		if have["benchmd"] {
			statements = append(statements,
				timed{"benchmd-dense", "benchmd", `SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]`},
				timed{"benchmd-sparse", "benchmd", `SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  [Product].[Product].[Product].MEMBERS * [Channel].[Channel].[Channel].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]`})
		}
		read := func(st timed, a arm) (armRead, error) {
			database := srv.Database
			if st.database != "" {
				database = st.database
			}
			xmla.SetCaptureOptions(t, a.bits, a.from)
			conn, err := xmla.Open(context.Background(), liveConfig(srv, database))
			if err != nil {
				return armRead{}, err
			}
			defer conn.Close()
			var out armRead
			before := serverCPU()
			start := time.Now()
			if a.bits&xmla.RespSX != 0 {
				next, typ, err := xmla.QuerySX(conn, st.text, 30*time.Minute)
				if err != nil {
					return out, err
				}
				out.typ = typ
				for {
					more, err := next()
					if err != nil {
						return out, err
					}
					if !more {
						break
					}
					out.rows++
				}
			} else {
				rows, err := conn.Query(context.Background(), st.text)
				if err != nil {
					return out, err
				}
				for rows.Next() {
					out.rows++
				}
				if err := rows.Err(); err != nil {
					return out, err
				}
			}
			out.wall = time.Since(start).Seconds()
			out.server = serverCPU() - before
			return out, nil
		}
		if probe := serverCPU(); math.IsNaN(probe) || probe <= 0 {
			t.Fatalf("the server's CPU cannot be read (%v): nothing is timed without it", probe)
		} else {
			say("The server's CPU is read: msmdsrv has used %.2f s so far.", probe)
			say("")
		}
		say("## %s: the read end to end, the client alone, %d rounds after one not counted", mode, rounds)
		say("")
		say("| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |")
		say("|---|---|---|---|---|---|")
		for _, st := range statements {
			got := make([][]armRead, len(arms))
			failed := false
			for round := 0; round <= rounds && !failed; round++ {
				for k := range arms {
					i := (k + round) % len(arms)
					r, err := read(st, arms[i])
					if err != nil {
						say("| %s | | %s | FAILED: %v | | |", st.name, arms[i].name, err)
						failed = true
						break
					}
					t.Logf("%s, round %d, %s: %.2fs, server %.2fs, %d rows %s", st.name, round, arms[i].name, r.wall, r.server, r.rows, r.typ)
					if round > 0 {
						got[i] = append(got[i], r)
					}
				}
			}
			if failed {
				continue
			}
			for i, a := range arms {
				var wall, server, ratio []float64
				for n, r := range got[i] {
					wall, server = append(wall, r.wall), append(server, r.server)
					ratio = append(ratio, r.wall/got[0][n].wall)
				}
				over := ""
				if i > 0 {
					over = spread(ratio, "%.2f")
				}
				say("| %s | %d | %s | %s s | %s | %s s |", st.name, got[i][0].rows, a.name, spread(wall, "%.2f"), over, spread(server, "%.2f"))
				if got[i][0].rows != got[0][0].rows {
					t.Errorf("%s: %s read %d rows and text %d", st.name, a.name, got[i][0].rows, got[0][0].rows)
				}
			}
		}
	}
}

// spread prints the middle of the values, and the least and most.
func spread(v []float64, format string) string {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return fmt.Sprintf(format+" ("+format+" to "+format+")", s[len(s)/2], s[0], s[len(s)-1])
}
