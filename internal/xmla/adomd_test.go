package xmla_test

// The Windows-client comparison (spec #123, acceptance bar 2): ADOMD.NET and
// the XMLA client run the same statements against the same server, as the same
// account, and what each read is written as text and compared.

import (
	"context"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// envADOMD names adomd.ps1 as setup.ps1 placed it, beside ADOMD.NET and where
// the SSAS account can read it.
const envADOMD = "SCOOT_TEST_SSAS_ADOMD"

// comparison is one statement, and where its two readings are known to differ.
type comparison struct {
	name      string
	statement string
	expected  []difference
}

// difference is a cell the two clients read differently, by decision. It
// holds for exactly these two texts: any other value there fails, and so does
// a difference that has gone.
type difference struct {
	row    int // from 1
	column string
	adomd  string
	client string
	reason string
}

// The one decided difference, seen on every MEMBER_VALUE that is a date.
const (
	memberValue     = "[Date].[Date].[Date].[MEMBER_VALUE]"
	declarationWins = "the column is declared xsd:string and its cells say xsd:dateTime: ADOMD.NET goes by the cell, " +
		"the XMLA client by the declaration (spec #123, section 5), so the date stays as its printed text"
)

// comparisons are the statements of each server mode. Between them a mode's
// cover every kind of value, declared and not; the test checks that they do.
var comparisons = map[xmlatest.ServerKind][]comparison{
	xmlatest.Tabular: {
		{name: "dax-typed-row", statement: typedRow},
		{name: "dax-table", statement: "EVALUATE 't' ORDER BY 't'[id]"},
		{name: "dax-many-numbers", statement: `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 200),
  "n", [Value],
  "root", SQRT([Value]),
  "ninth", -[Value] / 9,
  "tiny", EXP(-[Value]),
  "large", EXP([Value]),
  "money", CURRENCY([Value] * 1234.5678 / 7),
  "day", DATE(2023, 12, 1) + [Value],
  "second", DATE(2024, 2, 28) + TIME(MOD([Value], 24), MOD([Value] * 7, 60), MOD([Value] * 13, 60)),
  "instant", DATE(2024, 2, 28) + [Value] / 7,
  "even", MOD([Value], 2) = 0,
  "text", "row " & [Value]
) ORDER BY [n]`},
		{name: "mdx-untyped", statement: `WITH
  MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_big] AS 9007199254740993
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_third] AS 1 / 3
  MEMBER [Measures].[p_cur] AS CCur(1234.5678)
  MEMBER [Measures].[p_str] AS "héllo <&> 日本"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_big], [Measures].[p_dbl], [Measures].[p_third], [Measures].[p_cur],
        [Measures].[p_str], [Measures].[p_empty], [Measures].[p_date], [Measures].[p_bool], [Measures].[p_null]} ON COLUMNS,
  [t].[name].[name].MEMBERS DIMENSION PROPERTIES MEMBER_CAPTION, MEMBER_KEY, MEMBER_VALUE ON ROWS
FROM [Model]`},
	},
	xmlatest.Multidimensional: {
		{name: "dax-typed-row", statement: typedRow},
		{name: "dax-cube-measures", statement: `EVALUATE ROW(
  "sales", [Internet Sales Amount],
  "quantity", [Internet Order Quantity],
  "margin", [Internet Gross Profit Margin]
)`},
		{name: "mdx-untyped", statement: `WITH
  MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_big] AS 9007199254740993
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_third] AS 1 / 3
  MEMBER [Measures].[p_inf] AS 1 / 0
  MEMBER [Measures].[p_str] AS "héllo <&> 日本"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_big], [Measures].[p_dbl], [Measures].[p_third], [Measures].[p_inf],
        [Measures].[p_str], [Measures].[p_empty], [Measures].[p_date], [Measures].[p_bool], [Measures].[p_null],
        [Measures].[Internet Sales Amount], [Measures].[Reseller Sales Amount]} ON COLUMNS,
  [Product].[Category].MEMBERS ON ROWS
FROM [Adventure Works]`},
		{name: "mdx-cube-measures", statement: `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity],
        [Measures].[Internet Gross Profit Margin], [Measures].[Reseller Sales Amount]} ON COLUMNS,
  [Product].[Product Categories].MEMBERS ON ROWS
FROM [Adventure Works]`},
		{name: "mdx-member-values", statement: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD([Date].[Date].[Date].MEMBERS, 3) DIMENSION PROPERTIES MEMBER_CAPTION, MEMBER_VALUE ON ROWS
FROM [Adventure Works]`, expected: []difference{
			{1, memberValue, "time 2005-01-01T00:00:00.0000000", "string 2005-01-01T00:00:00", declarationWins},
			{2, memberValue, "time 2005-01-02T00:00:00.0000000", "string 2005-01-02T00:00:00", declarationWins},
			{3, memberValue, "time 2005-01-03T00:00:00.0000000", "string 2005-01-03T00:00:00", declarationWins},
		}},
	},
}

func TestLiveNumbersMatchAWindowsClient(t *testing.T) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			srv := live(t, mode)
			script := os.Getenv(envADOMD)
			if script == "" {
				if os.Getenv(xmlatest.EnvLiveRequire) != "" {
					t.Fatalf("the job requires its servers, and %s is not set", envADOMD)
				}
				t.Skipf("no Windows client: %s is not set", envADOMD)
			}

			cases := comparisons[mode]
			adomd := readWithADOMD(t, script, srv, cases)
			conn := openConfig(t, liveConfig(srv, srv.Database))
			seen := map[string]bool{}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					rows, err := conn.Query(context.Background(), c.statement)
					if err != nil {
						t.Fatalf("Query: %v", err)
					}
					cols := rows.Columns()
					all := readAll(t, rows)
					if len(all) == 0 {
						t.Error("the statement gave no rows, so it compares nothing")
					}
					for _, row := range all {
						for i, v := range row {
							declared := "declared "
							if cols[i].Type == xmla.None {
								declared = "untyped "
							}
							seen[declared+v.Kind.String()] = true
						}
					}
					for _, d := range c.expected {
						t.Logf("expected at row %d, column %s: %s", d.row, d.column, d.reason)
					}
					for _, d := range differences(adomd[c.name], rowsetText(cols, all), c.expected) {
						t.Error(d)
					}
				})
			}
			for _, declared := range []string{"declared ", "untyped "} {
				for _, kind := range []xmla.Kind{xmla.Int, xmla.Float, xmla.Decimal, xmla.Time, xmla.Bool, xmla.String, xmla.Null} {
					if !seen[declared+kind.String()] {
						t.Errorf("no statement read a %s%v", declared, kind)
					}
				}
			}
		})
	}
}

// readWithADOMD runs the statements through ADOMD.NET and gives each one's
// rowset as text, by name. The script reads the account from the variables of
// the live suite, so the password is in no command line.
func readWithADOMD(t *testing.T, script string, srv xmlatest.LiveServer, cases []comparison) map[string]string {
	t.Helper()
	// Beside the script, whose folder the SSAS account can read and write.
	dir := filepath.Join(filepath.Dir(script), "compare")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if err := os.WriteFile(filepath.Join(dir, c.name+".statement"), []byte(c.statement), 0o666); err != nil {
			t.Fatal(err)
		}
	}

	server := srv.Host + `\` + srv.Instance
	if srv.Instance == "" {
		server = net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-File", script,
		"-Server", server, "-Database", srv.Database, "-Directory", dir).CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("ADOMD.NET: %v", err)
	}

	texts := map[string]string{}
	for _, c := range cases {
		b, err := os.ReadFile(filepath.Join(dir, c.name+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		texts[c.name] = string(b)
	}
	return texts
}

// rowsetText writes a rowset as text: a line of column names, then a line per
// row, with a tab between cells. A cell is its kind and its value. A double has
// 17 significant digits, which tell any two apart. adomd.ps1 writes the same.
func rowsetText(cols []xmla.Column, rows [][]xmla.Value) string {
	var b strings.Builder
	line := func(n int, cell func(i int) string) {
		for i := range n {
			if i > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(cell(i))
		}
		b.WriteByte('\n')
	}
	line(len(cols), func(i int) string { return escapeCell(cols[i].Name) })
	for _, row := range rows {
		line(len(row), func(i int) string { return cellText(row[i]) })
	}
	return b.String()
}

func cellText(v xmla.Value) string {
	switch v.Kind {
	case xmla.Null:
		return "null"
	case xmla.Int:
		return "int " + strconv.FormatInt(v.Int, 10)
	case xmla.Float:
		return "float " + strconv.FormatFloat(v.Float, 'E', 16, 64)
	case xmla.Time:
		return "time " + v.Time.Format("2006-01-02T15:04:05.0000000")
	case xmla.Bool:
		return "bool " + strconv.FormatBool(v.Bool)
	}
	return v.Kind.String() + " " + escapeCell(v.Str)
}

func escapeCell(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\r", `\r`, "\n", `\n`).Replace(s)
}

// differences compares the two texts of a rowset, and says where they differ
// other than as expected.
func differences(adomd, client string, expected []difference) []string {
	a, c := textCells(adomd), textCells(client)
	if len(a[0]) != len(c[0]) {
		return []string{fmt.Sprintf("ADOMD.NET read %d columns, the XMLA client %d", len(a[0]), len(c[0]))}
	}
	var found []string
	if len(a) != len(c) {
		found = append(found, fmt.Sprintf("ADOMD.NET read %d rows, the XMLA client %d", len(a)-1, len(c)-1))
	}
	met := make([]bool, len(expected))
	for row := range min(len(a), len(c)) {
		for i := range max(len(a[row]), len(c[row])) {
			x, y := cellAt(a[row], i), cellAt(c[row], i)
			if x == y {
				continue
			}
			if row == 0 {
				found = append(found, fmt.Sprintf("the name of column %d: ADOMD.NET read %q, the XMLA client %q", i+1, x, y))
				continue
			}
			column := cellAt(c[0], i)
			known := slices.IndexFunc(expected, func(d difference) bool {
				return d.row == row && d.column == column && d.adomd == x && d.client == y
			})
			if known >= 0 {
				met[known] = true
				continue
			}
			found = append(found, fmt.Sprintf("row %d, column %s: ADOMD.NET read %q, the XMLA client %q", row, column, x, y))
		}
	}
	for i, d := range expected {
		if !met[i] {
			found = append(found, fmt.Sprintf("the expected difference at row %d, column %s is not there: take it off the list", d.row, d.column))
		}
	}
	return found
}

func textCells(text string) [][]string {
	var cells [][]string
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		cells = append(cells, strings.Split(line, "\t"))
	}
	return cells
}

// cellAt is a cell of a line, or a text no cell has when the line is short.
func cellAt(line []string, i int) string {
	if i < len(line) {
		return line[i]
	}
	return "(no cell)"
}

func TestAClientsRowsetIsWrittenAsOneLinePerRow(t *testing.T) {
	got := rowsetText(
		[]xmla.Column{{Name: "[a]"}, {Name: "t[b\tc]"}},
		[][]xmla.Value{
			{integer(-7), double(0.1)},
			{decimal("1234.5678"), double(1.5e300)},
			{text("a\tb\\\r\n日"), text("")},
			{at(2024, 2, 29, 13, 14, 15, 123456700), boolean(true)},
			{null, double(math.Inf(-1))},
		})
	want := "[a]\tt[b\\tc]\n" +
		"int -7\tfloat 1.0000000000000001E-01\n" +
		"decimal 1234.5678\tfloat 1.5000000000000001E+300\n" +
		"string a\\tb\\\\\\r\\n日\tstring \n" +
		"time 2024-02-29T13:14:15.1234567\tbool true\n" +
		"null\tfloat -Inf\n"
	if got != want {
		t.Errorf("wrote\n%q\nwant\n%q", got, want)
	}
}

func TestEveryDifferenceFailsTheComparisonUnlessItIsExpected(t *testing.T) {
	expected := []difference{{row: 2, column: "b", adomd: "int 3", client: "float 3", reason: "decided"}}
	for name, c := range map[string]struct {
		adomd, client string
		expected      []difference
		want          []string
	}{
		"the same": {"a\tb\nint 1\tnull\n", "a\tb\nint 1\tnull\n", nil, nil},
		"a cell": {"a\tb\nint 1\tnull\n", "a\tb\nint 1\tint 0\n", nil,
			[]string{`row 1, column b: ADOMD.NET read "null", the XMLA client "int 0"`}},
		"a column name": {"a\tb\n", "a\tc\n", nil,
			[]string{`the name of column 2: ADOMD.NET read "b", the XMLA client "c"`}},
		"a row short": {"a\nint 1\nint 2\n", "a\nint 1\n", nil,
			[]string{"ADOMD.NET read 2 rows, the XMLA client 1"}},
		"a column short": {"a\tb\nint 1\tint 2\n", "a\nint 1\n", nil,
			[]string{"ADOMD.NET read 2 columns, the XMLA client 1"}},
		"an expected one": {"a\tb\nint 1\tint 1\nint 2\tint 3\n", "a\tb\nint 1\tint 1\nint 2\tfloat 3\n", expected, nil},
		"an expected one elsewhere": {"a\tb\nint 1\tint 3\nint 2\tint 3\n", "a\tb\nint 1\tfloat 3\nint 2\tfloat 3\n", expected,
			[]string{`row 1, column b: ADOMD.NET read "int 3", the XMLA client "float 3"`}},
		"an expected one with other values": {"a\tb\nint 1\tint 1\nint 2\tint 3\n", "a\tb\nint 1\tint 1\nint 2\tfloat 4\n", expected,
			[]string{
				`row 2, column b: ADOMD.NET read "int 3", the XMLA client "float 4"`,
				"the expected difference at row 2, column b is not there: take it off the list",
			}},
		"an expected one that is gone": {"a\tb\nint 1\tint 1\nint 2\tint 3\n", "a\tb\nint 1\tint 1\nint 2\tint 3\n", expected,
			[]string{"the expected difference at row 2, column b is not there: take it off the list"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := differences(c.adomd, c.client, c.expected); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}
